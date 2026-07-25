package domain

import "errors"

// Sentinel errors returned by repositories and translated to HTTP status at the
// handler boundary.
var (
	ErrNotFound   = errors.New("not found")
	ErrEmailTaken = errors.New("email already registered")
	ErrConflict   = errors.New("conflict")
)

// NewInstructor carries the insertable fields for creating an instructor.
type NewInstructor struct {
	Email        string
	PasswordHash string
	NameRU       string
	NameEN       *string
	Sport        Sport
	AccentColor  string
	Role         Role
	Status       Status
	Verified     bool
	BioRU        *string
	BioEN        *string
	AvatarURL    *string
}
