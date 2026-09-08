package domain

import "time"

// Club is the customer: a football club that buys DARF for its students.
type Club struct {
	ID             string
	Name           string
	City           *string
	Plan           BillingPlan
	PlanStartedAt  time.Time
	PrimaryColor   string
	SecondaryColor string
	LogoURL        *string
	Status         Status
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// User is a portal account: a club owner, club staff, or DARF platform admin.
type User struct {
	ID           string
	ClubID       *string // nil only for platform admins
	Email        string
	PasswordHash string // never serialized to clients
	Name         string
	Role         Role
	Status       Status
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Trainer is a coach a club attributes its videos to. Trainers are not accounts.
type Trainer struct {
	ID        string
	ClubID    string
	Name      string
	Title     *string
	AvatarURL *string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Student trains at the club and uses the mobile app. A name is the only
// personal detail the platform stores.
type Student struct {
	ID          string
	ClubID      string
	Name        string
	Squad       *string
	Status      StudentStatus
	AppUserID   *string
	ActivatedAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ActivationCode is the QR handed to one student. It binds to the first device
// that scans it; a new phone or SIM needs a freshly issued code.
type ActivationCode struct {
	ID          string
	ClubID      string
	StudentID   string
	Code        string
	Status      CodeStatus
	Reason      CodeReason
	DeviceID    *string
	IssuedAt    time.Time
	ActivatedAt *time.Time
	RevokedAt   *time.Time
	ReplacesID  *string
}

// QROrder is a club's purchase of extra activation codes beyond its plan quota.
type QROrder struct {
	ID             string
	ClubID         string
	Quantity       int
	Plan           BillingPlan
	UnitPriceCents int
	DiscountPct    int
	SubtotalCents  int
	TotalCents     int
	Status         OrderStatus
	CreatedBy      *string
	CreatedAt      time.Time
	PaidAt         *time.Time
}

// Video is a training lesson. A nil ClubID marks a general DARF training that
// every club's students see; otherwise it belongs to that club alone.
type Video struct {
	ID              string
	ClubID          *string
	TrainerID       *string
	TitleRU         string
	TitleEN         *string
	DescriptionRU   *string
	DescriptionEN   *string
	SkillLevel      SkillLevel
	Tags            []string
	DurationSeconds int
	Points          int
	StorageKey      *string
	PlaybackURL     *string
	ThumbnailURL    *string
	Status          VideoStatus
	RejectionReason *string
	PublishedAt     *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// TrainingRequest is a club asking DARF to build a custom exercise for its
// students, with a reference video the club records itself.
type TrainingRequest struct {
	ID               string
	ClubID           string
	CreatedBy        *string
	Title            string
	Description      string
	SkillLevel       SkillLevel
	Tags             []string
	Equipment        *string
	Athletes         *int
	StorageKey       *string
	PlaybackURL      *string
	ThumbnailURL     *string
	DurationSeconds  int
	MediaStatus      VideoStatus
	Status           RequestStatus
	Complexity       *Complexity
	QuotedPriceCents *int
	ExpertNotes      *string
	ReviewedBy       *string
	ReviewedAt       *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// Message is one entry in a club's in-platform mailbox.
type Message struct {
	ID        string
	ClubID    string
	RequestID *string
	Sender    MessageSender
	AuthorID  *string
	Subject   string
	Body      string
	ReadAt    *time.Time
	CreatedAt time.Time
}
