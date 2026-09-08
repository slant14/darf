package billing

import (
	"testing"
	"time"

	"github.com/darf/portal/internal/domain"
)

func TestDiscountTiersDoNotStack(t *testing.T) {
	// Exactly one tier applies — the highest the quantity reaches — so the
	// boundaries are what matter.
	cases := []struct{ qty, want int }{
		{1, 0}, {9, 0},
		{10, 5}, {24, 5},
		{25, 10}, {39, 10},
		{40, 20}, {99, 20},
		{100, 25}, {5000, 25},
	}
	for _, c := range cases {
		if got := DiscountPct(c.qty); got != c.want {
			t.Errorf("DiscountPct(%d) = %d%%, want %d%%", c.qty, got, c.want)
		}
	}
}

func TestUnitPriceFollowsThePlan(t *testing.T) {
	if got := UnitPriceCents(domain.PlanMonthly); got != 500 {
		t.Errorf("monthly unit price = %d cents, want 500", got)
	}
	if got := UnitPriceCents(domain.PlanYearly); got != 400 {
		t.Errorf("yearly unit price = %d cents, want 400", got)
	}
}

func TestPeriodQuota(t *testing.T) {
	if got := PeriodQuota(domain.PlanMonthly); got != 15 {
		t.Errorf("monthly quota = %d, want 15", got)
	}
	if got := PeriodQuota(domain.PlanYearly); got != 100 {
		t.Errorf("yearly quota = %d, want 100", got)
	}
}

func TestQuoteArithmetic(t *testing.T) {
	cases := []struct {
		plan              domain.BillingPlan
		qty               int
		wantPct           int
		wantSubtotal      int
		wantTotal         int
		wantEffectiveUnit int
	}{
		// Monthly, $5.00 a code.
		{domain.PlanMonthly, 1, 0, 500, 500, 500},
		{domain.PlanMonthly, 9, 0, 4500, 4500, 500},
		{domain.PlanMonthly, 10, 5, 5000, 4750, 475},
		{domain.PlanMonthly, 25, 10, 12500, 11250, 450},
		{domain.PlanMonthly, 40, 20, 20000, 16000, 400},
		{domain.PlanMonthly, 100, 25, 50000, 37500, 375},
		// Yearly, $4.00 a code.
		{domain.PlanYearly, 1, 0, 400, 400, 400},
		{domain.PlanYearly, 10, 5, 4000, 3800, 380},
		{domain.PlanYearly, 25, 10, 10000, 9000, 360},
		{domain.PlanYearly, 40, 20, 16000, 12800, 320},
		{domain.PlanYearly, 100, 25, 40000, 30000, 300},
	}
	for _, c := range cases {
		q, err := NewQuote(c.plan, c.qty)
		if err != nil {
			t.Fatalf("NewQuote(%s, %d): %v", c.plan, c.qty, err)
		}
		if q.DiscountPct != c.wantPct {
			t.Errorf("%s ×%d: discount %d%%, want %d%%", c.plan, c.qty, q.DiscountPct, c.wantPct)
		}
		if q.SubtotalCents != c.wantSubtotal {
			t.Errorf("%s ×%d: subtotal %d, want %d", c.plan, c.qty, q.SubtotalCents, c.wantSubtotal)
		}
		if q.TotalCents != c.wantTotal {
			t.Errorf("%s ×%d: total %d, want %d", c.plan, c.qty, q.TotalCents, c.wantTotal)
		}
		if q.EffectiveUnitCents != c.wantEffectiveUnit {
			t.Errorf("%s ×%d: effective unit %d, want %d", c.plan, c.qty, q.EffectiveUnitCents, c.wantEffectiveUnit)
		}
		if q.SubtotalCents-q.DiscountCents != q.TotalCents {
			t.Errorf("%s ×%d: subtotal - discount != total", c.plan, c.qty)
		}
	}
}

func TestQuoteRejectsImpossibleOrders(t *testing.T) {
	for _, qty := range []int{0, -1, MaxOrderQuantity + 1} {
		if _, err := NewQuote(domain.PlanMonthly, qty); err == nil {
			t.Errorf("NewQuote(monthly, %d) was accepted", qty)
		}
	}
	if _, err := NewQuote(domain.BillingPlan("weekly"), 10); err == nil {
		t.Error("an unknown plan was accepted")
	}
}

func TestNextTierGuidesTowardsTheNextDiscount(t *testing.T) {
	q, _ := NewQuote(domain.PlanMonthly, 8)
	if q.NextTier == nil || q.NextTier.MinQuantity != 10 || q.NextTier.Missing != 2 {
		t.Fatalf("at 8 codes the next tier should be 10 (2 more), got %+v", q.NextTier)
	}
	q, _ = NewQuote(domain.PlanMonthly, 26)
	if q.NextTier == nil || q.NextTier.MinQuantity != 40 || q.NextTier.DiscountPct != 20 {
		t.Fatalf("at 26 codes the next tier should be 40 at 20%%, got %+v", q.NextTier)
	}
	q, _ = NewQuote(domain.PlanMonthly, 100)
	if q.NextTier != nil {
		t.Fatalf("the top tier has nothing above it, got %+v", q.NextTier)
	}
}

func TestPeriodKeyFollowsTheBillingAnniversary(t *testing.T) {
	start := time.Date(2026, 3, 20, 9, 0, 0, 0, time.UTC)

	monthly := func(y int, m time.Month, d int) string {
		return PeriodKey(domain.PlanMonthly, start, time.Date(y, m, d, 12, 0, 0, 0, time.UTC))
	}
	// The first period runs from the 20th to the 19th of the next month.
	if got, want := monthly(2026, 3, 20), "m:2026-03-20"; got != want {
		t.Errorf("start day: %s, want %s", got, want)
	}
	if got, want := monthly(2026, 4, 19), "m:2026-03-20"; got != want {
		t.Errorf("day before the anniversary: %s, want %s", got, want)
	}
	if got, want := monthly(2026, 4, 20), "m:2026-04-20"; got != want {
		t.Errorf("on the anniversary: %s, want %s", got, want)
	}
	if got, want := monthly(2027, 1, 5), "m:2026-12-20"; got != want {
		t.Errorf("across the new year: %s, want %s", got, want)
	}
	// A date before the subscription started still resolves to the first period.
	if got, want := monthly(2026, 1, 1), "m:2026-03-20"; got != want {
		t.Errorf("before the start: %s, want %s", got, want)
	}

	yearly := func(y int, m time.Month, d int) string {
		return PeriodKey(domain.PlanYearly, start, time.Date(y, m, d, 12, 0, 0, 0, time.UTC))
	}
	if got, want := yearly(2026, 12, 31), "y:2026-03-20"; got != want {
		t.Errorf("same subscription year: %s, want %s", got, want)
	}
	if got, want := yearly(2027, 3, 19), "y:2026-03-20"; got != want {
		t.Errorf("day before the yearly anniversary: %s, want %s", got, want)
	}
	if got, want := yearly(2027, 3, 20), "y:2027-03-20"; got != want {
		t.Errorf("on the yearly anniversary: %s, want %s", got, want)
	}
}

func TestFormatCents(t *testing.T) {
	for _, c := range []struct {
		cents int
		want  string
	}{{0, "0.00"}, {5, "0.05"}, {500, "5.00"}, {37500, "375.00"}, {11250, "112.50"}} {
		if got := FormatCents(c.cents); got != c.want {
			t.Errorf("FormatCents(%d) = %q, want %q", c.cents, got, c.want)
		}
	}
}
