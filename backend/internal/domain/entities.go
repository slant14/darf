package domain

import "time"

// Instructor is a coach account (also the admin, via Role).
type Instructor struct {
	ID           string
	Email        string
	PasswordHash string // never serialized to clients
	NameRU       string
	NameEN       *string
	Sport        Sport
	BioRU        *string
	BioEN        *string
	AvatarURL    *string
	AccentColor  string
	Verified     bool
	Role         Role
	Status       Status
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Video is a standalone video lesson.
type Video struct {
	ID              string
	InstructorID    string
	TitleRU         string
	TitleEN         *string
	DescriptionRU   *string
	DescriptionEN   *string
	Sport           Sport
	SkillLevel      SkillLevel
	Tags            []string
	DurationSeconds int
	Points          int
	IsFree          bool
	StorageKey      *string
	PlaybackURL     *string
	HLSURL          *string
	ThumbnailURL    *string
	Status          VideoStatus
	RejectionReason *string
	PublishedAt     *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}
