// Package view holds the JSON response shapes (DTOs) and mappers from domain
// entities. Centralising them keeps the API contract consistent and avoids
// import cycles between handler packages (view imports only domain).
package view

import (
	"time"

	"github.com/darf/portal/internal/domain"
)

// Bilingual is a required-RU / optional-EN pair, e.g. a video title.
type Bilingual struct {
	RU string  `json:"ru"`
	EN *string `json:"en"`
}

// BilingualNullable is an optional-RU / optional-EN pair, e.g. a description.
type BilingualNullable struct {
	RU *string `json:"ru"`
	EN *string `json:"en"`
}

// Page is the standard cursor-paginated envelope.
type Page[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

// ---- club & accounts --------------------------------------------------------

// ClubDTO is a club as the portal and admin see it.
type ClubDTO struct {
	ClubRefDTO
	City          *string            `json:"city"`
	Plan          domain.BillingPlan `json:"plan"`
	PlanStartedAt time.Time          `json:"plan_started_at"`
	Status        domain.Status      `json:"status"`
	CreatedAt     time.Time          `json:"created_at"`
	UpdatedAt     time.Time          `json:"updated_at"`
}

// ClubRefDTO is the compact club identity the app and nested payloads carry:
// enough to render the club's badge in its own colours.
type ClubRefDTO struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	PrimaryColor   string  `json:"primary_color"`
	SecondaryColor string  `json:"secondary_color"`
	LogoURL        *string `json:"logo_url"`
}

func NewClubRefDTO(c *domain.Club) ClubRefDTO {
	return ClubRefDTO{
		ID:             c.ID,
		Name:           c.Name,
		PrimaryColor:   c.PrimaryColor,
		SecondaryColor: c.SecondaryColor,
		LogoURL:        c.LogoURL,
	}
}

func NewClubDTO(c *domain.Club) ClubDTO {
	return ClubDTO{
		ClubRefDTO:    NewClubRefDTO(c),
		City:          c.City,
		Plan:          c.Plan,
		PlanStartedAt: c.PlanStartedAt,
		Status:        c.Status,
		CreatedAt:     c.CreatedAt,
		UpdatedAt:     c.UpdatedAt,
	}
}

