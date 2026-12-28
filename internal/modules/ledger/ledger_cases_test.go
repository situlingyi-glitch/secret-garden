package ledger

import (
	"testing"
	"time"

	"github.com/secret-garden/secret-garden/internal/modules/ledger/api"
	"github.com/secret-garden/secret-garden/internal/modules/playback"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// TestC3GiftExpire 用例 C3：赠送过期转收入；冻结部分不过期，退回时立即转收入。
func TestC3GiftExpire(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 50})
	e.grantGift(50, e.clock.Now().Add(time.Hour), "gift-c3")

	// 先冻结 20（冻结部分不参与过期），再让批次过期。
	if _, err := e.svc.Freeze(e.ctx, api.FreezeInput{
		UserID: e.userID, CountryCode: "US", TaskNo: "T-C3", Credits: 20,
	}); err != nil {
		t.Fatalf("冻结失败: %v", err)
	}
	e.clock.Set(e.clock.Now().Add(2 * time.Hour))

	res, err := e.svc.ExpireGiftLots(e.ctx, 100)
	if err != nil {
		t.Fatalf("过期跑批失败: %v", err)
	}
	if res.ExpiredLots != 1 || res.Credits != 30 {
		t.Fatalf("过期期望 1 个批次 / 30 积分（冻结 20 不过期），实际 %+v", res)
	}
	var status string
	var remaining int64
	if err := e.pool.QueryRow(e.ctx, `SELECT status, remaining_amount FROM credit_lot
		WHERE user_id = $1 AND bucket = 'gift'`, e.userID).Scan(&status, &remaining); err != nil {
		t.Fatalf("查询批次失败: %v", err)
	}
	if status != "expired" || remaining != 0 {
		t.Fatalf("批次期望 expired/0，实际 %s/%d", status, remaining)
	}
	if got := e.count(`SELECT count(*) FROM credit_entry e JOIN credit_txn t ON t.id = e.txn_id
		WHERE t.scene = 'gift_expire' AND e.account_code = 'income:breakage'`); got != 1 {
		t.Fatalf("gift_expire 收入分录期望 1 条，实际 %d", got)
	}

	// 解冻回退到已过期批次：立即再转收入，不允许复活。
	release, err := e.svc.ReleaseTask(e.ctx, api.ReleaseInput{UserID: e.userID, TaskNo: "T-C3"})
	if err != nil {
		t.Fatalf("解冻失败: %v", err)
	}
	if release.Returned != 20 {
		t.Fatalf("解冻期望退回 20，实际 %+v", release)
	}
	var breakage int64
	if err := e.pool.QueryRow(e.ctx, `SELECT COALESCE(SUM(e.amount), 0) FROM credit_entry e
		JOIN credit_txn t ON t.id = e.txn_id
		WHERE t.scene = 'gift_expire' AND e.account_code = 'income:breakage'`).Scan(&breakage); err != nil {
		t.Fatalf("查询收入合计失败: %v", err)
	}
	if breakage != 50 {
		t.Fatalf("过期转收入合计期望 50，实际 %d", breakage)
	}
	wallet, err := e.svc.Wallet(e.ctx, e.userID)
	if err != nil {
		t.Fatalf("查询钱包失败: %v", err)
	}
	if wallet.Available != 0 || wallet.Frozen != 0 {
		t.Fatalf("过期后钱包期望全 0，实际 %+v", wallet)
	}
	assertInvariants(t, e.pool)
}

// TestC8ReplayAndSeriesCross 用例 C8：幂等重放重签 playToken；整剧只按剩余集数扣费；
// 试算过期返回 PRICE_CHANGED 且不产生任何分录。
func TestC8ReplayAndSeriesCross(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 50, totalEpisodes: 10})
	e.grantPaid("OD-C8", 1000, 100)

	first := e.mustUnlock(api.ScopeEpisode, 1, "c8-e1")
	e.mustUnlock(api.ScopeEpisode, 2, "c8-e2")
	e.mustUnlock(api.ScopeEpisode, 3, "c8-e3")

	stale := e.quote(api.ScopeSeries, 0)
	if stale.Credits != 350 {
		t.Fatalf("整剧试算期望 7×50=350，实际 %d", stale.Credits)
	}
	e.mustUnlock(api.ScopeEpisode, 4, "c8-e4")

	beforeTxn := e.count(`SELECT count(*) FROM credit_txn`)
	_, err := e.svc.Unlock(e.ctx, api.UnlockInput{
		UserID: e.userID, DramaID: e.dramaID, Scope: api.ScopeSeries,
		QuoteToken: stale.QuoteToken, CountryCode: "US", IdempotencyKey: "c8-series-stale",
	})
	requireCode(t, err, apperr.CodePriceChanged)
	if got := e.count(`SELECT count(*) FROM credit_txn`); got != beforeTxn {
		t.Fatalf("PRICE_CHANGED 不应产生凭证，期望 %d 实际 %d", beforeTxn, got)
	}

	fresh := e.quote(api.ScopeSeries, 0)
	if fresh.Credits != 300 {
		t.Fatalf("重新试算期望 6×50=300，实际 %d", fresh.Credits)
	}
	series := e.mustUnlock(api.ScopeSeries, 0, "c8-series")
	if series.Balance != 500 {
		t.Fatalf("整剧后余额期望 500（1000 − 4×50 − 300），实际 %d", series.Balance)
	}
	var seriesAmount int64
	if err := e.pool.QueryRow(e.ctx, `SELECT amount FROM credit_txn WHERE scene = 'unlock_series'`).Scan(&seriesAmount); err != nil {
		t.Fatalf("整剧凭证缺失: %v", err)
	}
	if seriesAmount != 300 {
		t.Fatalf("整剧凭证金额期望 300（只算剩余集），实际 %d", seriesAmount)
	}

	// 幂等重放：同一 Idempotency-Key 返回同一 txn_no，但 playToken 必须重签。
	replay, err := e.svc.Unlock(e.ctx, api.UnlockInput{
		UserID: e.userID, DramaID: e.dramaID, Scope: api.ScopeEpisode, EpisodeNo: 1,
		QuoteToken: "", CountryCode: "US", IdempotencyKey: "c8-e1",
	})
	if err != nil {
		t.Fatalf("重放失败: %v", err)
	}
	if replay.TxnNo != first.TxnNo || !replay.Replayed || !replay.TokenReissued {
		t.Fatalf("重放期望同一 txn_no 且 replayed/token_reissued，实际 %+v", replay)
	}
	if replay.PlayToken == first.PlayToken || replay.PlayToken == "" {
		t.Fatal("重放必须重新签发 playToken，不得回放旧令牌")
	}
	claims, err := playback.VerifyToken([]byte(testPlayTokenSecret), replay.PlayToken, e.clock.Now())
	if err != nil {
		t.Fatalf("重放令牌验签失败: %v", err)
	}
	if claims.Subject != "user:"+e.userID || claims.Region != "US" || claims.Scope != "unlocked" {
		t.Fatalf("令牌 claims 不符合三元绑定: %+v", claims)
	}
	if claims.EpisodeID != e.episodes[1] {
		t.Fatalf("令牌应绑定 E1 的 episode_id，实际 %s", claims.EpisodeID)
	}
	assertInvariants(t, e.pool)
}

