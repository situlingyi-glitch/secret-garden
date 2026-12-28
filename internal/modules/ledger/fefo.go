package ledger

import (
	"sort"
	"time"
)

// lotRow 是参与 FEFO 扣减的批次视图。
type lotRow struct {
	ID         int64
	LotNo      string
	Bucket     string
	FundSource string
	Remaining  int64
	UnitCost   float64
	ExpiresAt  *time.Time
	CreatedAt  time.Time
}

// allocation 是一次扣减命中的批次与数量。
type allocation struct {
	Lot    lotRow
	Amount int64
}

// orderLotsFEFO 按 §4.10 固定顺序排序并过滤不可用批次：
// expires_at 升序（NULL 最后）→ 同到期日 gift 先于 purchased → created_at → id。
func orderLotsFEFO(lots []lotRow, now time.Time) []lotRow {
	usable := make([]lotRow, 0, len(lots))
	for _, lot := range lots {
		if lot.Remaining <= 0 {
			continue
		}
		if lot.ExpiresAt != nil && !lot.ExpiresAt.After(now) {
			continue // 已过期：由过期扫描转收入，不参与扣减
		}
		usable = append(usable, lot)
	}

	sort.SliceStable(usable, func(i, j int) bool {
		a, b := usable[i], usable[j]
		switch {
		case a.ExpiresAt == nil && b.ExpiresAt != nil:
			return false
		case a.ExpiresAt != nil && b.ExpiresAt == nil:
			return true
		case a.ExpiresAt != nil && b.ExpiresAt != nil && !a.ExpiresAt.Equal(*b.ExpiresAt):
			return a.ExpiresAt.Before(*b.ExpiresAt)
		}
		// 同到期日：gift 先于 purchased
		if (a.Bucket == "gift") != (b.Bucket == "gift") {
			return a.Bucket == "gift"
		}
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.Before(b.CreatedAt)
		}
		return a.ID < b.ID
	})
	return usable
}

// allocateFEFO 按顺序跨批次拆分；余额不足时返回缺口且不返回部分结果。
// 顺序固定是避免并发死锁与"先扣长期、过期浪费"的前提。
func allocateFEFO(lots []lotRow, amount int64) ([]allocation, int64) {
	if amount <= 0 {
		return nil, 0
	}
	var total int64
	for _, lot := range lots {
		total += lot.Remaining
	}
	if total < amount {
		return nil, amount - total
	}

	remaining := amount
	out := make([]allocation, 0, 4)
	for _, lot := range lots {
		if remaining == 0 {
			break
		}
		take := lot.Remaining
		if take > remaining {
			take = remaining
		}
		out = append(out, allocation{Lot: lot, Amount: take})
		remaining -= take
	}
	return out, 0
}
