// Package students owns the club roster. A student record holds a name and
// nothing else: the platform deliberately collects no personal data about
// minors training at a club — the QR code is the identity.
package students

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/darf/portal/internal/domain"
)

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

const studentCols = `id, club_id, name, squad, status, app_user_id, activated_at, created_at, updated_at`

type scanner interface {
	Scan(dest ...any) error
}

func scanStudent(row scanner) (*domain.Student, error) {
	var s domain.Student
	var status string
	err := row.Scan(&s.ID, &s.ClubID, &s.Name, &s.Squad, &status, &s.AppUserID,
		&s.ActivatedAt, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	s.Status = domain.StudentStatus(status)
	return &s, nil
}

func (r *Repo) Create(ctx context.Context, clubID, name string, squad *string) (*domain.Student, error) {
	return scanStudent(r.pool.QueryRow(ctx, `
		INSERT INTO students (club_id, name, squad)
		VALUES ($1,$2,$3) RETURNING `+studentCols,
		clubID, strings.TrimSpace(name), squad))
}

func (r *Repo) GetByID(ctx context.Context, id string) (*domain.Student, error) {
	s, err := scanStudent(r.pool.QueryRow(ctx, `SELECT `+studentCols+` FROM students WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return s, err
}

// GetByAppUser resolves the mobile app's user id to a student, which is how
// events get attributed to a club.
func (r *Repo) GetByAppUser(ctx context.Context, appUserID string) (*domain.Student, error) {
	s, err := scanStudent(r.pool.QueryRow(ctx,
		`SELECT `+studentCols+` FROM students WHERE app_user_id = $1`, appUserID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return s, err
}

// ListFilter narrows the roster.
type ListFilter struct {
	ClubID string
	Status domain.StudentStatus
	Squad  string
	Search string
}

// List returns roster rows ordered by (created_at DESC, id DESC), keyset-paginated.
func (r *Repo) List(ctx context.Context, f ListFilter, cursorTime *time.Time, cursorID string, limit int) ([]*domain.Student, error) {
	where, args, i := []string{}, []any{}, 1
	add := func(clause string, val any) {
		where = append(where, fmt.Sprintf(clause, i))
		args = append(args, val)
		i++
	}
	if f.ClubID != "" {
		add("club_id = $%d", f.ClubID)
	}
	if f.Status != "" {
		add("status = $%d", string(f.Status))
	}
	if f.Squad != "" {
		add("squad = $%d", f.Squad)
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		add("name ILIKE $%d", "%"+s+"%")
	}
	if cursorTime != nil {
		where = append(where, fmt.Sprintf("(created_at, id) < ($%d, $%d)", i, i+1))
		args = append(args, *cursorTime, cursorID)
		i += 2
	}
	q := `SELECT ` + studentCols + ` FROM students`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d", i)
	args = append(args, limit)

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*domain.Student{}
	for rows.Next() {
		s, err := scanStudent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Update is a partial roster patch (nil = unchanged).
type Update struct {
	Name   *string
	Squad  *string
	Status *domain.StudentStatus
}

func (r *Repo) Update(ctx context.Context, id string, up Update) (*domain.Student, error) {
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
	if up.Squad != nil {
		s := strings.TrimSpace(*up.Squad)
		if s == "" {
			add("squad", nil)
		} else {
			add("squad", s)
		}
	}
	if up.Status != nil {
		add("status", string(*up.Status))
	}
	if len(set) == 0 {
		return r.GetByID(ctx, id)
	}
	args = append(args, id)
	q := fmt.Sprintf(`UPDATE students SET %s WHERE id = $%d RETURNING %s`,
		strings.Join(set, ", "), i, studentCols)
	s, err := scanStudent(r.pool.QueryRow(ctx, q, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return s, err
}

// Delete removes a student along with their codes and history (cascade).
func (r *Repo) Delete(ctx context.Context, id string) error {
	ct, err := r.pool.Exec(ctx, `DELETE FROM students WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Squads lists the distinct group labels a club uses, for the roster filter.
func (r *Repo) Squads(ctx context.Context, clubID string) ([]string, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT DISTINCT squad FROM students WHERE club_id = $1 AND squad IS NOT NULL ORDER BY squad`, clubID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Counts is the roster headline: how many students exist and how many have
// actually started training in the app.
type Counts struct {
	Total    int `json:"total"`
	Active   int `json:"active"`
	Invited  int `json:"invited"`
	Inactive int `json:"inactive"`
}

func (r *Repo) Counts(ctx context.Context, clubID string) (Counts, error) {
	var c Counts
	err := r.pool.QueryRow(ctx, `
		SELECT count(*),
			count(*) FILTER (WHERE status = 'active'),
			count(*) FILTER (WHERE status = 'invited'),
			count(*) FILTER (WHERE status = 'inactive')
		FROM students WHERE club_id = $1`, clubID).
		Scan(&c.Total, &c.Active, &c.Invited, &c.Inactive)
	return c, err
}
