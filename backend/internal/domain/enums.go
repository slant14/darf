// Package domain holds the core entities and enum types shared across feature
// packages. It has no dependency on HTTP, storage, or auth so it can be imported
// freely without creating cycles.
package domain

import "fmt"

// BillingPlan is the club's subscription. It drives both the monthly QR quota
// and the per-code price when a club orders extra codes.
type BillingPlan string

const (
	PlanMonthly BillingPlan = "monthly"
	PlanYearly  BillingPlan = "yearly"
)

func (p BillingPlan) Valid() bool { return p == PlanMonthly || p == PlanYearly }

// SkillLevel is the 1..5 difficulty ordering of a training.
type SkillLevel string

const (
	LevelNovice       SkillLevel = "novice"
	LevelBeginner     SkillLevel = "beginner"
	LevelIntermediate SkillLevel = "intermediate"
	LevelAdvanced     SkillLevel = "advanced"
	LevelExpert       SkillLevel = "expert"
)

var skillOrder = map[SkillLevel]int{
	LevelNovice: 1, LevelBeginner: 2, LevelIntermediate: 3, LevelAdvanced: 4, LevelExpert: 5,
}

func (l SkillLevel) Valid() bool { _, ok := skillOrder[l]; return ok }
func (l SkillLevel) Order() int  { return skillOrder[l] }

// Role separates club accounts from DARF platform staff.
type Role string

const (
	RoleOwner Role = "owner" // the club account holder
	RoleStaff Role = "staff" // additional club managers
	RoleAdmin Role = "admin" // DARF platform staff, no club
)

func (r Role) Valid() bool { return r == RoleOwner || r == RoleStaff || r == RoleAdmin }

// IsClub reports whether the role belongs to a club rather than the platform.
func (r Role) IsClub() bool { return r == RoleOwner || r == RoleStaff }

// Status is the account (and club) lifecycle.
type Status string

const (
	StatusPending   Status = "pending"
	StatusActive    Status = "active"
	StatusSuspended Status = "suspended"
)

func (s Status) Valid() bool {
	return s == StatusPending || s == StatusActive || s == StatusSuspended
}

// StudentStatus tracks whether a student has actually started using the app.
type StudentStatus string

const (
	StudentInvited  StudentStatus = "invited" // has a code, has not scanned it yet
	StudentActive   StudentStatus = "active"
	StudentInactive StudentStatus = "inactive"
)

func (s StudentStatus) Valid() bool {
	return s == StudentInvited || s == StudentActive || s == StudentInactive
}

// CodeStatus is the activation-code (QR) lifecycle.
type CodeStatus string

const (
	CodeIssued   CodeStatus = "issued"   // printed / handed out, not scanned
	CodeActive   CodeStatus = "active"   // bound to one device
	CodeRevoked  CodeStatus = "revoked"  // cancelled by the club
	CodeReplaced CodeStatus = "replaced" // superseded by a newer code
)

func (s CodeStatus) Valid() bool {
	switch s {
	case CodeIssued, CodeActive, CodeRevoked, CodeReplaced:
		return true
	}
	return false
}

// Live reports whether a code can still be scanned.
func (s CodeStatus) Live() bool { return s == CodeIssued || s == CodeActive }

// CodeReason records why a code was issued — the club's audit trail for the
// "changed phone or SIM, needs a new QR" case.
type CodeReason string

const (
	ReasonInitial      CodeReason = "initial"
	ReasonDeviceChange CodeReason = "device_change"
	ReasonLost         CodeReason = "lost"
	ReasonOther        CodeReason = "other"
)

func (r CodeReason) Valid() bool {
	switch r {
	case ReasonInitial, ReasonDeviceChange, ReasonLost, ReasonOther:
		return true
	}
	return false
}

// CreditReason labels a row in the QR credit ledger.
type CreditReason string

const (
	CreditPlanGrant  CreditReason = "plan_grant" // the plan's periodic quota
	CreditPurchase   CreditReason = "purchase"   // a paid order
	CreditIssue      CreditReason = "issue"      // a code was issued (-1)
	CreditRefund     CreditReason = "refund"
	CreditAdjustment CreditReason = "adjustment"
)

