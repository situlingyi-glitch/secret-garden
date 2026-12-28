package ledger

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/secret-garden/secret-garden/internal/platform/apperr"
	"github.com/secret-garden/secret-garden/internal/platform/id"
)

// errIdemConflict 表示账本层幂等键冲突（重复业务动作被写两次凭证）。
var errIdemConflict = errors.New("ledger: 凭证幂等键冲突")

// errAlreadyUnlocked 表示权益唯一键命中（并发或已购买），调用方需整体回滚。
type alreadyUnlockedError struct {
	txnNo string
}

func (e *alreadyUnlockedError) Error() string { return "ledger: 该内容已解锁" }

// accountRow 是三桶账户的内存视图；行锁由 lockAccounts 保证。
type accountRow struct {
	ID        int64
	Bucket    string
	Balance   int64
	Suspended bool
}

type accountSet map[string]*accountRow

// available 是用户可支配余额（purchased + gift）。
func (a accountSet) available() int64 {
	return a["purchased"].Balance + a["gift"].Balance
}

// lockAccounts 补齐三桶账户并按 bucket 升序加行锁（frozen → gift → purchased）。
// 一次锁全三桶：只锁 purchased 会让赠送扣减绕过行锁，出现并发超扣（§4.6 第 2 步）。
func (s *service) lockAccounts(ctx context.Context, tx pgx.Tx, userID string) (accountSet, error) {
	if _, err := tx.Exec(ctx, `INSERT INTO credit_account (user_id, bucket)
			VALUES ($1, 'purchased'), ($1, 'gift'), ($1, 'frozen')
			ON CONFLICT (user_id, bucket) DO NOTHING`, userID); err != nil {
		return nil, apperr.Internal(err)
	}

	rows, err := tx.Query(ctx, `SELECT id, bucket, balance, suspended FROM credit_account
			WHERE user_id = $1 AND bucket IN ('purchased', 'gift', 'frozen')
			ORDER BY bucket
			FOR UPDATE`, userID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer rows.Close()

	accounts := make(accountSet, 3)
	for rows.Next() {
		acc := &accountRow{}
		if err := rows.Scan(&acc.ID, &acc.Bucket, &acc.Balance, &acc.Suspended); err != nil {
			return nil, apperr.Internal(err)
		}
		accounts[acc.Bucket] = acc
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal(err)
	}
	if len(accounts) != 3 {
		return nil, apperr.Internal(fmt.Errorf("三桶账户不完整: 实际 %d 个", len(accounts)))
	}
	return accounts, nil
}

// applyDelta 在行锁保护下更新账户余额，并返回变动后余额（用于 balance_after）。
func (s *service) applyDelta(ctx context.Context, tx pgx.Tx, acc *accountRow, delta int64) (int64, error) {
	next := acc.Balance + delta
	if next < 0 {
		return 0, apperr.New(apperr.CodeInsufficientCredit, "积分不足")
	}
	if _, err := tx.Exec(ctx, `UPDATE credit_account
			SET balance = $2, version = version + 1, updated_at = now()
			WHERE id = $1`, acc.ID, next); err != nil {
		return 0, apperr.Internal(err)
	}
	acc.Balance = next
	return next, nil
}

// ensureNotSuspended 拒绝已因对账差异被冻结账户的扣费类操作（§4.11 失败处理）。
func ensureNotSuspended(accounts accountSet) error {
	for _, bucket := range []string{"purchased", "gift", "frozen"} {
		if acc := accounts[bucket]; acc != nil && acc.Suspended {
			return apperr.New(apperr.CodeForbidden, "账户对账异常已冻结，请联系客服")
		}
	}
	return nil
}

// entrySpec 是一条分录。
type entrySpec struct {
	AccountCode    string
	AccountID      *int64
	Direction      string
	Amount         int64
	LotID          *int64
	PaidAmount     float64
	SettlementBase float64
	BalanceAfter   *int64
}

func insertEntries(ctx context.Context, tx pgx.Tx, txnID int64, specs []entrySpec) error {
	for _, e := range specs {
		if _, err := tx.Exec(ctx, `INSERT INTO credit_entry
				(txn_id, account_code, account_id, direction, amount, lot_id,
				 paid_amount, settlement_base, balance_after)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			txnID, e.AccountCode, e.AccountID, e.Direction, e.Amount, e.LotID,
			round2(e.PaidAmount), round2(e.SettlementBase), e.BalanceAfter); err != nil {
			return apperr.Internal(err)
		}
	}
	return nil
}

// txnSpec 是凭证头。
type txnSpec struct {
	TxnNo          string
	UserID         string
	CountryCode    string
	Scene          string
	FundSource     string
	Amount         int64
	BizRef         string
	DramaID        string
	EpisodeID      string
	ContractID     string
	SettlementBase float64
	ShareRatio     *float64
	IdemKey        string
	CreatedAt      time.Time
}

// insertTxn 写凭证头；幂等键冲突返回 errIdemConflict 供调用方走重放。
func insertTxn(ctx context.Context, tx pgx.Tx, spec txnSpec) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO credit_txn
			(txn_no, user_id, country_code, scene, fund_source, amount, biz_ref,
			 drama_id, episode_id, contract_id, settlement_base, share_ratio_snapshot,
			 idem_key, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
			RETURNING id`,
		spec.TxnNo, spec.UserID, spec.CountryCode, spec.Scene, spec.FundSource, spec.Amount,
		nullString(spec.BizRef), nullString(spec.DramaID), nullString(spec.EpisodeID),
		nullString(spec.ContractID), round2(spec.SettlementBase), spec.ShareRatio,
		spec.IdemKey, spec.CreatedAt).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return 0, errIdemConflict
		}
		return 0, apperr.Internal(err)
	}
	return id, nil
}

