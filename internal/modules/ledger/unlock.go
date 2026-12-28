package ledger

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/secret-garden/secret-garden/internal/modules/ledger/api"
	playbackapi "github.com/secret-garden/secret-garden/internal/modules/playback/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
	"github.com/secret-garden/secret-garden/internal/platform/id"
)

// errPriceChanged 表示事务内重算金额与试算快照不一致（§4.6 第 4 步）。
var errPriceChanged = errors.New("ledger: 试算价与事务内重算不一致")

type unlockPolicy struct {
	EpisodeCredits     int64
	FreeEpisodes       int
	TotalEpisodes      int
	SeriesDiscount     float64
	ContractID         string
	ShareRatio         float64
	AllowUnlockSale    bool
	SeriesCoversFuture bool
}

type entitlementRow struct {
	ID        string
	EpisodeID string // 空串表示区间权益（episode_id IS NULL）
	Scope     string
	From      int
	Through   int
	Status    string
	TxnID     *int64
}

// coverage 是某用户在某剧上的权益并集（区间 + 单集），判定函数只此一处。
type coverage struct {
	eps        map[int]bool
	maxThrough int
	hasSeries  bool
}

func (c coverage) covers(epNo int) bool { return c.eps[epNo] }

func buildCoverage(ents []entitlementRow, epNoByID map[string]int) coverage {
	c := coverage{eps: map[int]bool{}}
	for _, ent := range ents {
		if ent.Status != "active" {
			continue
		}
		if ent.EpisodeID != "" {
			if no, ok := epNoByID[ent.EpisodeID]; ok {
				c.eps[no] = true
			}
			continue
		}
		c.hasSeries = true
		if ent.Through > c.maxThrough {
			c.maxThrough = ent.Through
		}
		for no := ent.From; no <= ent.Through; no++ {
			c.eps[no] = true
		}
	}
	return c
}

// unlockPlan 是事务内重算后的最终定价与覆盖区间。
type unlockPlan struct {
	Credits   int64
	From      int
	Through   int
	Unlocked  []int
	EpisodeID string
	Scene     string
}

