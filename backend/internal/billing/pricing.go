// Package billing holds the commercial rules of the club product: how many
// activation codes a subscription includes, what extra codes cost, and when a
// club's quota is topped up. It is pure arithmetic with no I/O so the pricing a
// club is shown and the pricing it is charged come from the same tested code.
package billing

import (
	"fmt"
	"time"

	"github.com/darf/portal/internal/domain"
)

// Plan quotas: how many activation codes the subscription includes per period.
const (
	MonthlyQuota = 15  // per month, on the club's billing anniversary
	YearlyQuota  = 100 // per year
)

// Extra codes beyond the quota. The yearly plan buys them cheaper.
const (
	MonthlyUnitCents = 500 // $5.00 per code
	YearlyUnitCents  = 400 // $4.00 per code
)

// Tier is a volume discount. Tiers never stack: exactly one applies, the
// highest whose threshold the order reaches.
type Tier struct {
	MinQuantity int
	DiscountPct int
}

// Tiers are ordered from the largest threshold down, which is also the order
// the portal's calculator renders them in.
var Tiers = []Tier{
	{MinQuantity: 100, DiscountPct: 25},
	{MinQuantity: 40, DiscountPct: 20},
	{MinQuantity: 25, DiscountPct: 10},
	{MinQuantity: 10, DiscountPct: 5},
}

// MaxOrderQuantity caps a single order. Clubs can order as many codes as they
// like, but one order is bounded so a typo cannot invoice six figures.
const MaxOrderQuantity = 10000

// PeriodQuota returns the number of codes a plan grants each period.
func PeriodQuota(plan domain.BillingPlan) int {
	if plan == domain.PlanYearly {
		return YearlyQuota
	}
	return MonthlyQuota
}

// UnitPriceCents returns the undiscounted price of one extra code.
func UnitPriceCents(plan domain.BillingPlan) int {
	if plan == domain.PlanYearly {
		return YearlyUnitCents
	}
	return MonthlyUnitCents
}

// DiscountPct returns the single tier discount that applies to a quantity.
func DiscountPct(quantity int) int {
	for _, t := range Tiers {
		if quantity >= t.MinQuantity {
			return t.DiscountPct
		}
	}
	return 0
}

// Quote is the full price breakdown for an order of extra codes.
type Quote struct {
	Plan               domain.BillingPlan `json:"plan"`
	Quantity           int                `json:"quantity"`
	UnitPriceCents     int                `json:"unit_price_cents"`
	DiscountPct        int                `json:"discount_pct"`
	SubtotalCents      int                `json:"subtotal_cents"`
	DiscountCents      int                `json:"discount_cents"`
	TotalCents         int                `json:"total_cents"`
	EffectiveUnitCents int                `json:"effective_unit_cents"`
	// NextTier is the cheapest upgrade hint: order this many more codes and the
	// next discount applies. Nil once the top tier is reached.
	NextTier *NextTier `json:"next_tier"`
}

// NextTier tells a club how close it is to the next discount.
type NextTier struct {
	MinQuantity int `json:"min_quantity"`
	DiscountPct int `json:"discount_pct"`
	Missing     int `json:"missing"`
}

// NewQuote prices an order. The discount is rounded down to whole cents, so the
// club is never charged a fraction more than the advertised percentage.
func NewQuote(plan domain.BillingPlan, quantity int) (Quote, error) {
	if !plan.Valid() {
		return Quote{}, fmt.Errorf("billing: unknown plan %q", plan)
	}
	if quantity <= 0 {
		return Quote{}, fmt.Errorf("billing: quantity must be at least 1")
	}
	if quantity > MaxOrderQuantity {
		return Quote{}, fmt.Errorf("billing: quantity must be at most %d", MaxOrderQuantity)
	}

	unit := UnitPriceCents(plan)
	pct := DiscountPct(quantity)
	subtotal := unit * quantity
	discount := subtotal * pct / 100
	total := subtotal - discount

	q := Quote{
		Plan:               plan,
		Quantity:           quantity,
		UnitPriceCents:     unit,
		DiscountPct:        pct,
		SubtotalCents:      subtotal,
		DiscountCents:      discount,
		TotalCents:         total,
		EffectiveUnitCents: total / quantity,
		NextTier:           nextTier(quantity),
	}
	return q, nil
}

func nextTier(quantity int) *NextTier {
	var best *Tier
	for i := range Tiers {
		t := Tiers[i]
		if quantity < t.MinQuantity && (best == nil || t.MinQuantity < best.MinQuantity) {
			best = &Tiers[i]
		}
	}
	if best == nil {
		return nil
	}
	return &NextTier{
		MinQuantity: best.MinQuantity,
		DiscountPct: best.DiscountPct,
		Missing:     best.MinQuantity - quantity,
	}
}

// PeriodKey identifies the club's current billing period, counted from the day
// the subscription started rather than from the calendar, so a club that joined
// on the 20th is topped up on the 20th. The key is stored on the ledger row, and
// its uniqueness is what makes granting the quota idempotent.
func PeriodKey(plan domain.BillingPlan, start, now time.Time) string {
	start, now = start.UTC(), now.UTC()
	if now.Before(start) {
		now = start
	}
	if plan == domain.PlanYearly {
		years := now.Year() - start.Year()
		if years > 0 && now.Before(start.AddDate(years, 0, 0)) {
			years--
		}
		return "y:" + start.AddDate(years, 0, 0).Format("2006-01-02")
	}
	months := (now.Year()-start.Year())*12 + int(now.Month()) - int(start.Month())
	if months > 0 && now.Before(start.AddDate(0, months, 0)) {
		months--
	}
	return "m:" + start.AddDate(0, months, 0).Format("2006-01-02")
}

// FormatCents renders a cent amount as a plain decimal string ("1 234.50" is a
// display concern; the API always speaks integer cents).
func FormatCents(cents int) string {
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}