// OrderStatus is the lifecycle of an extra-codes order.
type OrderStatus string

const (
	OrderPending   OrderStatus = "pending"
	OrderPaid      OrderStatus = "paid"
	OrderCancelled OrderStatus = "cancelled"
)

func (s OrderStatus) Valid() bool {
	return s == OrderPending || s == OrderPaid || s == OrderCancelled
}

// RequestStatus is the special-training request lifecycle. The club drafts and
// submits; DARF experts review and quote; the club accepts or declines.
type RequestStatus string

const (
	RequestDraft     RequestStatus = "draft"
	RequestSubmitted RequestStatus = "submitted"
	RequestInReview  RequestStatus = "in_review"
	RequestQuoted    RequestStatus = "quoted"
	RequestAccepted  RequestStatus = "accepted"
	RequestDeclined  RequestStatus = "declined"
	RequestDelivered RequestStatus = "delivered"
)

func (s RequestStatus) Valid() bool {
	switch s {
	case RequestDraft, RequestSubmitted, RequestInReview, RequestQuoted,
		RequestAccepted, RequestDeclined, RequestDelivered:
		return true
	}
	return false
}

// Complexity is the experts' verdict on how technical an exercise is; it is
// what the quoted implementation price is based on.
type Complexity string

const (
	ComplexityStandard Complexity = "standard"
	ComplexityAdvanced Complexity = "advanced"
	ComplexityExpert   Complexity = "expert"
)

func (c Complexity) Valid() bool {
	return c == ComplexityStandard || c == ComplexityAdvanced || c == ComplexityExpert
}

// MessageSender is which side of the mailbox a message came from.
type MessageSender string

const (
	SenderPlatform MessageSender = "platform"
	SenderClub     MessageSender = "club"
)

func (s MessageSender) Valid() bool { return s == SenderPlatform || s == SenderClub }

// VideoStatus is the video lifecycle.
type VideoStatus string

const (
	VideoDraft      VideoStatus = "draft"
	VideoUploading  VideoStatus = "uploading"
	VideoProcessing VideoStatus = "processing"
	VideoReady      VideoStatus = "ready"
	VideoPublished  VideoStatus = "published"
	VideoArchived   VideoStatus = "archived"
	VideoRejected   VideoStatus = "rejected"
	VideoFailed     VideoStatus = "failed"
)

func (s VideoStatus) Valid() bool {
	switch s {
	case VideoDraft, VideoUploading, VideoProcessing, VideoReady,
		VideoPublished, VideoArchived, VideoRejected, VideoFailed:
		return true
	}
	return false
}

// EventType enumerates the analytics events the mobile app posts. The club
// product reports on training completion, not on social engagement, so the set
// is deliberately small.
type EventType string

const (
	EventViewStart    EventType = "view_start"
	EventProgress     EventType = "progress"
	EventViewComplete EventType = "view_complete"
	EventRating       EventType = "rating"
)

func (e EventType) Valid() bool {
	switch e {
	case EventViewStart, EventProgress, EventViewComplete, EventRating:
		return true
	}
	return false
}

// CanonicalTags is the closed set of football training-focus tags
// (RU canonical → EN). Video and request tags are validated against these keys.
var CanonicalTags = map[string]string{
	"Пас":             "Passing",
	"Приём мяча":      "First touch",
	"Дриблинг":        "Dribbling",
	"Удар по воротам": "Finishing",
	"Слабая нога":     "Weak foot",
	"Работа ног":      "Footwork",
	"Защита":          "Defending",
	"Атака":           "Attacking",
	"Стандарты":       "Set pieces",
	"Вратарь":         "Goalkeeping",
	"Разминка":        "Warm-up",
	"Кардио":          "Cardio",
	"Выносливость":    "Endurance",
	"Скорость":        "Speed",
	"Медленный темп":  "Slow tempo",
	"Быстрый темп":    "Fast tempo",
	"До 10 минут":     "Under 10 min",
}

// ValidateTags returns an error if any tag is not in the canonical set.
func ValidateTags(tags []string) error {
	for _, t := range tags {
		if _, ok := CanonicalTags[t]; !ok {
			return fmt.Errorf("unknown tag: %q", t)
		}
	}
	return nil
}
