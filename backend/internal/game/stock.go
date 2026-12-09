package game

import (
	"time"
)

type Limits struct {
	Capacity int
	Recovery time.Duration
}

type Stock struct {
	Remaining int
	NextAt    *time.Time
}

type Allowance struct {
	Remaining int        `json:"remaining"`
	Limit     int        `json:"limit"`
	Ready     bool       `json:"ready"`
	NextAt    *time.Time `json:"nextAt"`
}

// Recovery advances the original clock, never the time of a page view or another care.
func RecoverStock(now time.Time, stock Stock, cfg Limits) Stock {
	stock.Remaining = max(0, min(cfg.Capacity, stock.Remaining))
	if stock.Remaining == cfg.Capacity {
		return Stock{Remaining: cfg.Capacity}
	}
	if stock.NextAt == nil {
		next := now.Add(cfg.Recovery)
		stock.NextAt = &next
	}
	if !now.Before(*stock.NextAt) {
		elapsed := 1 + int(now.Sub(*stock.NextAt)/cfg.Recovery)
		stock.Remaining = min(cfg.Capacity, stock.Remaining+elapsed)
		if stock.Remaining == cfg.Capacity {
			return Stock{Remaining: cfg.Capacity}
		}
		next := stock.NextAt.Add(time.Duration(elapsed) * cfg.Recovery)
		stock.NextAt = &next
	}
	return stock
}

func UseStock(now time.Time, stock Stock, cfg Limits) (Stock, bool) {
	stock = RecoverStock(now, stock, cfg)
	if stock.Remaining == 0 {
		return stock, false
	}
	if stock.NextAt == nil {
		next := now.Add(cfg.Recovery)
		stock.NextAt = &next
	}
	stock.Remaining--
	return stock, true
}

func Availability(now time.Time, stock Stock, cfg Limits) Allowance {
	stock = RecoverStock(now, stock, cfg)
	return Allowance{stock.Remaining, cfg.Capacity, stock.Remaining > 0, stock.NextAt}
}

// Anonymous use is carried into an account without adding a second full stock.
func MergeStock(now time.Time, source, target Stock, cfg Limits) Stock {
	source, target = RecoverStock(now, source, cfg), RecoverStock(now, target, cfg)
	merged := Stock{Remaining: max(0, source.Remaining+target.Remaining-cfg.Capacity)}
	if merged.Remaining == cfg.Capacity {
		return merged
	}
	merged.NextAt = target.NextAt
	if source.NextAt != nil && (merged.NextAt == nil || source.NextAt.After(*merged.NextAt)) {
		merged.NextAt = source.NextAt
	}
	return RecoverStock(now, merged, cfg)
}
