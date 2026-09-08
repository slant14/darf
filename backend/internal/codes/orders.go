package codes

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/darf/portal/internal/billing"
	"github.com/darf/portal/internal/domain"
)

const orderCols = `id, club_id, quantity, plan, unit_price_cents, discount_pct,
	subtotal_cents, total_cents, status, created_by, created_at, paid_at`

func scanOrder(row scanner) (*domain.QROrder, error) {
	var o domain.QROrder
	var plan, status string
	err := row.Scan(&o.ID, &o.ClubID, &o.Quantity, &plan, &o.UnitPriceCents, &o.DiscountPct,
		&o.SubtotalCents, &o.TotalCents, &status, &o.CreatedBy, &o.CreatedAt, &o.PaidAt)
	if err != nil {
		return nil, err
	}
	o.Plan = domain.BillingPlan(plan)
	o.Status = domain.OrderStatus(status)
	return &o, nil
}

// CreateOrder prices a quantity against the club's current plan and records the
// order. Prices are snapshotted on the row, so a later plan change never
// re-prices an order the club has already seen.
func (s *Service) CreateOrder(ctx context.Context, club *domain.Club, userID string, quantity int) (*domain.QROrder, error) {
	quote, err := billing.NewQuote(club.Plan, quantity)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", domain.ErrConflict, err.Error())
	}
	return scanOrder(s.pool.QueryRow(ctx, `
		INSERT INTO qr_orders
			(club_id, quantity, plan, unit_price_cents, discount_pct, subtotal_cents,
			 total_cents, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING `+orderCols,
		club.ID, quote.Quantity, string(quote.Plan), quote.UnitPriceCents, quote.DiscountPct,
		quote.SubtotalCents, quote.TotalCents, nullIfEmpty(userID)))
}

// MarkPaid settles an order and credits the club with the codes it bought.
// Payment capture itself is out of scope — the portal's checkout is a stub and
// DARF staff can also settle an order after an offline invoice — but the credit
// grant is real and idempotent: a paid order can never be credited twice.
func (s *Service) MarkPaid(ctx context.Context, clubID, orderID string) (*domain.QROrder, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	where := "id = $1 AND status = 'pending'"
	args := []any{orderID}
	if clubID != "" {
		where += " AND club_id = $2"
		args = append(args, clubID)
	}
	order, err := scanOrder(tx.QueryRow(ctx, `
		UPDATE qr_orders SET status = 'paid', paid_at = now()
		WHERE `+where+` RETURNING `+orderCols, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrConflict
	}
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO qr_credits (club_id, delta, reason, order_id, note)
		VALUES ($1, $2, 'purchase', $3, $4)`,
		order.ClubID, order.Quantity, order.ID,
		fmt.Sprintf("order of %d codes", order.Quantity)); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return order, nil
}

// CancelOrder withdraws an order that has not been paid.
func (s *Service) CancelOrder(ctx context.Context, clubID, orderID string) (*domain.QROrder, error) {
	order, err := scanOrder(s.pool.QueryRow(ctx, `
		UPDATE qr_orders SET status = 'cancelled'
		WHERE id = $1 AND club_id = $2 AND status = 'pending'
		RETURNING `+orderCols, orderID, clubID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrConflict
	}
	return order, err
}

// OrderRow is a listing row; ClubName is filled only for the admin listing.
type OrderRow struct {
	Order    *domain.QROrder
	ClubName string
}

// ListOrders returns orders newest-first. An empty clubID lists every club's
// orders, which is the admin view.
func (s *Service) ListOrders(ctx context.Context, clubID string, status domain.OrderStatus, cursorTime *time.Time, cursorID string, limit int) ([]OrderRow, error) {
	where, args, i := []string{}, []any{}, 1
	if clubID != "" {
		where = append(where, fmt.Sprintf("o.club_id = $%d", i))
		args = append(args, clubID)
		i++
	}
	if status != "" {
		where = append(where, fmt.Sprintf("o.status = $%d", i))
		args = append(args, string(status))
		i++
	}
	if cursorTime != nil {
		where = append(where, fmt.Sprintf("(o.created_at, o.id) < ($%d, $%d)", i, i+1))
		args = append(args, *cursorTime, cursorID)
		i += 2
	}
	q := `SELECT o.id, o.club_id, o.quantity, o.plan, o.unit_price_cents, o.discount_pct,
			o.subtotal_cents, o.total_cents, o.status, o.created_by, o.created_at, o.paid_at, c.name
		FROM qr_orders o JOIN clubs c ON c.id = o.club_id`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += fmt.Sprintf(" ORDER BY o.created_at DESC, o.id DESC LIMIT $%d", i)
	args = append(args, limit)

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OrderRow{}
	for rows.Next() {
		var o domain.QROrder
		var plan, status, clubName string
		if err := rows.Scan(&o.ID, &o.ClubID, &o.Quantity, &plan, &o.UnitPriceCents, &o.DiscountPct,
			&o.SubtotalCents, &o.TotalCents, &status, &o.CreatedBy, &o.CreatedAt, &o.PaidAt, &clubName); err != nil {
			return nil, err
		}
		o.Plan = domain.BillingPlan(plan)
		o.Status = domain.OrderStatus(status)
		out = append(out, OrderRow{Order: &o, ClubName: clubName})
	}
	return out, rows.Err()
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
