// Package clubs owns the customer account: the club itself, the portal accounts
// attached to it, and the trainers a club credits its videos to. It implements
// auth.IdentityStore.
package clubs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/darf/portal/internal/domain"
)

// Repo provides hand-written, parameterised queries over clubs, users and
// trainers.
type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

const clubCols = `id, name, city, plan, plan_started_at, primary_color, secondary_color,
	logo_url, status, created_at, updated_at`

const userCols = `id, club_id, email, password_hash, name, role, status, created_at, updated_at`

const trainerCols = `id, club_id, name, title, avatar_url, created_at, updated_at`

type scanner interface {
	Scan(dest ...any) error
}

func scanClub(row scanner) (*domain.Club, error) {
	var c domain.Club
	var plan, status string
	err := row.Scan(&c.ID, &c.Name, &c.City, &plan, &c.PlanStartedAt, &c.PrimaryColor,
		&c.SecondaryColor, &c.LogoURL, &status, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	c.Plan = domain.BillingPlan(plan)
	c.Status = domain.Status(status)
	return &c, nil
}

func scanUser(row scanner) (*domain.User, error) {
	var u domain.User
	var role, status string
	err := row.Scan(&u.ID, &u.ClubID, &u.Email, &u.PasswordHash, &u.Name, &role, &status,
		&u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, err
	}
	u.Role = domain.Role(role)
	u.Status = domain.Status(status)
	return &u, nil
}

func scanTrainer(row scanner) (*domain.Trainer, error) {
	var t domain.Trainer
	err := row.Scan(&t.ID, &t.ClubID, &t.Name, &t.Title, &t.AvatarURL, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// ---- clubs ------------------------------------------------------------------

func (r *Repo) GetClub(ctx context.Context, id string) (*domain.Club, error) {
	row := r.pool.QueryRow(ctx, `SELECT `+clubCols+` FROM clubs WHERE id = $1`, id)
	c, err := scanClub(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return c, err
}

// RegisterClub creates a club and its owner account atomically: a club without
// an owner is unreachable, and an owner without a club violates the schema.
func (r *Repo) RegisterClub(ctx context.Context, nc domain.NewClub, nu domain.NewUser) (*domain.User, *domain.Club, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback(ctx)

	club, err := scanClub(tx.QueryRow(ctx, `
		INSERT INTO clubs (name, city, plan, primary_color, secondary_color, status)
		VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING `+clubCols,
		nc.Name, nc.City, string(nc.Plan), nc.PrimaryColor, nc.SecondaryColor, string(nc.Status)))
	if err != nil {
		return nil, nil, err
	}

	user, err := scanUser(tx.QueryRow(ctx, `
		INSERT INTO users (club_id, email, password_hash, name, role, status)
		VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING `+userCols,
		club.ID, nu.Email, nu.PasswordHash, nu.Name, string(nu.Role), string(nu.Status)))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, nil, domain.ErrEmailTaken
		}
		return nil, nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, nil, err
	}
	return user, club, nil
}

// ClubUpdate is a partial club patch (nil = unchanged).
type ClubUpdate struct {
	Name           *string
	City           *string
	PrimaryColor   *string
	SecondaryColor *string
	LogoURL        *string
	Plan           *domain.BillingPlan
}

func (r *Repo) UpdateClub(ctx context.Context, id string, up ClubUpdate) (*domain.Club, error) {
	set, args, i := []string{}, []any{}, 1
	add := func(col string, val any) {
		set = append(set, fmt.Sprintf("%s = $%d", col, i))
		args = append(args, val)
		i++
	}
	if up.Name != nil {
		if strings.TrimSpace(*up.Name) == "" {
			return nil, domain.ErrConflict
		}
		add("name", strings.TrimSpace(*up.Name))
	}
	if up.City != nil {
		add("city", nilIfEmpty(up.City))
	}
	if up.PrimaryColor != nil {
		add("primary_color", strings.ToUpper(*up.PrimaryColor))
	}
	if up.SecondaryColor != nil {
		add("secondary_color", strings.ToUpper(*up.SecondaryColor))
	}
	if up.LogoURL != nil {
		add("logo_url", nilIfEmpty(up.LogoURL))
	}
	if up.Plan != nil {
		// Switching plan restarts the billing period, so the new quota is granted
		// from the switch date rather than the original sign-up anniversary.
		add("plan", string(*up.Plan))
		add("plan_started_at", time.Now().UTC())
	}
	if len(set) == 0 {
		return r.GetClub(ctx, id)
	}
	args = append(args, id)
	q := fmt.Sprintf(`UPDATE clubs SET %s WHERE id = $%d RETURNING %s`,
		strings.Join(set, ", "), i, clubCols)
	c, err := scanClub(r.pool.QueryRow(ctx, q, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return c, err
}

// SetClubStatus approves or suspends a club. Suspending it locks out every
// account inside it (see auth.EffectiveStatus) without touching those accounts.
func (r *Repo) SetClubStatus(ctx context.Context, id string, status domain.Status) (*domain.Club, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	c, err := scanClub(tx.QueryRow(ctx,
		`UPDATE clubs SET status = $1 WHERE id = $2 RETURNING `+clubCols, string(status), id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	// Approving a club activates the accounts that were waiting with it.
	if status == domain.StatusActive {
		if _, err := tx.Exec(ctx,
			`UPDATE users SET status = 'active' WHERE club_id = $1 AND status = 'pending'`, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// ClubSummary is an admin listing row: the club plus the numbers that say
// whether it is actually using the product.
type ClubSummary struct {
	Club           *domain.Club
	OwnerName      string
	OwnerEmail     string
	StudentCount   int
	ActiveStudents int
	CodesIssued    int
	CreditBalance  int
	VideoCount     int
}

// ListClubs returns clubs newest-first, keyset-paginated, with usage counts.
func (r *Repo) ListClubs(ctx context.Context, status domain.Status, cursorTime *time.Time, cursorID string, limit int) ([]ClubSummary, error) {
	where, args, i := []string{}, []any{}, 1
	if status != "" {
		where = append(where, fmt.Sprintf("c.status = $%d", i))
		args = append(args, string(status))
		i++
	}
	if cursorTime != nil {
		where = append(where, fmt.Sprintf("(c.created_at, c.id) < ($%d, $%d)", i, i+1))
		args = append(args, *cursorTime, cursorID)
		i += 2
	}
	q := `
		SELECT ` + clubColsPrefixed + `,
			COALESCE(o.name, ''), COALESCE(o.email::text, ''),
			(SELECT count(*) FROM students s WHERE s.club_id = c.id),
			(SELECT count(*) FROM students s WHERE s.club_id = c.id AND s.status = 'active'),
			(SELECT count(*) FROM activation_codes a WHERE a.club_id = c.id),
			(SELECT COALESCE(SUM(delta), 0) FROM qr_credits q WHERE q.club_id = c.id),
			(SELECT count(*) FROM videos v WHERE v.club_id = c.id)
		FROM clubs c
		LEFT JOIN LATERAL (
			SELECT name, email FROM users u
			WHERE u.club_id = c.id AND u.role = 'owner'
			ORDER BY u.created_at LIMIT 1
		) o ON true`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += fmt.Sprintf(" ORDER BY c.created_at DESC, c.id DESC LIMIT $%d", i)
	args = append(args, limit)

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ClubSummary{}
	for rows.Next() {
		var c domain.Club
		var plan, status string
		var s ClubSummary
		if err := rows.Scan(&c.ID, &c.Name, &c.City, &plan, &c.PlanStartedAt, &c.PrimaryColor,
			&c.SecondaryColor, &c.LogoURL, &status, &c.CreatedAt, &c.UpdatedAt,
			&s.OwnerName, &s.OwnerEmail, &s.StudentCount, &s.ActiveStudents,
			&s.CodesIssued, &s.CreditBalance, &s.VideoCount); err != nil {
			return nil, err
		}
		c.Plan = domain.BillingPlan(plan)
		c.Status = domain.Status(status)
		s.Club = &c
		out = append(out, s)
	}
	return out, rows.Err()
}

const clubColsPrefixed = `c.id, c.name, c.city, c.plan, c.plan_started_at, c.primary_color,
	c.secondary_color, c.logo_url, c.status, c.created_at, c.updated_at`

// ---- users ------------------------------------------------------------------

func (r *Repo) GetUserByID(ctx context.Context, id string) (*domain.User, error) {
	u, err := scanUser(r.pool.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return u, err
}

func (r *Repo) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	u, err := scanUser(r.pool.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE email = $1`, email))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return u, err
}

// CreateUser adds an account (a club's extra staff member, or the seeded admin).
func (r *Repo) CreateUser(ctx context.Context, n domain.NewUser) (*domain.User, error) {
	u, err := scanUser(r.pool.QueryRow(ctx, `
		INSERT INTO users (club_id, email, password_hash, name, role, status)
		VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING `+userCols,
		n.ClubID, n.Email, n.PasswordHash, n.Name, string(n.Role), string(n.Status)))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, domain.ErrEmailTaken
		}
		return nil, err
	}
	return u, nil
}

func (r *Repo) UpdateUserName(ctx context.Context, id, name string) (*domain.User, error) {
	if strings.TrimSpace(name) == "" {
		return nil, domain.ErrConflict
	}
	u, err := scanUser(r.pool.QueryRow(ctx,
		`UPDATE users SET name = $1 WHERE id = $2 RETURNING `+userCols, strings.TrimSpace(name), id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return u, err
}

func (r *Repo) UpdatePassword(ctx context.Context, id, hash string) error {
	ct, err := r.pool.Exec(ctx, `UPDATE users SET password_hash = $1 WHERE id = $2`, hash, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ListClubUsers returns every account attached to a club (owner first).
func (r *Repo) ListClubUsers(ctx context.Context, clubID string) ([]*domain.User, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+userCols+` FROM users WHERE club_id = $1
		ORDER BY (role = 'owner') DESC, created_at`, clubID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*domain.User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ---- trainers ---------------------------------------------------------------

func (r *Repo) CreateTrainer(ctx context.Context, clubID, name string, title, avatarURL *string) (*domain.Trainer, error) {
	return scanTrainer(r.pool.QueryRow(ctx, `
		INSERT INTO trainers (club_id, name, title, avatar_url)
		VALUES ($1,$2,$3,$4) RETURNING `+trainerCols,
		clubID, strings.TrimSpace(name), title, avatarURL))
}

func (r *Repo) GetTrainer(ctx context.Context, id string) (*domain.Trainer, error) {
	t, err := scanTrainer(r.pool.QueryRow(ctx, `SELECT `+trainerCols+` FROM trainers WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return t, err
}

func (r *Repo) ListTrainers(ctx context.Context, clubID string) ([]*domain.Trainer, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+trainerCols+` FROM trainers WHERE club_id = $1 ORDER BY name`, clubID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*domain.Trainer{}
	for rows.Next() {
		t, err := scanTrainer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TrainerNames maps trainer ids to display names, for hydrating video rows
// without an N+1 query.
func (r *Repo) TrainerNames(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id, name FROM trainers WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

type TrainerUpdate struct {
	Name      *string
	Title     *string
	AvatarURL *string
}

func (r *Repo) UpdateTrainer(ctx context.Context, id string, up TrainerUpdate) (*domain.Trainer, error) {
	set, args, i := []string{}, []any{}, 1
	add := func(col string, val any) {
		set = append(set, fmt.Sprintf("%s = $%d", col, i))
		args = append(args, val)
		i++
	}
	if up.Name != nil {
		if strings.TrimSpace(*up.Name) == "" {
			return nil, domain.ErrConflict
		}
		add("name", strings.TrimSpace(*up.Name))
	}
	if up.Title != nil {
		add("title", nilIfEmpty(up.Title))
	}
	if up.AvatarURL != nil {
		add("avatar_url", nilIfEmpty(up.AvatarURL))
	}
	if len(set) == 0 {
		return r.GetTrainer(ctx, id)
	}
	args = append(args, id)
	q := fmt.Sprintf(`UPDATE trainers SET %s WHERE id = $%d RETURNING %s`,
		strings.Join(set, ", "), i, trainerCols)
	t, err := scanTrainer(r.pool.QueryRow(ctx, q, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return t, err
}

// DeleteTrainer removes a trainer; their videos stay and lose the attribution
// (videos.trainer_id is ON DELETE SET NULL).
func (r *Repo) DeleteTrainer(ctx context.Context, id string) error {
	ct, err := r.pool.Exec(ctx, `DELETE FROM trainers WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func nilIfEmpty(s *string) *string {
	if s == nil {
		return nil
	}
	if strings.TrimSpace(*s) == "" {
		return nil
	}
	t := strings.TrimSpace(*s)
	return &t
}
