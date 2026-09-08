package codes

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/darf/portal/internal/auth"
	"github.com/darf/portal/internal/billing"
	"github.com/darf/portal/internal/domain"
	"github.com/darf/portal/internal/httpx"
	"github.com/darf/portal/internal/qrcode"
	"github.com/darf/portal/internal/view"
)

// ClubStore is the slice of the clubs repo the handler needs; it is an
// interface so codes does not import clubs (which would be a cycle through
// auth's identity store).
type ClubStore interface {
	GetClub(ctx context.Context, id string) (*domain.Club, error)
}

// Handler serves the club's activation codes, credit balance and orders.
type Handler struct {
	svc   *Service
	clubs ClubStore
}

func NewHandler(svc *Service, clubs ClubStore) *Handler {
	return &Handler{svc: svc, clubs: clubs}
}

func (h *Handler) club(w http.ResponseWriter, r *http.Request) (*domain.Club, bool) {
	p := auth.MustPrincipal(r.Context())
	c, err := h.clubs.GetClub(r.Context(), p.ClubID)
	if err != nil {
		writeErr(w, r, err)
		return nil, false
	}
	return c, true
}

// codeDTO renders a code together with its QR payload.
func (h *Handler) codeDTO(c *domain.ActivationCode, studentName string) view.CodeDTO {
	dto := view.NewCodeDTO(c, h.svc.Payload(c.Code))
	dto.StudentName = studentName
	return dto
}

// ---- credits ----------------------------------------------------------------

// Credits reports the club's activation-code balance, granting the current
// period's quota on the way if it is due.
func (h *Handler) Credits(w http.ResponseWriter, r *http.Request) {
	club, ok := h.club(w, r)
	if !ok {
		return
	}
	c, err := h.svc.Balance(r.Context(), club)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, creditsDTO(c))
}

func creditsDTO(c Credits) view.CreditsDTO {
	return view.CreditsDTO{
		Plan:           c.Plan,
		PeriodQuota:    c.PeriodQuota,
		PeriodKey:      c.PeriodKey,
		GrantedTotal:   c.GrantedTotal,
		PurchasedTotal: c.PurchasedTotal,
		IssuedTotal:    c.IssuedTotal,
		Balance:        c.Balance,
		UnitPriceCents: c.UnitPriceCents,
	}
}

// ---- codes ------------------------------------------------------------------

func (h *Handler) ListCodes(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	limit := httpx.LimitParam(r, 20, 100)
	f := CodeFilter{
		ClubID:    p.ClubID,
		StudentID: r.URL.Query().Get("student_id"),
		Search:    r.URL.Query().Get("search"),
	}
	if s := r.URL.Query().Get("status"); s != "" {
		st := domain.CodeStatus(s)
		if !st.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid status filter"))
			return
		}
		f.Status = st
	}
	cur, hasCur, err := httpx.DecodeCursor(r.URL.Query().Get("cursor"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var ct *time.Time
	if hasCur {
		ct = &cur.CreatedAt
	}
	rows, err := h.svc.ListCodes(r.Context(), f, ct, cur.ID, limit+1)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	items := make([]view.CodeDTO, 0, limit)
	var next *string
	for idx, row := range rows {
		if idx == limit {
			c := httpx.Cursor{CreatedAt: rows[idx-1].Code.IssuedAt, ID: rows[idx-1].Code.ID}.Encode()
			next = &c
			break
		}
		items = append(items, h.codeDTO(row.Code, row.StudentName))
	}
	httpx.JSON(w, r, http.StatusOK, view.Page[view.CodeDTO]{Items: items, NextCursor: next})
}

type issueRequest struct {
	Reason string `json:"reason"`
}

type codeWithQR struct {
	view.CodeDTO
	QR view.QRDTO `json:"qr"`
}

// IssueForStudent hands the student in the URL a new code. This is both the
// first issue and the "changed phone or SIM" replacement — the reason field is
// what tells the two apart in the club's history.
func (h *Handler) IssueForStudent(w http.ResponseWriter, r *http.Request) {
	club, ok := h.club(w, r)
	if !ok {
		return
	}
	var req issueRequest
	if r.ContentLength > 0 {
		if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	reason := domain.CodeReason(req.Reason)
	if req.Reason == "" {
		reason = domain.ReasonInitial
	}
	if !reason.Valid() {
		httpx.WriteError(w, r, httpx.ErrValidation("reason must be one of: initial, device_change, lost, other"))
		return
	}

	code, err := h.svc.Issue(r.Context(), club, chi.URLParam(r, "id"), reason)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	h.writeCodeWithQR(w, r, http.StatusCreated, code)
}

// GetStudentCode returns the student's live code with its QR matrix, ready to
// print or show on screen.
func (h *Handler) GetStudentCode(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	code, err := h.svc.LiveCodeFor(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if code.ClubID != p.ClubID {
		httpx.WriteError(w, r, httpx.ErrNotFound("activation code not found"))
		return
	}
	h.writeCodeWithQR(w, r, http.StatusOK, code)
}

func (h *Handler) writeCodeWithQR(w http.ResponseWriter, r *http.Request, status int, code *domain.ActivationCode) {
	payload := h.svc.Payload(code.Code)
	symbol, err := qrcode.Encode(payload)
	if err != nil {
		httpx.WriteError(w, r, httpx.ErrInternal())
		return
	}
	httpx.JSON(w, r, status, codeWithQR{
		CodeDTO: view.NewCodeDTO(code, payload),
		QR:      view.QRDTO{Payload: payload, Size: symbol.Size, Modules: symbol.Rows()},
	})
}

func (h *Handler) RevokeCode(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	code, err := h.svc.Revoke(r.Context(), p.ClubID, chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewCodeDTO(code, h.svc.Payload(code.Code)))
}

// ---- orders -----------------------------------------------------------------

// Quote prices a hypothetical order. The portal's calculator mirrors this
// arithmetic locally for instant feedback; this endpoint is the authority.
func (h *Handler) Quote(w http.ResponseWriter, r *http.Request) {
	club, ok := h.club(w, r)
	if !ok {
		return
	}
	quantity, err := strconv.Atoi(r.URL.Query().Get("quantity"))
	if err != nil {
		httpx.WriteError(w, r, httpx.ErrValidation("quantity must be a whole number"))
		return
	}
	quote, err := billing.NewQuote(club.Plan, quantity)
	if err != nil {
		httpx.WriteError(w, r, httpx.ErrValidation(err.Error()))
		return
	}
	httpx.JSON(w, r, http.StatusOK, quote)
}

// Pricing exposes the full price list so the calculator can render the tier
// table without hard-coding it in the client.
func (h *Handler) Pricing(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, r, http.StatusOK, map[string]any{
		"tiers": billing.Tiers,
		"plans": map[string]any{
			string(domain.PlanMonthly): map[string]int{
				"unit_price_cents": billing.MonthlyUnitCents,
				"period_quota":     billing.MonthlyQuota,
			},
			string(domain.PlanYearly): map[string]int{
				"unit_price_cents": billing.YearlyUnitCents,
				"period_quota":     billing.YearlyQuota,
			},
		},
		"max_order_quantity": billing.MaxOrderQuantity,
	})
}

type orderRequest struct {
	Quantity int `json:"quantity"`
}

func (h *Handler) CreateOrderHandler(w http.ResponseWriter, r *http.Request) {
	club, ok := h.club(w, r)
	if !ok {
		return
	}
	p := auth.MustPrincipal(r.Context())
	var req orderRequest
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	order, err := h.svc.CreateOrder(r.Context(), club, p.ID, req.Quantity)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			httpx.WriteError(w, r, httpx.ErrValidation(err.Error()))
			return
		}
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, view.NewOrderDTO(order))
}