// insertOutbox 在业务事务内写事件（F2：投递失败可重试，事实不丢）。
func insertOutbox(ctx context.Context, tx pgx.Tx, eventType, aggregateType, aggregateID string, payload any, now time.Time) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return apperr.Internal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO outbox_event
			(id, type, schema_version, aggregate_type, aggregate_id, payload, created_at)
			VALUES ($1, $2, 1, $3, $4, $5, $6)`,
		id.NewUUID(), eventType, aggregateType, aggregateID, body, now); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

// idemSnapshot 是请求层幂等缓存的业务结果；不含 playToken（§4.6）。
type idemSnapshot struct {
	Operation      string             `json:"operation"`
	TxnNo          string             `json:"txn_no"`
	Scope          string             `json:"scope"`
	Unlocked       []int              `json:"unlocked"`
	Balance        int64              `json:"balance"`
	EntitlementID  string             `json:"entitlement_id"`
	PlayEpisodeID  string             `json:"play_episode_id"`
	Credits        int64              `json:"credits"`
	SettlementBase float64            `json:"settlement_base"`
	ConsumedLots   []apiConsumedLot   `json:"consumed_lots"`
	RefundNo       string             `json:"refund_no,omitempty"`
	RefundAmount   float64            `json:"refund_amount,omitempty"`
	Currency       string             `json:"currency,omitempty"`
	Refunds        []apiChannelRefund `json:"refunds,omitempty"`
}

// apiChannelRefund 是落库快照用的按渠道退款明细。
type apiChannelRefund struct {
	Channel  string  `json:"channel"`
	Credits  int64   `json:"credits"`
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

// apiConsumedLot 是落库快照用的批次明细结构。
type apiConsumedLot struct {
	LotNo          string     `json:"lot_no"`
	FundSource     string     `json:"fund_source"`
	Amount         int64      `json:"amount"`
	SettlementBase float64    `json:"settlement_base"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
}

// findIdem 读取未过期的幂等记录；不存在返回 (nil, nil)。
func (s *service) findIdem(ctx context.Context, q querier, userID, key string, now time.Time) (*idemSnapshot, error) {
	var raw []byte
	err := q.QueryRow(ctx, `SELECT response FROM idempotency_record
			WHERE user_id = $1 AND idem_key = $2 AND expires_at > $3`,
		userID, key, now).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	var snap idemSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, apperr.Internal(err)
	}
	return &snap, nil
}

// saveIdem 写入请求层幂等快照；重复键保留首次结果。
func (s *service) saveIdem(ctx context.Context, tx pgx.Tx, userID, key, operation, requestHash string, snap idemSnapshot, now time.Time) error {
	body, err := json.Marshal(snap)
	if err != nil {
		return apperr.Internal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO idempotency_record
			(user_id, idem_key, operation, request_hash, response, txn_no, created_at, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (user_id, idem_key) DO NOTHING`,
		userID, key, operation, requestHash, body, snap.TxnNo, now, now.Add(s.idemTTL)); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

// requestHash 用于识别同一个幂等键被复用到不同请求。
func requestHash(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

// quotePayload 是试算令牌载荷：价格保护 + 区间快照（§4.6 第 4 步）。
type quotePayload struct {
	Kind      string `json:"k"` // unlock | refund | cancel
	UserID    string `json:"u"`
	DramaID   string `json:"d,omitempty"`
	OrderNo   string `json:"o,omitempty"`
	TaskNo    string `json:"t,omitempty"`
	Scope     string `json:"s,omitempty"`
	EpisodeNo int    `json:"e,omitempty"`
	Credits   int64  `json:"c,omitempty"`
	From      int    `json:"f,omitempty"`
	Through   int    `json:"h,omitempty"`
	Amount    string `json:"a,omitempty"`
	ExpiresAt int64  `json:"x"`
	Nonce     string `json:"n"`
}

var errBadQuote = errors.New("ledger: 试算令牌无效或已过期")

func (s *service) signQuote(p quotePayload) (string, error) {
	if len(s.quoteSecret) == 0 {
		return "", apperr.Internal(fmt.Errorf("试算令牌密钥未配置"))
	}
	body, err := json.Marshal(p)
	if err != nil {
		return "", apperr.Internal(err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(body)
	mac := hmac.New(sha256.New, s.quoteSecret)
	mac.Write([]byte(encoded))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encoded + "." + sig, nil
}

func (s *service) verifyQuote(token string, now time.Time) (*quotePayload, error) {
	sep := -1
	for i := len(token) - 1; i >= 0; i-- {
		if token[i] == '.' {
			sep = i
			break
		}
	}
	if sep <= 0 {
		return nil, errBadQuote
	}
	encoded, sig := token[:sep], token[sep+1:]
	mac := hmac.New(sha256.New, s.quoteSecret)
	mac.Write([]byte(encoded))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(sig)) {
		return nil, errBadQuote
	}
	body, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errBadQuote
	}
	var p quotePayload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, errBadQuote
	}
	if time.Unix(p.ExpiresAt, 0).Before(now) {
		return nil, errBadQuote
	}
	return &p, nil
}

// querier 抽象 *pgxpool.Pool 与 pgx.Tx 的公共查询能力。
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func nullString(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func nullInt64(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

// round2 按财务口径保留 2 位小数（USD）。
func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func itoa64(v int64) string {
	return strconv.FormatInt(v, 10)
}