// UserDTO is a portal account. The password hash never leaves the server.
type UserDTO struct {
	ID        string        `json:"id"`
	ClubID    *string       `json:"club_id"`
	Email     string        `json:"email,omitempty"`
	Name      string        `json:"name"`
	Role      domain.Role   `json:"role"`
	Status    domain.Status `json:"status"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
	// Club is embedded on /auth/me so the portal can theme itself immediately.
	Club *ClubDTO `json:"club,omitempty"`
}

func NewUserDTO(u *domain.User, includeEmail bool) UserDTO {
	dto := UserDTO{
		ID:        u.ID,
		ClubID:    u.ClubID,
		Name:      u.Name,
		Role:      u.Role,
		Status:    u.Status,
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	}
	if includeEmail {
		dto.Email = u.Email
	}
	return dto
}

// TrainerDTO is a coach a club attributes videos to.
type TrainerDTO struct {
	ID        string    `json:"id"`
	ClubID    string    `json:"club_id"`
	Name      string    `json:"name"`
	Title     *string   `json:"title"`
	AvatarURL *string   `json:"avatar_url"`
	CreatedAt time.Time `json:"created_at"`
}

func NewTrainerDTO(t *domain.Trainer) TrainerDTO {
	return TrainerDTO{
		ID:        t.ID,
		ClubID:    t.ClubID,
		Name:      t.Name,
		Title:     t.Title,
		AvatarURL: t.AvatarURL,
		CreatedAt: t.CreatedAt,
	}
}

// ---- students ---------------------------------------------------------------

// StudentDTO is a student roster row. Name is the only personal detail stored.
type StudentDTO struct {
	ID          string               `json:"id"`
	ClubID      string               `json:"club_id"`
	Name        string               `json:"name"`
	Squad       *string              `json:"squad"`
	Status      domain.StudentStatus `json:"status"`
	ActivatedAt *time.Time           `json:"activated_at"`
	CreatedAt   time.Time            `json:"created_at"`
	// Code is the student's live activation code, when one exists.
	Code *CodeDTO `json:"code,omitempty"`
}

func NewStudentDTO(s *domain.Student) StudentDTO {
	return StudentDTO{
		ID:          s.ID,
		ClubID:      s.ClubID,
		Name:        s.Name,
		Squad:       s.Squad,
		Status:      s.Status,
		ActivatedAt: s.ActivatedAt,
		CreatedAt:   s.CreatedAt,
	}
}

// CodeDTO is an activation code. `code` is the secret in the QR payload, so it
// is only ever returned to the owning club.
type CodeDTO struct {
	ID          string            `json:"id"`
	StudentID   string            `json:"student_id"`
	StudentName string            `json:"student_name,omitempty"`
	Code        string            `json:"code"`
	Payload     string            `json:"payload"`
	Status      domain.CodeStatus `json:"status"`
	Reason      domain.CodeReason `json:"reason"`
	// DeviceBound reports whether a phone has claimed this code; the device id
	// itself is never exposed to the portal.
	DeviceBound bool       `json:"device_bound"`
	IssuedAt    time.Time  `json:"issued_at"`
	ActivatedAt *time.Time `json:"activated_at"`
	RevokedAt   *time.Time `json:"revoked_at"`
}

func NewCodeDTO(c *domain.ActivationCode, payload string) CodeDTO {
	return CodeDTO{
		ID:          c.ID,
		StudentID:   c.StudentID,
		Code:        c.Code,
		Payload:     payload,
		Status:      c.Status,
		Reason:      c.Reason,
		DeviceBound: c.DeviceID != nil,
		IssuedAt:    c.IssuedAt,
		ActivatedAt: c.ActivatedAt,
		RevokedAt:   c.RevokedAt,
	}
}

// QRDTO carries a rendered QR symbol as one "0"/"1" string per row, which the
// portal draws as SVG. Sending the matrix rather than an image keeps the code
// crisp at any print size and needs no image endpoint.
type QRDTO struct {
	Payload string   `json:"payload"`
	Size    int      `json:"size"`
	Modules []string `json:"modules"`
}

// ---- billing ----------------------------------------------------------------

// CreditsDTO is a club's activation-code balance and where it came from.
type CreditsDTO struct {
	Plan           domain.BillingPlan `json:"plan"`
	PeriodQuota    int                `json:"period_quota"`
	PeriodKey      string             `json:"period_key"`
	GrantedTotal   int                `json:"granted_total"`
	PurchasedTotal int                `json:"purchased_total"`
	IssuedTotal    int                `json:"issued_total"`
	Balance        int                `json:"balance"`
	UnitPriceCents int                `json:"unit_price_cents"`
}

// OrderDTO is a purchase of extra activation codes.
type OrderDTO struct {
	ID             string             `json:"id"`
	ClubID         string             `json:"club_id"`
	ClubName       string             `json:"club_name,omitempty"`
	Quantity       int                `json:"quantity"`
	Plan           domain.BillingPlan `json:"plan"`
	UnitPriceCents int                `json:"unit_price_cents"`
	DiscountPct    int                `json:"discount_pct"`
	SubtotalCents  int                `json:"subtotal_cents"`
	TotalCents     int                `json:"total_cents"`
	Status         domain.OrderStatus `json:"status"`
	CreatedAt      time.Time          `json:"created_at"`
	PaidAt         *time.Time         `json:"paid_at"`
}

func NewOrderDTO(o *domain.QROrder) OrderDTO {
	return OrderDTO{
		ID:             o.ID,
		ClubID:         o.ClubID,
		Quantity:       o.Quantity,
		Plan:           o.Plan,
		UnitPriceCents: o.UnitPriceCents,
		DiscountPct:    o.DiscountPct,
		SubtotalCents:  o.SubtotalCents,
		TotalCents:     o.TotalCents,
		Status:         o.Status,
		CreatedAt:      o.CreatedAt,
		PaidAt:         o.PaidAt,
	}
}

// ---- videos -----------------------------------------------------------------

// VideoDTO is the portal representation of a training video.
type VideoDTO struct {
	ID              string             `json:"id"`
	ClubID          *string            `json:"club_id"`
	TrainerID       *string            `json:"trainer_id"`
	TrainerName     *string            `json:"trainer_name"`
	Title           Bilingual          `json:"title"`
	Description     BilingualNullable  `json:"description"`
	SkillLevel      domain.SkillLevel  `json:"skill_level"`
	Tags            []string           `json:"tags"`
	DurationSeconds int                `json:"duration_seconds"`
	Points          int                `json:"points"`
	PlaybackURL     *string            `json:"playback_url"`
	ThumbnailURL    *string            `json:"thumbnail_url"`
	Status          domain.VideoStatus `json:"status"`
	RejectionReason *string            `json:"rejection_reason"`
	PublishedAt     *time.Time         `json:"published_at"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
	// IsGeneral marks a training from the DARF library that every club's
	// students see, as opposed to the club's own upload.
	IsGeneral bool `json:"is_general"`
}

