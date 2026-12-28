package ledger

import (
	"context"
	"io"
	"log/slog"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/secret-garden/secret-garden/internal/modules/ledger/api"
	"github.com/secret-garden/secret-garden/internal/modules/playback"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
	"github.com/secret-garden/secret-garden/internal/platform/testdb"
)

const (
	testQuoteSecret     = "test-quote-secret"
	testPlayTokenSecret = "test-play-secret"
)

// fakeClock 让过期、结算期间与令牌有效期在测试中可控。
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

type envOpts struct {
	episodeCredits int64
	totalEpisodes  int
	seriesDiscount float64
	shareRatio     float64
}

// env 是一套已建好国家 / 用户 / 合同 / 剧集 / 国家策略的最小测试环境。
type env struct {
	t      *testing.T
	ctx    context.Context
	pool   *pgxpool.Pool
	svc    api.Service
	clock  *fakeClock
	userID string

	contractID string
	dramaID    string
	episodes   map[int]string
}

func newEnv(t *testing.T, opts envOpts) *env {
	t.Helper()
	if opts.totalEpisodes == 0 {
		opts.totalEpisodes = 12
	}
	if opts.seriesDiscount == 0 {
		opts.seriesDiscount = 1
	}
	if opts.shareRatio == 0 {
		opts.shareRatio = 0.5
	}

	pool := testdb.New(t)
	ctx := context.Background()
	clock := &fakeClock{now: time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)}

	e := &env{t: t, ctx: ctx, pool: pool, clock: clock, episodes: map[int]string{}}
	e.exec(`INSERT INTO country_region (country_code, currency) VALUES ('US', 'USD')`)
	e.scan(&e.userID, `INSERT INTO users (email, country_code) VALUES ('u1@example.com', 'US') RETURNING id`)
	e.scan(&e.contractID, `INSERT INTO content_contract
			(contract_no, share_ratio, allow_unlock_sale, series_covers_future, effective_from, effective_to)
			VALUES ('CT-1', $1, true, false, '2026-01-01', '2027-12-31') RETURNING id`, opts.shareRatio)
	e.scan(&e.dramaID, `INSERT INTO drama (slug, contract_id, country_code, title, total_episodes, status)
			VALUES ('d-1', $1, 'US', '测试剧', $2, 'published') RETURNING id`, e.contractID, opts.totalEpisodes)
	e.exec(`INSERT INTO contract_territory (contract_id, country_code, exclusive, effective_from, effective_to)
			VALUES ($1, 'US', true, '2026-01-01', '2027-12-31')`, e.contractID)
	e.exec(`INSERT INTO drama_country_policy (drama_id, country_code, visible, free_episodes, episode_credits, series_discount)
			VALUES ($1, 'US', true, 10, $2, $3)`, e.dramaID, opts.episodeCredits, opts.seriesDiscount)
	e.addEpisodes(1, opts.totalEpisodes)

	pb := playback.New(playback.Config{Pool: pool, Secret: testPlayTokenSecret, Now: clock.Now})
	e.svc = New(Config{
		Pool:        pool,
		Playback:    pb,
		Now:         clock.Now,
		QuoteSecret: testQuoteSecret,
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	return e
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(e.ctx, sql, args...); err != nil {
		e.t.Fatalf("执行 SQL 失败: %v\nSQL: %s", err, sql)
	}
}

func (e *env) scan(dest *string, sql string, args ...any) {
	e.t.Helper()
	if err := e.pool.QueryRow(e.ctx, sql, args...).Scan(dest); err != nil {
		e.t.Fatalf("执行 SQL 失败: %v\nSQL: %s", err, sql)
	}
}

// addEpisodes 追加分集，用于 C11 的"新增集"场景。
func (e *env) addEpisodes(from, to int) {
	e.t.Helper()
	for no := from; no <= to; no++ {
		var id string
		if err := e.pool.QueryRow(e.ctx,
			`INSERT INTO episode (drama_id, ep_no, title, status) VALUES ($1, $2, $3, 'published') RETURNING id`,
			e.dramaID, no, "第"+strconv.Itoa(no)+"集").Scan(&id); err != nil {
			e.t.Fatalf("写入分集失败: %v", err)
		}
		e.episodes[no] = id
	}
	if err := e.pool.QueryRow(e.ctx,
		`UPDATE drama SET total_episodes = $2 WHERE id = $1 RETURNING total_episodes`,
		e.dramaID, to).Scan(new(int)); err != nil {
		e.t.Fatalf("更新总集数失败: %v", err)
	}
}

func (e *env) grantPaid(orderNo string, credits int64, paid float64) *api.GrantResult {
	e.t.Helper()
	res, err := e.svc.Grant(e.ctx, api.GrantInput{
		UserID:      e.userID,
		CountryCode: "US",
		Bucket:      "purchased",
		FundSource:  "paid",
		Source:      "recharge",
		SourceRef:   orderNo,
		Credits:     credits,
		PaidAmount:  paid,
		Currency:    "USD",
		IdemKey:     "recharge:" + orderNo,
	})
	if err != nil {
		e.t.Fatalf("充值发放失败: %v", err)
	}
	return res
}

func (e *env) grantGift(credits int64, expiresAt time.Time, ref string) *api.GrantResult {
	e.t.Helper()
	res, err := e.svc.Grant(e.ctx, api.GrantInput{
		UserID:      e.userID,
		CountryCode: "US",
		Bucket:      "gift",
		FundSource:  "gift",
		Source:      "gift_register",
		SourceRef:   ref,
		Credits:     credits,
		ExpiresAt:   &expiresAt,
		IdemKey:     "gift:" + ref,
	})
	if err != nil {
		e.t.Fatalf("赠送发放失败: %v", err)
	}
	return res
}

// addPayment 写入一笔成功支付流水，用于退款渠道拆分与回填校验。
func (e *env) addPayment(orderNo, channel string, amount float64) {
	e.t.Helper()
	e.exec(`INSERT INTO payment_transaction
			(order_no, user_id, country_code, channel, channel_txn_id, amount, currency, status)
			VALUES ($1, $2, 'US', $3, $4, $5, 'USD', 'succeeded')`,
		orderNo, e.userID, channel, channel+"-"+orderNo, amount)
}

func (e *env) quote(scope api.UnlockScope, epNo int) *api.UnlockQuote {
	e.t.Helper()
	q, err := e.svc.QuoteUnlock(e.ctx, api.QuoteUnlockInput{
		UserID:      e.userID,
		DramaID:     e.dramaID,
		Scope:       scope,
		EpisodeNo:   epNo,
		CountryCode: "US",
	})
	if err != nil {
		e.t.Fatalf("试算失败: %v", err)
	}
	return q
}

func (e *env) unlock(scope api.UnlockScope, epNo int, key string) (*api.UnlockResult, error) {
	e.t.Helper()
	q, err := e.svc.QuoteUnlock(e.ctx, api.QuoteUnlockInput{
		UserID:      e.userID,
		DramaID:     e.dramaID,
		Scope:       scope,
		EpisodeNo:   epNo,
		CountryCode: "US",
	})
	if err != nil {
		return nil, err
	}
	return e.svc.Unlock(e.ctx, api.UnlockInput{
		UserID:         e.userID,
		DramaID:        e.dramaID,
		Scope:          scope,
		EpisodeNo:      epNo,
		QuoteToken:     q.QuoteToken,
		CountryCode:    "US",
		IdempotencyKey: key,
	})
}

func (e *env) mustUnlock(scope api.UnlockScope, epNo int, key string) *api.UnlockResult {
	e.t.Helper()
	res, err := e.unlock(scope, epNo, key)
	if err != nil {
		e.t.Fatalf("解锁失败: %v", err)
	}
	return res
}

func (e *env) available() int64 {
	e.t.Helper()
	w, err := e.svc.Wallet(e.ctx, e.userID)
	if err != nil {
		e.t.Fatalf("查询钱包失败: %v", err)
	}
	return w.Available
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(e.ctx, sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("计数查询失败: %v\nSQL: %s", err, sql)
	}
	return n
}

func requireCode(t *testing.T, err error, code string) *apperr.Error {
	t.Helper()
	if err == nil {
		t.Fatalf("期望错误码 %s，实际成功", code)
	}
	appErr, ok := apperr.As(err)
	if !ok {
		t.Fatalf("期望 *apperr.Error(%s)，实际 %T: %v", code, err, err)
	}
	if appErr.Code != code {
		t.Fatalf("期望错误码 %s，实际 %s（%v）", code, appErr.Code, err)
	}
	return appErr
}
