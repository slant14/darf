// Package codes owns activation codes (the QR codes handed to students), the
// credit ledger that limits how many a club may issue, and the orders a club
// places when it needs more than its plan includes.
package codes

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/darf/portal/internal/billing"
	"github.com/darf/portal/internal/domain"
)

// Service owns every write that touches the credit ledger, so the invariant
// "a club never issues more codes than it has paid for" lives in one place.
type Service struct {
	pool           *pgxpool.Pool
	activationBase string
}

func NewService(pool *pgxpool.Pool, activationBase string) *Service {
	return &Service{pool: pool, activationBase: strings.TrimRight(activationBase, "?&")}
}

// Payload is what the QR encodes: a deep link the mobile app opens on scan.
func (s *Service) Payload(code string) string {
	sep := "?"
	if strings.Contains(s.activationBase, "?") {
		sep = "&"
	}
	return s.activationBase + sep + "code=" + url.QueryEscape(code)
}

const codeCols = `id, club_id, student_id, code, status, reason, device_id,
	issued_at, activated_at, revoked_at, replaces_id`

// The same columns qualified for the listing join.
const codeColsAliased = `a.id, a.club_id, a.student_id, a.code, a.status, a.reason, a.device_id,
	a.issued_at, a.activated_at, a.revoked_at, a.replaces_id`

type scanner interface {
	Scan(dest ...any) error
}

func scanCode(row scanner) (*domain.ActivationCode, error) {
	var c domain.ActivationCode
	var status, reason string
	err := row.Scan(&c.ID, &c.ClubID, &c.StudentID, &c.Code, &status, &reason,
		&c.DeviceID, &c.IssuedAt, &c.ActivatedAt, &c.RevokedAt, &c.ReplacesID)
	if err != nil {
		return nil, err
	}
	c.Status = domain.CodeStatus(status)
	c.Reason = domain.CodeReason(reason)
	return &c, nil
}

// ---- code generation --------------------------------------------------------

// codeAlphabet omits characters that are easy to confuse when a code is read
// off a printed card: 0/O, 1/I/L, U/V and 8/B.
const codeAlphabet = "ACDEFGHJKMNPQRSTWXYZ2345679"

// newCode returns a grouped 12-character token, e.g. "K7X2-9QW4-M8T3":
// ~57 bits of entropy, which is far beyond guessable for a code that also has
// to match a club's student.
func newCode() (string, error) {
	const groups, groupLen = 3, 4
	buf := make([]byte, groups*groupLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	var b strings.Builder
	for i, v := range buf {
		if i > 0 && i%groupLen == 0 {
			b.WriteByte('-')
		}
		b.WriteByte(codeAlphabet[int(v)%len(codeAlphabet)])
	}
	return b.String(), nil
}

// ---- credits ----------------------------------------------------------------

// Credits is a club's activation-code balance, broken down by where it came
// from so the portal can explain the number rather than just show it.
type Credits struct {
	Plan           domain.BillingPlan
	PeriodQuota    int
	PeriodKey      string
	GrantedTotal   int
	PurchasedTotal int
	IssuedTotal    int
	Balance        int
	UnitPriceCents int
}

// ensureGrant tops the club up for its current billing period. The unique index
// on (club_id, period) makes a repeated call a no-op, so this is safe to run on
// every read of the balance — no scheduler required.
func (s *Service) ensureGrant(ctx context.Context, tx pgx.Tx, club *domain.Club) (string, error) {
	period := billing.PeriodKey(club.Plan, club.PlanStartedAt, time.Now())
	_, err := tx.Exec(ctx, `
		INSERT INTO qr_credits (club_id, delta, reason, period, note)
		VALUES ($1, $2, 'plan_grant', $3, $4)
		ON CONFLICT (club_id, period) WHERE reason = 'plan_grant' DO NOTHING`,
		club.ID, billing.PeriodQuota(club.Plan), period,
		fmt.Sprintf("%s plan quota", club.Plan))
	return period, err
}

// Balance returns the club's credit position, granting the current period's
// quota first if it has not been granted yet.
func (s *Service) Balance(ctx context.Context, club *domain.Club) (Credits, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Credits{}, err
	}
	defer tx.Rollback(ctx)

	period, err := s.ensureGrant(ctx, tx, club)
	if err != nil {
		return Credits{}, err
	}
	c, err := readCredits(ctx, tx, club, period)
	if err != nil {
		return Credits{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Credits{}, err
	}
	return c, nil
}

type queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func readCredits(ctx context.Context, q queryer, club *domain.Club, period string) (Credits, error) {
	c := Credits{
		Plan:           club.Plan,
		PeriodQuota:    billing.PeriodQuota(club.Plan),
		PeriodKey:      period,
		UnitPriceCents: billing.UnitPriceCents(club.Plan),
	}
	err := q.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(delta) FILTER (WHERE reason = 'plan_grant'), 0),
			COALESCE(SUM(delta) FILTER (WHERE reason IN ('purchase', 'refund', 'adjustment')), 0),
			COALESCE(-SUM(delta) FILTER (WHERE reason = 'issue'), 0),
			COALESCE(SUM(delta), 0)
		FROM qr_credits WHERE club_id = $1`, club.ID).
		Scan(&c.GrantedTotal, &c.PurchasedTotal, &c.IssuedTotal, &c.Balance)
	return c, err
}

// ---- issuing ----------------------------------------------------------------

// Issue hands a student a fresh activation code, spending one credit. Any live
// code the student already holds is retired first, which is exactly what a
// phone or SIM change needs: the old QR stops working the moment the new one
// exists.
func (s *Service) Issue(ctx context.Context, club *domain.Club, studentID string, reason domain.CodeReason) (*domain.ActivationCode, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Serialise concurrent issues for this club so two requests cannot spend
	// the same last credit.
	if _, err := tx.Exec(ctx, `SELECT id FROM clubs WHERE id = $1 FOR UPDATE`, club.ID); err != nil {
		return nil, err
	}
	period, err := s.ensureGrant(ctx, tx, club)
	if err != nil {
		return nil, err
	}
	credits, err := readCredits(ctx, tx, club, period)
	if err != nil {
		return nil, err
	}
	if credits.Balance <= 0 {
		return nil, domain.ErrNoCredits
	}

	var studentClub string
	if err := tx.QueryRow(ctx, `SELECT club_id FROM students WHERE id = $1`, studentID).Scan(&studentClub); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	if studentClub != club.ID {
		return nil, domain.ErrNotFound
	}

	// Retire the previous code, if any. 'replaced' rather than 'revoked' keeps
	// the history readable: the student was re-issued, not cut off.
	if _, err := tx.Exec(ctx, `
		UPDATE activation_codes
		SET status = 'replaced', revoked_at = now()
		WHERE student_id = $1 AND status IN ('issued', 'active')`, studentID); err != nil {
		return nil, err
	}

	code, err := newCode()
	if err != nil {
		return nil, err
	}
	row, err := scanCode(tx.QueryRow(ctx, `
		INSERT INTO activation_codes (club_id, student_id, code, reason)
		VALUES ($1,$2,$3,$4) RETURNING `+codeCols,
		club.ID, studentID, code, string(reason)))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			// Astronomically unlikely token collision; the caller can retry.
			return nil, domain.ErrConflict
		}
		return nil, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO qr_credits (club_id, delta, reason, code_id, note)
		VALUES ($1, -1, 'issue', $2, $3)`,
		club.ID, row.ID, "code "+string(reason)); err != nil {
		return nil, err
	}
	// A student who is handed a new code is back to "invited" until they scan it.
	if _, err := tx.Exec(ctx, `
		UPDATE students SET status = 'invited'
		WHERE id = $1 AND status <> 'active'`, studentID); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return row, nil
}

