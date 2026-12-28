package ledger

import (
	"testing"
	"time"
)

func ts(base time.Time, days int) *time.Time {
	v := base.Add(time.Duration(days) * 24 * time.Hour)
	return &v
}

// TestOrderLotsFEFO 覆盖 §4.10 的固定扣减顺序：
// expires_at 升序（NULL 最后）→ 同到期日 gift 先于 purchased → created_at → id。
func TestOrderLotsFEFO(t *testing.T) {
	now := time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)
	lots := []lotRow{
		{ID: 1, Bucket: "purchased", Remaining: 100},
		{ID: 2, Bucket: "gift", ExpiresAt: ts(now, 30), Remaining: 50},
		{ID: 3, Bucket: "gift", ExpiresAt: ts(now, 10), Remaining: 20, CreatedAt: now.Add(-1 * time.Hour)},
		{ID: 4, Bucket: "gift", ExpiresAt: ts(now, 10), Remaining: 20, CreatedAt: now.Add(-2 * time.Hour)},
		{ID: 5, Bucket: "gift", ExpiresAt: ts(now, 10), Remaining: 20, CreatedAt: now.Add(-2 * time.Hour)},
		{ID: 6, Bucket: "gift", ExpiresAt: ts(now, -1), Remaining: 20}, // 已过期：不参与
		{ID: 7, Bucket: "gift", ExpiresAt: ts(now, 5), Remaining: 0},   // 无剩余：不参与
	}

	ordered := orderLotsFEFO(lots, now)
	got := make([]int64, 0, len(ordered))
	for _, lot := range ordered {
		got = append(got, lot.ID)
	}
	want := []int64{4, 5, 3, 2, 1}
	if len(got) != len(want) {
		t.Fatalf("批次数量期望 %d，实际 %d（%v）", len(want), len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("FEFO 顺序期望 %v，实际 %v", want, got)
		}
	}
}

// TestAllocateFEFO 覆盖混桶支付：跨批次拆分且借贷金额守恒。
func TestAllocateFEFO(t *testing.T) {
	now := time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)
	lots := orderLotsFEFO([]lotRow{
		{ID: 1, Bucket: "purchased", Remaining: 100, UnitCost: 0.1},
		{ID: 2, Bucket: "gift", ExpiresAt: ts(now, 30), Remaining: 50},
	}, now)

	alloc, shortage := allocateFEFO(lots, 60)
	if shortage != 0 {
		t.Fatalf("不应出现缺口，实际 shortage=%d", shortage)
	}
	if len(alloc) != 2 || alloc[0].Lot.ID != 2 || alloc[0].Amount != 50 ||
		alloc[1].Lot.ID != 1 || alloc[1].Amount != 10 {
		t.Fatalf("混桶拆分期望 gift 50 + purchased 10，实际 %+v", alloc)
	}
}

// TestAllocateFEFOInsufficient 余额不足时返回缺口，不产生部分扣减结果。
func TestAllocateFEFOInsufficient(t *testing.T) {
	now := time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)
	lots := orderLotsFEFO([]lotRow{
		{ID: 1, Bucket: "purchased", Remaining: 30},
		{ID: 2, Bucket: "gift", ExpiresAt: ts(now, 30), Remaining: 20},
	}, now)

	if _, shortage := allocateFEFO(lots, 80); shortage != 30 {
		t.Fatalf("缺口期望 30，实际 %d", shortage)
	}
}