func NewVideoDTO(v *domain.Video, trainerName *string) VideoDTO {
	tags := v.Tags
	if tags == nil {
		tags = []string{}
	}
	return VideoDTO{
		ID:              v.ID,
		ClubID:          v.ClubID,
		TrainerID:       v.TrainerID,
		TrainerName:     trainerName,
		Title:           Bilingual{RU: v.TitleRU, EN: v.TitleEN},
		Description:     BilingualNullable{RU: v.DescriptionRU, EN: v.DescriptionEN},
		SkillLevel:      v.SkillLevel,
		Tags:            tags,
		DurationSeconds: v.DurationSeconds,
		Points:          v.Points,
		PlaybackURL:     v.PlaybackURL,
		ThumbnailURL:    v.ThumbnailURL,
		Status:          v.Status,
		RejectionReason: v.RejectionReason,
		PublishedAt:     v.PublishedAt,
		CreatedAt:       v.CreatedAt,
		UpdatedAt:       v.UpdatedAt,
		IsGeneral:       v.ClubID == nil,
	}
}

// ---- training requests & mailbox -------------------------------------------

// RequestDTO is a club's request for a custom exercise.
type RequestDTO struct {
	ID               string               `json:"id"`
	ClubID           string               `json:"club_id"`
	ClubName         string               `json:"club_name,omitempty"`
	Title            string               `json:"title"`
	Description      string               `json:"description"`
	SkillLevel       domain.SkillLevel    `json:"skill_level"`
	Tags             []string             `json:"tags"`
	Equipment        *string              `json:"equipment"`
	Athletes         *int                 `json:"athletes"`
	PlaybackURL      *string              `json:"playback_url"`
	ThumbnailURL     *string              `json:"thumbnail_url"`
	DurationSeconds  int                  `json:"duration_seconds"`
	MediaStatus      domain.VideoStatus   `json:"media_status"`
	Status           domain.RequestStatus `json:"status"`
	Complexity       *domain.Complexity   `json:"complexity"`
	QuotedPriceCents *int                 `json:"quoted_price_cents"`
	ExpertNotes      *string              `json:"expert_notes"`
	ReviewedAt       *time.Time           `json:"reviewed_at"`
	CreatedAt        time.Time            `json:"created_at"`
	UpdatedAt        time.Time            `json:"updated_at"`
}

func NewRequestDTO(r *domain.TrainingRequest) RequestDTO {
	tags := r.Tags
	if tags == nil {
		tags = []string{}
	}
	return RequestDTO{
		ID:               r.ID,
		ClubID:           r.ClubID,
		Title:            r.Title,
		Description:      r.Description,
		SkillLevel:       r.SkillLevel,
		Tags:             tags,
		Equipment:        r.Equipment,
		Athletes:         r.Athletes,
		PlaybackURL:      r.PlaybackURL,
		ThumbnailURL:     r.ThumbnailURL,
		DurationSeconds:  r.DurationSeconds,
		MediaStatus:      r.MediaStatus,
		Status:           r.Status,
		Complexity:       r.Complexity,
		QuotedPriceCents: r.QuotedPriceCents,
		ExpertNotes:      r.ExpertNotes,
		ReviewedAt:       r.ReviewedAt,
		CreatedAt:        r.CreatedAt,
		UpdatedAt:        r.UpdatedAt,
	}
}

// MessageDTO is one mailbox entry.
type MessageDTO struct {
	ID         string               `json:"id"`
	ClubID     string               `json:"club_id"`
	RequestID  *string              `json:"request_id"`
	Sender     domain.MessageSender `json:"sender"`
	AuthorName *string              `json:"author_name"`
	Subject    string               `json:"subject"`
	Body       string               `json:"body"`
	ReadAt     *time.Time           `json:"read_at"`
	CreatedAt  time.Time            `json:"created_at"`
}

func NewMessageDTO(m *domain.Message, authorName *string) MessageDTO {
	return MessageDTO{
		ID:         m.ID,
		ClubID:     m.ClubID,
		RequestID:  m.RequestID,
		Sender:     m.Sender,
		AuthorName: authorName,
		Subject:    m.Subject,
		Body:       m.Body,
		ReadAt:     m.ReadAt,
		CreatedAt:  m.CreatedAt,
	}
}
