// Package view holds the JSON response shapes (DTOs) and mappers from domain
// entities. Centralising them keeps the API contract consistent and avoids
// import cycles between handler packages (view imports only domain).
package view

import (
	"time"

	"github.com/darf/portal/internal/domain"
)

// Bilingual is a required-RU / optional-EN pair, e.g. a name or title.
type Bilingual struct {
	RU string  `json:"ru"`
	EN *string `json:"en"`
}

// BilingualNullable is an optional-RU / optional-EN pair, e.g. bio/description.
type BilingualNullable struct {
	RU *string `json:"ru"`
	EN *string `json:"en"`
}

// InstructorDTO is the portal/admin representation of an instructor.
type InstructorDTO struct {
	ID          string            `json:"id"`
	Email       string            `json:"email,omitempty"`
	Name        Bilingual         `json:"name"`
	Sport       domain.Sport      `json:"sport"`
	Bio         BilingualNullable `json:"bio"`
	AvatarURL   *string           `json:"avatar_url"`
	AccentColor string            `json:"accent_color"`
	Verified    bool              `json:"verified"`
	Role        domain.Role       `json:"role"`
	Status      domain.Status     `json:"status"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

// NewInstructorDTO maps a domain instructor. includeEmail is false for public
// (mobile) surfaces.
func NewInstructorDTO(in *domain.Instructor, includeEmail bool) InstructorDTO {
	dto := InstructorDTO{
		ID:          in.ID,
		Name:        Bilingual{RU: in.NameRU, EN: in.NameEN},
		Sport:       in.Sport,
		Bio:         BilingualNullable{RU: in.BioRU, EN: in.BioEN},
		AvatarURL:   in.AvatarURL,
		AccentColor: in.AccentColor,
		Verified:    in.Verified,
		Role:        in.Role,
		Status:      in.Status,
		CreatedAt:   in.CreatedAt,
		UpdatedAt:   in.UpdatedAt,
	}
	if includeEmail {
		dto.Email = in.Email
	}
	return dto
}

// InstructorRefDTO is a compact instructor reference embedded in video cards.
type InstructorRefDTO struct {
	ID          string       `json:"id"`
	Name        Bilingual    `json:"name"`
	Sport       domain.Sport `json:"sport"`
	AccentColor string       `json:"accent_color"`
	Verified    bool         `json:"verified"`
}

func NewInstructorRefDTO(in *domain.Instructor) InstructorRefDTO {
	return InstructorRefDTO{
		ID:          in.ID,
		Name:        Bilingual{RU: in.NameRU, EN: in.NameEN},
		Sport:       in.Sport,
		AccentColor: in.AccentColor,
		Verified:    in.Verified,
	}
}

// VideoDTO is the portal representation of a video (owner/admin view).
type VideoDTO struct {
	ID              string             `json:"id"`
	InstructorID    string             `json:"instructor_id"`
	Title           Bilingual          `json:"title"`
	Description     BilingualNullable  `json:"description"`
	Sport           domain.Sport       `json:"sport"`
	SkillLevel      domain.SkillLevel  `json:"skill_level"`
	Tags            []string           `json:"tags"`
	DurationSeconds int                `json:"duration_seconds"`
	Points          int                `json:"points"`
	IsFree          bool               `json:"is_free"`
	PlaybackURL     *string            `json:"playback_url"`
	HLSURL          *string            `json:"hls_url"`
	ThumbnailURL    *string            `json:"thumbnail_url"`
	Status          domain.VideoStatus `json:"status"`
	RejectionReason *string            `json:"rejection_reason"`
	PublishedAt     *time.Time         `json:"published_at"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
}

func NewVideoDTO(v *domain.Video) VideoDTO {
	tags := v.Tags
	if tags == nil {
		tags = []string{}
	}
	return VideoDTO{
		ID:              v.ID,
		InstructorID:    v.InstructorID,
		Title:           Bilingual{RU: v.TitleRU, EN: v.TitleEN},
		Description:     BilingualNullable{RU: v.DescriptionRU, EN: v.DescriptionEN},
		Sport:           v.Sport,
		SkillLevel:      v.SkillLevel,
		Tags:            tags,
		DurationSeconds: v.DurationSeconds,
		Points:          v.Points,
		IsFree:          v.IsFree,
		PlaybackURL:     v.PlaybackURL,
		HLSURL:          v.HLSURL,
		ThumbnailURL:    v.ThumbnailURL,
		Status:          v.Status,
		RejectionReason: v.RejectionReason,
		PublishedAt:     v.PublishedAt,
		CreatedAt:       v.CreatedAt,
		UpdatedAt:       v.UpdatedAt,
	}
}

// Page is the standard cursor-paginated envelope.
type Page[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}
