// Package instructors owns instructor persistence, self-service profile
// management, and admin management (approve/suspend/verify/role).
package instructors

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

// Repo provides hand-written, parameterised queries over the instructors table.
type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

const instructorCols = `id, email, password_hash, name_ru, name_en, sport, bio_ru, bio_en,
	avatar_url, accent_color, verified, role, status, created_at, updated_at`

type scanner interface {
	Scan(dest ...any) error
}

func scanInstructor(row scanner) (*domain.Instructor, error) {
	var in domain.Instructor
	var sport, role, status string
	err := row.Scan(
		&in.ID, &in.Email, &in.PasswordHash, &in.NameRU, &in.NameEN, &sport,
		&in.BioRU, &in.BioEN, &in.AvatarURL, &in.AccentColor, &in.Verified,
		&role, &status, &in.CreatedAt, &in.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	in.Sport = domain.Sport(sport)
	in.Role = domain.Role(role)
	in.Status = domain.Status(status)
	return &in, nil
}

func (r *Repo) GetByID(ctx context.Context, id string) (*domain.Instructor, error) {
	row := r.pool.QueryRow(ctx, `SELECT `+instructorCols+` FROM instructors WHERE id = $1`, id)
	in, err := scanInstructor(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return in, err
}

func (r *Repo) GetByEmail(ctx context.Context, email string) (*domain.Instructor, error) {
	row := r.pool.QueryRow(ctx, `SELECT `+instructorCols+` FROM instructors WHERE email = $1`, email)
	in, err := scanInstructor(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return in, err
}

func (r *Repo) CreateInstructor(ctx context.Context, n domain.NewInstructor) (*domain.Instructor, error) {
	row := r.pool.QueryRow(ctx, `
		INSERT INTO instructors
			(email, password_hash, name_ru, name_en, sport, bio_ru, bio_en,
			 avatar_url, accent_color, verified, role, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		RETURNING `+instructorCols,
		n.Email, n.PasswordHash, n.NameRU, n.NameEN, string(n.Sport), n.BioRU, n.BioEN,
		n.AvatarURL, n.AccentColor, n.Verified, string(n.Role), string(n.Status),
	)
	in, err := scanInstructor(row)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, domain.ErrEmailTaken
		}
		return nil, err
	}
	return in, nil
}

// ListByIDs returns instructors for the given ids, keyed by id (for batch
// hydration of video cards without N+1 queries).
func (r *Repo) ListByIDs(ctx context.Context, ids []string) (map[string]*domain.Instructor, error) {
	out := make(map[string]*domain.Instructor, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT `+instructorCols+` FROM instructors WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		in, err := scanInstructor(rows)
		if err != nil {
			return nil, err
		}
		out[in.ID] = in
	}
	return out, rows.Err()
}

// ProfileUpdate is the set of self-editable profile fields. Nil pointers mean
// "leave unchanged".
type ProfileUpdate struct {
	NameRU      *string
	NameEN      *string
	BioRU       *string
	BioEN       *string
	AvatarURL   *string
	AccentColor *string
	Sport       *domain.Sport
}

func (r *Repo) UpdateProfile(ctx context.Context, id string, up ProfileUpdate) (*domain.Instructor, error) {
	set := []string{}
	args := []any{}
	i := 1
	add := func(col string, val any) {
		set = append(set, fmt.Sprintf("%s = $%d", col, i))
		args = append(args, val)
		i++
	}
	if up.NameRU != nil {
		if strings.TrimSpace(*up.NameRU) == "" {
			return nil, domain.ErrConflict
		}
		add("name_ru", *up.NameRU)
	}
	if up.NameEN != nil {
		add("name_en", nilIfEmpty(up.NameEN))
	}
	if up.BioRU != nil {
		add("bio_ru", nilIfEmpty(up.BioRU))
	}
	if up.BioEN != nil {
		add("bio_en", nilIfEmpty(up.BioEN))
	}
	if up.AvatarURL != nil {
		add("avatar_url", nilIfEmpty(up.AvatarURL))
	}
	if up.AccentColor != nil {
		add("accent_color", *up.AccentColor)
	}
	if up.Sport != nil {
		add("sport", string(*up.Sport))
	}
	if len(set) == 0 {
		return r.GetByID(ctx, id)
	}
	args = append(args, id)
	q := fmt.Sprintf(`UPDATE instructors SET %s WHERE id = $%d RETURNING %s`,
		strings.Join(set, ", "), i, instructorCols)
	row := r.pool.QueryRow(ctx, q, args...)
	in, err := scanInstructor(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return in, err
}

func (r *Repo) UpdatePassword(ctx context.Context, id, hash string) error {
	ct, err := r.pool.Exec(ctx, `UPDATE instructors SET password_hash = $1 WHERE id = $2`, hash, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// SetStatus transitions an account (admin approve/suspend/reactivate).
func (r *Repo) SetStatus(ctx context.Context, id string, status domain.Status) (*domain.Instructor, error) {
	row := r.pool.QueryRow(ctx,
		`UPDATE instructors SET status = $1 WHERE id = $2 RETURNING `+instructorCols,
		string(status), id)
	in, err := scanInstructor(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return in, err
}

// AdminUpdate lets an admin change verified/role/name fields.
type AdminUpdate struct {
	Verified *bool
	Role     *domain.Role
	NameRU   *string
	NameEN   *string
}

func (r *Repo) AdminUpdate(ctx context.Context, id string, up AdminUpdate) (*domain.Instructor, error) {
	set := []string{}
	args := []any{}
	i := 1
	add := func(col string, val any) {
		set = append(set, fmt.Sprintf("%s = $%d", col, i))
		args = append(args, val)
		i++
	}
	if up.Verified != nil {
		add("verified", *up.Verified)
	}
	if up.Role != nil {
		add("role", string(*up.Role))
	}
	if up.NameRU != nil {
		add("name_ru", *up.NameRU)
	}
	if up.NameEN != nil {
		add("name_en", nilIfEmpty(up.NameEN))
	}
	if len(set) == 0 {
		return r.GetByID(ctx, id)
	}
	args = append(args, id)
	q := fmt.Sprintf(`UPDATE instructors SET %s WHERE id = $%d RETURNING %s`,
		strings.Join(set, ", "), i, instructorCols)
	row := r.pool.QueryRow(ctx, q, args...)
	in, err := scanInstructor(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return in, err
}

// ListFilter narrows the admin instructor listing.
type ListFilter struct {
	Status domain.Status // empty = any
	Role   domain.Role   // empty = any
}

// List returns instructors ordered by (created_at DESC, id DESC), keyset-paginated.
func (r *Repo) List(ctx context.Context, f ListFilter, cursorTime *time.Time, cursorID string, limit int) ([]*domain.Instructor, error) {
	args := []any{}
	where := []string{}
	i := 1
	if f.Status != "" {
		where = append(where, fmt.Sprintf("status = $%d", i))
		args = append(args, string(f.Status))
		i++
	}
	if f.Role != "" {
		where = append(where, fmt.Sprintf("role = $%d", i))
		args = append(args, string(f.Role))
		i++
	}
	if cursorTime != nil {
		where = append(where, fmt.Sprintf("(created_at, id) < ($%d, $%d)", i, i+1))
		args = append(args, *cursorTime, cursorID)
		i += 2
	}
	q := `SELECT ` + instructorCols + ` FROM instructors`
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
	out := []*domain.Instructor{}
	for rows.Next() {
		in, err := scanInstructor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, in)
	}
	return out, rows.Err()
}

func nilIfEmpty(s *string) *string {
	if s == nil {
		return nil
	}
	if strings.TrimSpace(*s) == "" {
		return nil
	}
	return s
}