// loadPolicy 读国家策略与合同授权；任一不满足即返回对应业务码（§4.6 第 1 步）。
func (s *service) loadPolicy(ctx context.Context, q querier, dramaID, countryCode string, now time.Time) (*unlockPolicy, error) {
	policy := &unlockPolicy{}
	var visible bool
	err := q.QueryRow(ctx, `SELECT p.visible, p.episode_credits, p.free_episodes,
			p.series_discount::float8, d.total_episodes, COALESCE(d.contract_id::text, '')
		FROM drama_country_policy p
		JOIN drama d ON d.id = p.drama_id
		WHERE p.drama_id = $1 AND p.country_code = $2`, dramaID, countryCode).
		Scan(&visible, &policy.EpisodeCredits, &policy.FreeEpisodes, &policy.SeriesDiscount,
			&policy.TotalEpisodes, &policy.ContractID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.New(apperr.CodeNotAvailableInCountry, "该内容在当前国家不可用")
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if !visible || policy.ContractID == "" {
		return nil, apperr.New(apperr.CodeNotAvailableInCountry, "该内容在当前国家不可用")
	}

	today := now.UTC().Format("2006-01-02")
	err = q.QueryRow(ctx, `SELECT c.share_ratio::float8, c.allow_unlock_sale, c.series_covers_future
		FROM content_contract c
		JOIN contract_territory t ON t.contract_id = c.id AND t.country_code = $2
		WHERE c.id = $1
		  AND $3::date BETWEEN t.effective_from AND t.effective_to
		  AND c.effective_from <= $3::date
		  AND (c.effective_to IS NULL OR c.effective_to >= $3::date)`,
		policy.ContractID, countryCode, today).
		Scan(&policy.ShareRatio, &policy.AllowUnlockSale, &policy.SeriesCoversFuture)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.New(apperr.CodeNotAvailableInCountry, "该内容在当前国家不可用")
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if !policy.AllowUnlockSale {
		return nil, apperr.New(apperr.CodeUnlockDisabled, "该内容暂不支持付费解锁")
	}
	return policy, nil
}

func loadEntitlements(ctx context.Context, q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, userID, dramaID string, forUpdate bool) ([]entitlementRow, error) {
	query := `SELECT id::text, COALESCE(episode_id::text, ''), scope,
			COALESCE(covered_from_ep_no, 0), COALESCE(covered_through_ep_no, 0), status, credit_txn_id
		FROM unlock_entitlement
		WHERE user_id = $1 AND drama_id = $2`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	rows, err := q.Query(ctx, query, userID, dramaID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer rows.Close()

	out := make([]entitlementRow, 0, 4)
	for rows.Next() {
		var ent entitlementRow
		if err := rows.Scan(&ent.ID, &ent.EpisodeID, &ent.Scope, &ent.From, &ent.Through, &ent.Status, &ent.TxnID); err != nil {
			return nil, apperr.Internal(err)
		}
		out = append(out, ent)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal(err)
	}
	return out, nil
}

// episodeIndex 返回 ep_no ↔ episode_id 双向映射。
func episodeIndex(ctx context.Context, q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, dramaID string) (map[int]string, map[string]int, error) {
	rows, err := q.Query(ctx, `SELECT ep_no, id::text FROM episode WHERE drama_id = $1 ORDER BY ep_no`, dramaID)
	if err != nil {
		return nil, nil, apperr.Internal(err)
	}
	defer rows.Close()

	byNo := map[int]string{}
	byID := map[string]int{}
	for rows.Next() {
		var no int
		var epID string
		if err := rows.Scan(&no, &epID); err != nil {
			return nil, nil, apperr.Internal(err)
		}
		byNo[no] = epID
		byID[epID] = no
	}
	if err := rows.Err(); err != nil {
		return nil, nil, apperr.Internal(err)
	}
	return byNo, byID, nil
}

// planUnlock 在事务内重算价格与覆盖区间，不信任试算快照（§4.6 第 4 步）。
func planUnlock(in api.UnlockInput, policy *unlockPolicy, cov coverage, epNoToID map[int]string) (*unlockPlan, error) {
	price := func(count int) int64 {
		return int64(math.Round(float64(count) * float64(policy.EpisodeCredits) * policy.SeriesDiscount))
	}
	total := policy.TotalEpisodes
	firstUncovered := func(from int) int {
		for no := from; no <= total; no++ {
			if !cov.eps[no] {
				return no
			}
		}
		return 0
	}

	switch in.Scope {
	case api.ScopeEpisode:
		epID, ok := epNoToID[in.EpisodeNo]
		if !ok {
			return nil, apperr.New(apperr.CodeNotFound, "分集不存在或未上架")
		}
		if cov.covers(in.EpisodeNo) {
			return nil, &alreadyUnlockedError{}
		}
		return &unlockPlan{
			Credits:   price(1),
			From:      in.EpisodeNo,
			Through:   in.EpisodeNo,
			Unlocked:  []int{in.EpisodeNo},
			EpisodeID: epID,
			Scene:     "unlock_episode",
		}, nil

	case api.ScopeSeries:
		from := 1
		if cov.hasSeries {
			from = cov.maxThrough + 1
		}
		if from > total {
			return nil, &alreadyUnlockedError{}
		}
		count := 0
		for no := from; no <= total; no++ {
			if !cov.eps[no] {
				count++
			}
		}
		if count == 0 {
			return nil, &alreadyUnlockedError{}
		}
		unlocked := make([]int, 0, total-from+1)
		for no := from; no <= total; no++ {
			unlocked = append(unlocked, no)
		}
		first := firstUncovered(from)
		if first == 0 {
			first = from
		}
		return &unlockPlan{
			Credits:   price(count),
			From:      from,
			Through:   total,
			Unlocked:  unlocked,
			EpisodeID: epNoToID[first],
			Scene:     "unlock_series",
		}, nil

	case api.ScopeSeriesExtension:
		if !cov.hasSeries {
			return nil, apperr.New(apperr.CodeSeriesExtensionRequired, "尚未购买整剧，无法补购新增集")
		}
		from := cov.maxThrough + 1
		if from > total {
			return nil, &alreadyUnlockedError{}
		}
		unlocked := make([]int, 0, total-from+1)
		for no := from; no <= total; no++ {
			unlocked = append(unlocked, no)
		}
		return &unlockPlan{
			Credits:   price(len(unlocked)),
			From:      from,
			Through:   total,
			Unlocked:  unlocked,
			EpisodeID: epNoToID[from],
			Scene:     "series_extension",
		}, nil

	default:
		return nil, apperr.Invalid("不支持的解锁范围: " + string(in.Scope))
	}
}

// QuoteUnlock 试算：事务外读，返回 5 分钟有效的 quote_token。
func (s *service) QuoteUnlock(ctx context.Context, in api.QuoteUnlockInput) (*api.UnlockQuote, error) {
	if in.UserID == "" || in.DramaID == "" {
		return nil, apperr.Invalid("试算需要 user_id 与 drama_id")
	}
	now := s.now().UTC()
	policy, err := s.loadPolicy(ctx, s.pool, in.DramaID, in.CountryCode, now)
	if err != nil {
		return nil, err
	}
	ents, err := loadEntitlements(ctx, s.pool, in.UserID, in.DramaID, false)
	if err != nil {
		return nil, err
	}
	epNoToID, epIDToNo, err := episodeIndex(ctx, s.pool, in.DramaID)
	if err != nil {
		return nil, err
	}
	plan, err := planUnlock(api.UnlockInput{
		UserID: in.UserID, DramaID: in.DramaID, Scope: in.Scope, EpisodeNo: in.EpisodeNo,
	}, policy, buildCoverage(ents, epIDToNo), epNoToID)
	if err == nil && plan.Credits <= 0 {
		// 零价内容应走免费额度，不产生 0 元凭证（credit_entry.amount 恒 >0）。
		return nil, apperr.New(apperr.CodeUnlockDisabled, "该内容当前无需付费解锁")
	}
	if err != nil {
		var already *alreadyUnlockedError
		if errors.As(err, &already) {
			return nil, apperr.New(apperr.CodeAlreadyUnlocked, "该内容已解锁").
				WithData(map[string]any{"txn_no": s.entitlementTxnNo(ctx, s.pool, in.UserID, in.DramaID)})
		}
		return nil, err
	}

	balance := s.availableBalance(ctx, s.pool, in.UserID)
	shortage := int64(0)
	if plan.Credits > balance {
		shortage = plan.Credits - balance
	}
	expiresAt := now.Add(s.quoteTTL)
	token, err := s.signQuote(quotePayload{
		Kind:      "unlock",
		UserID:    in.UserID,
		DramaID:   in.DramaID,
		Scope:     string(in.Scope),
		EpisodeNo: in.EpisodeNo,
		Credits:   plan.Credits,
		From:      plan.From,
		Through:   plan.Through,
		ExpiresAt: expiresAt.Unix(),
		Nonce:     id.NewNonce(),
	})
	if err != nil {
		return nil, err
	}
	return &api.UnlockQuote{
		Scope:          in.Scope,
		Credits:        plan.Credits,
		Balance:        balance,
		Shortage:       shortage,
		CoveredFrom:    plan.From,
		CoveredThrough: plan.Through,
		QuoteToken:     token,
		ExpiresAt:      expiresAt,
	}, nil
}

func (s *service) availableBalance(ctx context.Context, q querier, userID string) int64 {
	var available int64
	if err := q.QueryRow(ctx, `SELECT COALESCE(SUM(balance), 0) FROM credit_account
			WHERE user_id = $1 AND bucket IN ('purchased', 'gift')`, userID).Scan(&available); err != nil {
		return 0
	}
	return available
}

func (s *service) entitlementTxnNo(ctx context.Context, q querier, userID, dramaID string) string {
	var txnNo string
	_ = q.QueryRow(ctx, `SELECT COALESCE(t.txn_no, '')
		FROM unlock_entitlement e
		LEFT JOIN credit_txn t ON t.id = e.credit_txn_id
		WHERE e.user_id = $1 AND e.drama_id = $2
		ORDER BY e.granted_at DESC LIMIT 1`, userID, dramaID).Scan(&txnNo)
	return txnNo
}

// Unlock 执行解锁：扣费、批次、权益、outbox 同事务；playToken 在提交后签发。
func (s *service) Unlock(ctx context.Context, in api.UnlockInput) (*api.UnlockResult, error) {
	if in.UserID == "" || in.DramaID == "" {
		return nil, apperr.Invalid("解锁需要 user_id 与 drama_id")
	}
	if in.CountryCode == "" {
		return nil, apperr.Invalid("解锁需要 country_code")
	}
	if in.IdempotencyKey == "" {
		return nil, apperr.Invalid("写操作必须带 Idempotency-Key")
	}
	now := s.now().UTC()

	// 请求层幂等：先走快路径（已提交的首次结果）。
	if snap, err := s.findIdem(ctx, s.pool, in.UserID, in.IdempotencyKey, now); err != nil {
		return nil, err
	} else if snap != nil {
		return s.replayUnlock(ctx, in, snap, now)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	policy, err := s.loadPolicy(ctx, tx, in.DramaID, in.CountryCode, now)
	if err != nil {
		return nil, err
	}
	accounts, err := s.lockAccounts(ctx, tx, in.UserID)
	if err != nil {
		return nil, err
	}
	if err := ensureNotSuspended(accounts); err != nil {
		return nil, err
	}
	// 拿到账户锁后重新检查幂等记录：并发同键请求在此串行化。
	if snap, err := s.findIdem(ctx, tx, in.UserID, in.IdempotencyKey, now); err != nil {
		return nil, err
	} else if snap != nil {
		if err := tx.Rollback(ctx); err != nil {
			return nil, apperr.Internal(err)
		}
		return s.replayUnlock(ctx, in, snap, now)
	}

	ents, err := loadEntitlements(ctx, tx, in.UserID, in.DramaID, true)
	if err != nil {
		return nil, err
	}
	epNoToID, epIDToNo, err := episodeIndex(ctx, tx, in.DramaID)
	if err != nil {
		return nil, err
	}
	plan, err := planUnlock(in, policy, buildCoverage(ents, epIDToNo), epNoToID)
	if err == nil && plan.Credits <= 0 {
		return nil, apperr.New(apperr.CodeUnlockDisabled, "该内容当前无需付费解锁")
	}
	if err != nil {
		var already *alreadyUnlockedError
		if errors.As(err, &already) {
			if rbErr := tx.Rollback(ctx); rbErr != nil {
				return nil, apperr.Internal(rbErr)
			}
			return nil, apperr.New(apperr.CodeAlreadyUnlocked, "该内容已解锁").
				WithData(map[string]any{"txn_no": s.entitlementTxnNo(ctx, s.pool, in.UserID, in.DramaID)})
		}
		return nil, err
	}

	// 价格保护：试算快照与事务内重算必须一致，否则整体回滚。
	payload, quoteErr := s.verifyQuote(in.QuoteToken, now)
	if quoteErr != nil || payload.Kind != "unlock" ||
		payload.UserID != in.UserID || payload.DramaID != in.DramaID ||
		payload.Scope != string(in.Scope) || payload.EpisodeNo != in.EpisodeNo {
		return nil, s.priceChanged(ctx, tx, in, plan, now)
	}
	if payload.Credits != plan.Credits || payload.From != plan.From || payload.Through != plan.Through {
		return nil, s.priceChanged(ctx, tx, in, plan, now)
	}

	available := accounts.available()
	if available < plan.Credits {
		return nil, apperr.New(apperr.CodeInsufficientCredit,
			fmt.Sprintf("还差 %d 积分，充值后即可解锁", plan.Credits-available)).
			WithData(map[string]any{
				"required":  plan.Credits,
				"available": available,
				"shortage":  plan.Credits - available,
			})
	}

	lots, err := s.loadLotsForUpdate(ctx, tx, in.UserID, now)
	if err != nil {
		return nil, err
	}
	alloc, shortage := allocateFEFO(orderLotsFEFO(lots, now), plan.Credits)
	if shortage > 0 {
		return nil, apperr.New(apperr.CodeInsufficientCredit, "积分不足").
			WithData(map[string]any{"required": plan.Credits, "shortage": shortage})
	}

	txnNo := id.NewTxnNo(now)
	settlementBase := round2(sumSettlementBase(alloc))
	fundSource := deriveFundSource(alloc)
	txnID, err := insertTxn(ctx, tx, txnSpec{
		TxnNo:          txnNo,
		UserID:         in.UserID,
		CountryCode:    in.CountryCode,
		Scene:          plan.Scene,
		FundSource:     fundSource,
		Amount:         plan.Credits,
		DramaID:        in.DramaID,
		EpisodeID:      episodeIDForTxn(plan),
		ContractID:     policy.ContractID,
		SettlementBase: settlementBase,
		ShareRatio:     &policy.ShareRatio,
		IdemKey:        derivedIdemKey(in.UserID, in.DramaID, plan, in),
		CreatedAt:      now,
	})
	if errors.Is(err, errIdemConflict) {
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			return nil, apperr.Internal(rbErr)
		}
		snap, lookErr := s.snapshotFromTxn(ctx, in.UserID, derivedIdemKey(in.UserID, in.DramaID, plan, in))
		if lookErr != nil {
			return nil, lookErr
		}
		if snap == nil {
			return nil, apperr.New(apperr.CodeAlreadyUnlocked, "该内容已解锁")
		}
		return s.replayUnlock(ctx, in, snap, now)
	}
	if err != nil {
		return nil, err
	}

	consumed := make([]api.ConsumedLot, 0, len(alloc))
	entries := make([]entrySpec, 0, len(alloc)+1)
	for _, item := range alloc {
		bucket := item.Lot.Bucket
		acc := accounts[bucket]
		next, err := s.applyDelta(ctx, tx, acc, -item.Amount)
		if err != nil {
			return nil, err
		}
		lotID := item.Lot.ID
		paid := round2(float64(item.Amount) * item.Lot.UnitCost)
		entries = append(entries, entrySpec{
			AccountCode:    userAccountCode(in.UserID, bucket),
			AccountID:      &acc.ID,
			Direction:      "debit",
			Amount:         item.Amount,
			LotID:          &lotID,
			PaidAmount:     paid,
			SettlementBase: paid,
			BalanceAfter:   &next,
		})
		if err := s.consumeLot(ctx, tx, item.Lot, txnID, item.Amount); err != nil {
			return nil, err
		}
		consumed = append(consumed, api.ConsumedLot{
			LotNo:          item.Lot.LotNo,
			FundSource:     item.Lot.FundSource,
			Amount:         item.Amount,
			SettlementBase: paid,
			ExpiresAt:      item.Lot.ExpiresAt,
		})
	}
	entries = append(entries, entrySpec{
		AccountCode: "revenue:unlock",
		Direction:   "credit",
		Amount:      plan.Credits,
	})
	if err := insertEntries(ctx, tx, txnID, entries); err != nil {
		return nil, err
	}

	entID, err := s.insertEntitlement(ctx, tx, in, plan, policy, txnID, now)
	if err != nil {
		var conflict *alreadyUnlockedError
		if errors.As(err, &conflict) {
			if rbErr := tx.Rollback(ctx); rbErr != nil {
				return nil, apperr.Internal(rbErr)
			}
			return nil, apperr.New(apperr.CodeAlreadyUnlocked, "该内容已解锁").
				WithData(map[string]any{"txn_no": conflict.txnNo})
		}
		return nil, err
	}

	if err := insertOutbox(ctx, tx, "unlock.recorded", "drama", in.DramaID, map[string]any{
		"txn_no":          txnNo,
		"user_id":         in.UserID,
		"drama_id":        in.DramaID,
		"scope":           string(in.Scope),
		"episodes":        plan.Unlocked,
		"credits":         plan.Credits,
		"settlement_base": settlementBase,
		"country_code":    in.CountryCode,
	}, now); err != nil {
		return nil, err
	}

	snap := idemSnapshot{
		Operation:      "unlock",
		TxnNo:          txnNo,
		Scope:          string(in.Scope),
		Unlocked:       plan.Unlocked,
		Balance:        accounts.available(),
		EntitlementID:  entID,
		PlayEpisodeID:  plan.EpisodeID,
		Credits:        plan.Credits,
		SettlementBase: settlementBase,
		ConsumedLots:   toSnapshotLots(consumed),
	}
	if err := s.saveIdem(ctx, tx, in.UserID, in.IdempotencyKey, "unlock",
		requestHash(in.DramaID, string(in.Scope), fmt.Sprint(in.EpisodeNo)), snap, now); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperr.Internal(err)
	}

	token, tokenExp, err := s.issuePlayToken(ctx, in.UserID, plan.EpisodeID, in.CountryCode, entID, now)
	if err != nil {
		// 令牌签发失败不回滚权益（§4.6 失败矩阵）：客户端重试走幂等重放。
		return nil, err
	}
	return &api.UnlockResult{
		TxnNo:              txnNo,
		Scope:              in.Scope,
		Unlocked:           plan.Unlocked,
		Balance:            accounts.available(),
		ConsumedLots:       consumed,
		SettlementBase:     settlementBase,
		PlayToken:          token,
		PlayTokenExpiresAt: tokenExp,
		EntitlementID:      entID,
	}, nil
}

// priceChanged 生成 PRICE_CHANGED 并附新报价（金额取自事务内重算结果）。
func (s *service) priceChanged(ctx context.Context, tx pgx.Tx, in api.UnlockInput, plan *unlockPlan, now time.Time) error {
	balance := s.availableBalance(ctx, tx, in.UserID)
	expiresAt := now.Add(s.quoteTTL)
	token, err := s.signQuote(quotePayload{
		Kind: "unlock", UserID: in.UserID, DramaID: in.DramaID, Scope: string(in.Scope),
		EpisodeNo: in.EpisodeNo, Credits: plan.Credits, From: plan.From, Through: plan.Through,
		ExpiresAt: expiresAt.Unix(), Nonce: id.NewNonce(),
	})
	if err != nil {
		return err
	}
	shortage := int64(0)
	if plan.Credits > balance {
		shortage = plan.Credits - balance
	}
	return apperr.New(apperr.CodePriceChanged, "价格已更新，请确认后重试").
		WithData(map[string]any{
			"new_quote": map[string]any{
				"scope":           string(in.Scope),
				"credits":         plan.Credits,
				"balance":         balance,
				"shortage":        shortage,
				"covered_from":    plan.From,
				"covered_through": plan.Through,
				"quote_token":     token,
				"expires_at":      expiresAt,
			},
		})
}

func (s *service) loadLotsForUpdate(ctx context.Context, tx pgx.Tx, userID string, now time.Time) ([]lotRow, error) {
	rows, err := tx.Query(ctx, `SELECT id, lot_no, bucket, fund_source, remaining_amount,
			unit_cost::float8, expires_at, created_at
		FROM credit_lot
		WHERE user_id = $1 AND status = 'active' AND remaining_amount > 0
		  AND (expires_at IS NULL OR expires_at > $2)
		ORDER BY expires_at NULLS LAST, (bucket = 'gift') DESC, created_at, id
		FOR UPDATE`, userID, now)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer rows.Close()

	lots := make([]lotRow, 0, 8)
	for rows.Next() {
		var lot lotRow
		if err := rows.Scan(&lot.ID, &lot.LotNo, &lot.Bucket, &lot.FundSource,
			&lot.Remaining, &lot.UnitCost, &lot.ExpiresAt, &lot.CreatedAt); err != nil {
			return nil, apperr.Internal(err)
		}
		lots = append(lots, lot)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal(err)
	}
	return lots, nil
}

// consumeLot 扣减批次剩余并写 usage(consume)，唯一键保证重放不重复扣。
func (s *service) consumeLot(ctx context.Context, tx pgx.Tx, lot lotRow, txnID, amount int64) error {
	status := "active"
	if lot.Remaining-amount <= 0 {
		status = "depleted"
	}
	if _, err := tx.Exec(ctx, `UPDATE credit_lot
			SET remaining_amount = remaining_amount - $2, status = $3,
			    version = version + 1, updated_at = now()
			WHERE id = $1`, lot.ID, amount, status); err != nil {
		return apperr.Internal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO credit_lot_usage (lot_id, txn_id, kind, amount)
			VALUES ($1, $2, 'consume', $3)
			ON CONFLICT (lot_id, txn_id, kind) DO NOTHING`, lot.ID, txnID, amount); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

// insertEntitlement 写权益；唯一键冲突返回 alreadyUnlockedError（必须整体回滚）。
func (s *service) insertEntitlement(ctx context.Context, tx pgx.Tx, in api.UnlockInput,
	plan *unlockPlan, policy *unlockPolicy, txnID int64, now time.Time) (string, error) {
	var entID string
	var err error
	if in.Scope == api.ScopeEpisode {
		err = tx.QueryRow(ctx, `INSERT INTO unlock_entitlement
				(user_id, drama_id, episode_id, scope, country_code, contract_id, credit_txn_id, granted_at)
				VALUES ($1, $2, $3, 'episode', $4, $5, $6, $7)
				ON CONFLICT DO NOTHING
				RETURNING id::text`,
			in.UserID, in.DramaID, plan.EpisodeID, in.CountryCode, policy.ContractID, txnID, now).Scan(&entID)
	} else {
		err = tx.QueryRow(ctx, `INSERT INTO unlock_entitlement
				(user_id, drama_id, episode_id, scope, country_code,
				 covered_from_ep_no, covered_through_ep_no, coverage_snapshot_total,
				 covers_future, contract_id, credit_txn_id, granted_at)
				VALUES ($1, $2, NULL, $3, $4, $5, $6, $7, $8, $9, $10, $11)
				ON CONFLICT DO NOTHING
				RETURNING id::text`,
			in.UserID, in.DramaID, string(in.Scope), in.CountryCode,
			plan.From, plan.Through, policy.TotalEpisodes, policy.SeriesCoversFuture,
			policy.ContractID, txnID, now).Scan(&entID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", &alreadyUnlockedError{txnNo: s.entitlementTxnNo(ctx, tx, in.UserID, in.DramaID)}
	}
	if err != nil {
		return "", apperr.Internal(err)
	}
	return entID, nil
}

// replayUnlock 回放首次业务结果并重新签发 playToken（绝不回放旧令牌）。
func (s *service) replayUnlock(ctx context.Context, in api.UnlockInput, snap *idemSnapshot, now time.Time) (*api.UnlockResult, error) {
	status := ""
	entID := snap.EntitlementID
	if entID != "" {
		if err := s.pool.QueryRow(ctx, `SELECT status FROM unlock_entitlement WHERE id = $1`, entID).Scan(&status); err != nil {
			return nil, apperr.Internal(err)
		}
	}
	if status != "active" {
		return nil, apperr.New(apperr.CodeForbidden, "解锁权益已失效，请重新解锁")
	}

	balance := s.availableBalance(ctx, s.pool, in.UserID)
	token, tokenExp, err := s.issuePlayToken(ctx, in.UserID, snap.PlayEpisodeID, in.CountryCode, entID, now)
	if err != nil {
		return nil, err
	}
	scope := api.UnlockScope(snap.Scope)
	if scope == "" {
		scope = in.Scope
	}
	return &api.UnlockResult{
		TxnNo:              snap.TxnNo,
		Scope:              scope,
		Unlocked:           snap.Unlocked,
		Balance:            balance,
		ConsumedLots:       fromSnapshotLots(snap.ConsumedLots),
		SettlementBase:     snap.SettlementBase,
		PlayToken:          token,
		PlayTokenExpiresAt: tokenExp,
		EntitlementID:      entID,
		Replayed:           true,
		TokenReissued:      true,
	}, nil
}

// snapshotFromTxn 在"凭证已提交但幂等记录缺失"时重建业务结果。
func (s *service) snapshotFromTxn(ctx context.Context, userID, idemKey string) (*idemSnapshot, error) {
	var (
		snap     idemSnapshot
		txnID    int64
		dramaID  string
		entID    string
		scope    string
		from, to int
		epID     string
	)
	err := s.pool.QueryRow(ctx, `SELECT t.id, t.txn_no, COALESCE(t.drama_id::text, ''),
			t.amount, t.settlement_base::float8
		FROM credit_txn t WHERE t.idem_key = $1 AND t.user_id = $2`,
		idemKey, userID).Scan(&txnID, &snap.TxnNo, &dramaID, &snap.Credits, &snap.SettlementBase)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}

	err = s.pool.QueryRow(ctx, `SELECT id::text, scope, COALESCE(covered_from_ep_no, 0),
			COALESCE(covered_through_ep_no, 0), COALESCE(episode_id::text, '')
		FROM unlock_entitlement WHERE credit_txn_id = $1
		ORDER BY granted_at LIMIT 1`, txnID).Scan(&entID, &scope, &from, &to, &epID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.Internal(err)
	}
	snap.EntitlementID = entID
	snap.Scope = scope
	snap.PlayEpisodeID = epID
	if snap.Scope == string(api.ScopeEpisode) && epID != "" {
		var epNo int
		if qerr := s.pool.QueryRow(ctx, `SELECT ep_no FROM episode WHERE id = $1`, epID).Scan(&epNo); qerr == nil {
			snap.Unlocked = []int{epNo}
		}
	} else if scope != "" {
		for no := from; no <= to; no++ {
			snap.Unlocked = append(snap.Unlocked, no)
		}
		if snap.PlayEpisodeID == "" && from > 0 {
			_ = s.pool.QueryRow(ctx, `SELECT id::text FROM episode
				WHERE drama_id = $1 AND ep_no = $2`, dramaID, from).Scan(&snap.PlayEpisodeID)
		}
	}

	rows, err := s.pool.Query(ctx, `SELECT l.lot_no, l.fund_source, e.amount,
			e.settlement_base::float8, l.expires_at
		FROM credit_entry e JOIN credit_lot l ON l.id = e.lot_id
		WHERE e.txn_id = $1 AND e.direction = 'debit' AND e.lot_id IS NOT NULL
		ORDER BY e.id`, txnID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var lot apiConsumedLot
		if err := rows.Scan(&lot.LotNo, &lot.FundSource, &lot.Amount, &lot.SettlementBase, &lot.ExpiresAt); err != nil {
			return nil, apperr.Internal(err)
		}
		snap.ConsumedLots = append(snap.ConsumedLots, lot)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal(err)
	}
	return &snap, nil
}

func (s *service) issuePlayToken(ctx context.Context, userID, episodeID, countryCode, entID string, now time.Time) (string, time.Time, error) {
	if s.playback == nil || episodeID == "" {
		return "", time.Time{}, nil
	}
	token, err := s.playback.IssuePlayToken(ctx, playbackapi.IssuePlayTokenInput{
		EpisodeID:     episodeID,
		Subject:       "user:" + userID,
		CountryCode:   countryCode,
		Scope:         playbackapi.ScopeUnlocked,
		EntitlementID: entID,
	})
	if err != nil {
		return "", time.Time{}, err
	}
	return token.Token, token.ExpiresAt, nil
}

func sumSettlementBase(alloc []allocation) float64 {
	var total float64
	for _, item := range alloc {
		total += float64(item.Amount) * item.Lot.UnitCost
	}
	return total
}

func deriveFundSource(alloc []allocation) string {
	seen := map[string]bool{}
	for _, item := range alloc {
		seen[item.Lot.FundSource] = true
	}
	if len(seen) == 1 {
		for fs := range seen {
			return fs
		}
	}
	if len(seen) == 0 {
		return "paid"
	}
	return "mixed"
}

func episodeIDForTxn(plan *unlockPlan) string {
	if plan.Scene == "unlock_episode" {
		return plan.EpisodeID
	}
	return ""
}

// derivedIdemKey 是账本层幂等键：同一业务动作（同集 / 同区间）只能有一条凭证。
func derivedIdemKey(userID, dramaID string, plan *unlockPlan, in api.UnlockInput) string {
	switch in.Scope {
	case api.ScopeEpisode:
		return fmt.Sprintf("unlock:%s:%s:E%d", userID, dramaID, in.EpisodeNo)
	case api.ScopeSeriesExtension:
		return fmt.Sprintf("unlock:%s:%s:X%d-%d", userID, dramaID, plan.From, plan.Through)
	default:
		return fmt.Sprintf("unlock:%s:%s:S%d-%d", userID, dramaID, plan.From, plan.Through)
	}
}

func toSnapshotLots(lots []api.ConsumedLot) []apiConsumedLot {
	out := make([]apiConsumedLot, 0, len(lots))
	for _, lot := range lots {
		out = append(out, apiConsumedLot{
			LotNo: lot.LotNo, FundSource: lot.FundSource, Amount: lot.Amount,
			SettlementBase: lot.SettlementBase, ExpiresAt: lot.ExpiresAt,
		})
	}
	return out
}

func fromSnapshotLots(lots []apiConsumedLot) []api.ConsumedLot {
	out := make([]api.ConsumedLot, 0, len(lots))
	for _, lot := range lots {
		out = append(out, api.ConsumedLot{
			LotNo: lot.LotNo, FundSource: lot.FundSource, Amount: lot.Amount,
			SettlementBase: lot.SettlementBase, ExpiresAt: lot.ExpiresAt,
		})
	}
	return out
}