func (h *Handler) ListOrdersHandler(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	h.listOrders(w, r, p.ClubID)
}

// AdminListOrders lists every club's orders so DARF staff can settle them.
func (h *Handler) AdminListOrders(w http.ResponseWriter, r *http.Request) {
	h.listOrders(w, r, r.URL.Query().Get("club_id"))
}

func (h *Handler) listOrders(w http.ResponseWriter, r *http.Request, clubID string) {
	limit := httpx.LimitParam(r, 20, 100)
	var status domain.OrderStatus
	if s := r.URL.Query().Get("status"); s != "" {
		status = domain.OrderStatus(s)
		if !status.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid status filter"))
			return
		}
	}
	cur, hasCur, err := httpx.DecodeCursor(r.URL.Query().Get("cursor"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var ct *time.Time
	if hasCur {
		ct = &cur.CreatedAt
	}
	rows, err := h.svc.ListOrders(r.Context(), clubID, status, ct, cur.ID, limit+1)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	items := make([]view.OrderDTO, 0, limit)
	var next *string
	for idx, row := range rows {
		if idx == limit {
			c := httpx.Cursor{CreatedAt: rows[idx-1].Order.CreatedAt, ID: rows[idx-1].Order.ID}.Encode()
			next = &c
			break
		}
		dto := view.NewOrderDTO(row.Order)
		dto.ClubName = row.ClubName
		items = append(items, dto)
	}
	httpx.JSON(w, r, http.StatusOK, view.Page[view.OrderDTO]{Items: items, NextCursor: next})
}

// PayOrder settles a club's own order through the portal's demo checkout.
func (h *Handler) PayOrder(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	order, err := h.svc.MarkPaid(r.Context(), p.ClubID, chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			httpx.WriteError(w, r, httpx.ErrConflict("only a pending order can be paid"))
			return
		}
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewOrderDTO(order))
}

// AdminPayOrder settles any club's order (used after an offline invoice).
func (h *Handler) AdminPayOrder(w http.ResponseWriter, r *http.Request) {
	order, err := h.svc.MarkPaid(r.Context(), "", chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			httpx.WriteError(w, r, httpx.ErrConflict("only a pending order can be paid"))
			return
		}
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewOrderDTO(order))
}

func (h *Handler) CancelOrderHandler(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	order, err := h.svc.CancelOrder(r.Context(), p.ClubID, chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			httpx.WriteError(w, r, httpx.ErrConflict("only a pending order can be cancelled"))
			return
		}
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewOrderDTO(order))
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		httpx.WriteError(w, r, httpx.ErrNotFound("not found"))
	case errors.Is(err, domain.ErrNoCredits):
		httpx.WriteError(w, r, httpx.ErrConflict("no activation codes left — order more to continue").
			WithDetails(map[string]any{"reason": "no_credits"}))
	case errors.Is(err, domain.ErrCodeNotUsable):
		httpx.WriteError(w, r, httpx.ErrConflict("this activation code is no longer usable"))
	case errors.Is(err, domain.ErrCodeUsed):
		httpx.WriteError(w, r, httpx.ErrConflict("this code is already bound to another device").
			WithDetails(map[string]any{"reason": "device_mismatch"}))
	default:
		httpx.WriteError(w, r, err)
	}
}
