package domain

import "errors"

// Sentinel errors returned by repositories and translated to HTTP status at the
// handler boundary.
var (
	ErrNotFound      = errors.New("not found")
	ErrEmailTaken    = errors.New("email already registered")
	ErrConflict      = errors.New("conflict")
	ErrNoCredits     = errors.New("no activation codes left")
	ErrCodeUsed      = errors.New("activation code already bound to another device")
	ErrCodeNotUsable = errors.New("activation code is not usable")
)

// NewUser carries the insertable fields for creating a portal account.
type NewUser struct {
	ClubID       *string
	Email        string
	PasswordHash string
	Name         string
	Role         Role
	Status       Status
}

// NewClub carries the insertable fields for registering a club.
type NewClub struct {
	Name           string
	City           *string
	Plan           BillingPlan
	PrimaryColor   string
	SecondaryColor string
	Status         Status
}