// Revoke cancels a code without issuing a replacement (a student who left, or a
// card that went missing). The credit is not returned.
func (s *Service) Revoke(ctx context.Context, clubID, codeID string) (*domain.ActivationCode, error) {
	row, err := scanCode(s.pool.QueryRow(ctx, `
		UPDATE activation_codes
		SET status = 'revoked', revoked_at = now()
		WHERE id = $1 AND club_id = $2 AND status IN ('issued', 'active')
		RETURNING `+codeCols, codeID, clubID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrCodeNotUsable
	}
	return row, err
}

func (s *Service) GetCode(ctx context.Context, id string) (*domain.ActivationCode, error) {
	row, err := scanCode(s.pool.QueryRow(ctx, `SELECT `+codeCols+` FROM activation_codes WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return row, err
}

// LiveCodeFor returns the student's current code, or ErrNotFound if they have
// none (revoked, or never issued).
func (s *Service) LiveCodeFor(ctx context.Context, studentID string) (*domain.ActivationCode, error) {
	row, err := scanCode(s.pool.QueryRow(ctx, `
		SELECT `+codeCols+` FROM activation_codes
		WHERE student_id = $1 AND status IN ('issued', 'active')`, studentID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return row, err
}

// LiveCodesFor batches the roster's codes so a student list is one extra query.
func (s *Service) LiveCodesFor(ctx context.Context, studentIDs []string) (map[string]*domain.ActivationCode, error) {
	out := map[string]*domain.ActivationCode{}
	if len(studentIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+codeCols+` FROM activation_codes
		WHERE student_id = ANY($1) AND status IN ('issued', 'active')`, studentIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		c, err := scanCode(rows)
		if err != nil {
			return nil, err
		}
		out[c.StudentID] = c
	}
	return out, rows.Err()
}

// CodeRow is a listing row: the code plus the student it belongs to.
type CodeRow struct {
	Code        *domain.ActivationCode
	StudentName string
}

// CodeFilter narrows the club's code listing.
type CodeFilter struct {
	ClubID    string
	Status    domain.CodeStatus
	StudentID string
	Search    string
}

// ListCodes returns codes newest-first, keyset-paginated on issued_at.
func (s *Service) ListCodes(ctx context.Context, f CodeFilter, cursorTime *time.Time, cursorID string, limit int) ([]CodeRow, error) {
	where, args, i := []string{"a.club_id = $1"}, []any{f.ClubID}, 2
	add := func(clause string, val any) {
		where = append(where, fmt.Sprintf(clause, i))
		args = append(args, val)
		i++
	}
	if f.Status != "" {
		add("a.status = $%d", string(f.Status))
	}
	if f.StudentID != "" {
		add("a.student_id = $%d", f.StudentID)
	}
	if term := strings.TrimSpace(f.Search); term != "" {
		// One argument, referenced by both sides of the OR.
		where = append(where, fmt.Sprintf("(st.name ILIKE $%d OR a.code ILIKE $%d)", i, i))
		args = append(args, "%"+term+"%")
		i++
	}
	if cursorTime != nil {
		where = append(where, fmt.Sprintf("(a.issued_at, a.id) < ($%d, $%d)", i, i+1))
		args = append(args, *cursorTime, cursorID)
		i += 2
	}
	q := `SELECT ` + codeColsAliased + `, st.name
		FROM activation_codes a JOIN students st ON st.id = a.student_id
		WHERE ` + strings.Join(where, " AND ") +
		fmt.Sprintf(" ORDER BY a.issued_at DESC, a.id DESC LIMIT $%d", i)
	args = append(args, limit)

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CodeRow{}
	for rows.Next() {
		var c domain.ActivationCode
		var status, reason, studentName string
		if err := rows.Scan(&c.ID, &c.ClubID, &c.StudentID, &c.Code, &status, &reason,
			&c.DeviceID, &c.IssuedAt, &c.ActivatedAt, &c.RevokedAt, &c.ReplacesID, &studentName); err != nil {
			return nil, err
		}
		c.Status = domain.CodeStatus(status)
		c.Reason = domain.CodeReason(reason)
		out = append(out, CodeRow{Code: &c, StudentName: studentName})
	}
	return out, rows.Err()
}

// ---- activation (mobile) ----------------------------------------------------

// Activation is what the app receives after a successful scan.
type Activation struct {
	Student   *domain.Student
	Club      *domain.Club
	AppUserID string
}

// Activate binds a code to the device that scanned it. A second device scanning
// the same code is refused: the club has to issue a replacement, which is the
// whole point of one code per student per device.
func (s *Service) Activate(ctx context.Context, code, deviceID string) (*Activation, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	deviceID = strings.TrimSpace(deviceID)
	if code == "" || deviceID == "" {
		return nil, domain.ErrCodeNotUsable
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	row, err := scanCode(tx.QueryRow(ctx,
		`SELECT `+codeCols+` FROM activation_codes WHERE code = $1 FOR UPDATE`, code))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !row.Status.Live() {
		return nil, domain.ErrCodeNotUsable
	}
	if row.DeviceID != nil && *row.DeviceID != deviceID {
		return nil, domain.ErrCodeUsed
	}

	if _, err := tx.Exec(ctx, `
		UPDATE activation_codes
		SET status = 'active', device_id = $2, activated_at = COALESCE(activated_at, now())
		WHERE id = $1`, row.ID, deviceID); err != nil {
		return nil, err
	}
	// The student's app identity is their own id: stable, already opaque, and it
	// keeps the analytics join trivial.
	if _, err := tx.Exec(ctx, `
		UPDATE students
		SET status = 'active', app_user_id = COALESCE(app_user_id, id::text),
		    activated_at = COALESCE(activated_at, now())
		WHERE id = $1`, row.StudentID); err != nil {
		return nil, err
	}

	var st domain.Student
	var status string
	if err := tx.QueryRow(ctx, `
		SELECT id, club_id, name, squad, status, app_user_id, activated_at, created_at, updated_at
		FROM students WHERE id = $1`, row.StudentID).
		Scan(&st.ID, &st.ClubID, &st.Name, &st.Squad, &status, &st.AppUserID,
			&st.ActivatedAt, &st.CreatedAt, &st.UpdatedAt); err != nil {
		return nil, err
	}
	st.Status = domain.StudentStatus(status)

	var club domain.Club
	var plan, clubStatus string
	if err := tx.QueryRow(ctx, `
		SELECT id, name, city, plan, plan_started_at, primary_color, secondary_color,
		       logo_url, status, created_at, updated_at
		FROM clubs WHERE id = $1`, row.ClubID).
		Scan(&club.ID, &club.Name, &club.City, &plan, &club.PlanStartedAt, &club.PrimaryColor,
			&club.SecondaryColor, &club.LogoURL, &clubStatus, &club.CreatedAt, &club.UpdatedAt); err != nil {
		return nil, err
	}
	club.Plan = domain.BillingPlan(plan)
	club.Status = domain.Status(clubStatus)
	if club.Status != domain.StatusActive {
		return nil, domain.ErrCodeNotUsable
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	appUserID := st.ID
	if st.AppUserID != nil {
		appUserID = *st.AppUserID
	}
	return &Activation{Student: &st, Club: &club, AppUserID: appUserID}, nil
}