// TestC11SeriesExtension 用例 C11：连续补购各建新行，原整剧行不变，重复提交幂等。
func TestC11SeriesExtension(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 50, totalEpisodes: 80})
	e.grantPaid("OD-C11", 100000, 10000) // unit_cost 0.1

	first := e.mustUnlock(api.ScopeSeries, 0, "c11-s1")
	if first.Balance != 100000-4000 {
		t.Fatalf("整剧 80 集应扣 4000，余额期望 96000，实际 %d", first.Balance)
	}

	e.addEpisodes(81, 90)
	quote2 := e.quote(api.ScopeSeriesExtension, 0)
	if quote2.Credits != 500 || quote2.CoveredFrom != 81 || quote2.CoveredThrough != 90 {
		t.Fatalf("补购 1 试算期望 500 / 81-90，实际 %+v", quote2)
	}
	if _, err := e.svc.Unlock(e.ctx, api.UnlockInput{
		UserID: e.userID, DramaID: e.dramaID, Scope: api.ScopeSeriesExtension,
		QuoteToken: quote2.QuoteToken, CountryCode: "US", IdempotencyKey: "c11-ext1",
	}); err != nil {
		t.Fatalf("补购 1 失败: %v", err)
	}

	e.addEpisodes(91, 100)
	quote3 := e.quote(api.ScopeSeriesExtension, 0)
	if quote3.Credits != 500 || quote3.CoveredFrom != 91 || quote3.CoveredThrough != 100 {
		t.Fatalf("补购 2 试算期望 500 / 91-100，实际 %+v", quote3)
	}
	if _, err := e.svc.Unlock(e.ctx, api.UnlockInput{
		UserID: e.userID, DramaID: e.dramaID, Scope: api.ScopeSeriesExtension,
		QuoteToken: quote3.QuoteToken, CountryCode: "US", IdempotencyKey: "c11-ext2",
	}); err != nil {
		t.Fatalf("补购 2 失败: %v", err)
	}

	// 重复提交同一区间：命中唯一键/已覆盖，返回 ALREADY_UNLOCKED 且不扣费。
	balanceBefore := e.available()
	_, err := e.svc.Unlock(e.ctx, api.UnlockInput{
		UserID: e.userID, DramaID: e.dramaID, Scope: api.ScopeSeriesExtension,
		QuoteToken: quote3.QuoteToken, CountryCode: "US", IdempotencyKey: "c11-ext2-repeat",
	})
	requireCode(t, err, apperr.CodeAlreadyUnlocked)
	if e.available() != balanceBefore {
		t.Fatalf("重复补购不应扣费，余额 %d → %d", balanceBefore, e.available())
	}

	rows, err := e.pool.Query(e.ctx, `SELECT COALESCE(covered_from_ep_no, 0), COALESCE(covered_through_ep_no, 0), scope
		FROM unlock_entitlement WHERE user_id = $1 AND drama_id = $2 AND episode_id IS NULL
		ORDER BY covered_from_ep_no`, e.userID, e.dramaID)
	if err != nil {
		t.Fatalf("查询区间权益失败: %v", err)
	}
	defer rows.Close()
	type rng struct {
		from, to int
		scope    string
	}
	var got []rng
	for rows.Next() {
		var r rng
		if err := rows.Scan(&r.from, &r.to, &r.scope); err != nil {
			t.Fatalf("扫描区间失败: %v", err)
		}
		got = append(got, r)
	}
	want := []rng{{1, 80, "series"}, {81, 90, "series_extension"}, {91, 100, "series_extension"}}
	if len(got) != len(want) {
		t.Fatalf("区间行期望 %+v，实际 %+v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("区间行期望 %+v，实际 %+v", want, got)
		}
	}
	assertInvariants(t, e.pool)
}
