// Package domain holds the core entities and enum types shared across feature
// packages. It has no dependency on HTTP, storage, or auth so it can be imported
// freely without creating cycles.
package domain

import "fmt"

// Sport is the discipline. DARF has exactly two, forever.
type Sport string

const (
	SportSoccer Sport = "soccer"
	SportBoxing Sport = "boxing"
)

func (s Sport) Valid() bool { return s == SportSoccer || s == SportBoxing }

// SkillLevel is the 1..5 difficulty ordering.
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

// Role distinguishes instructors from admins.
type Role string

const (
	RoleInstructor Role = "instructor"
	RoleAdmin      Role = "admin"
)

func (r Role) Valid() bool { return r == RoleInstructor || r == RoleAdmin }

// Status is the instructor account lifecycle.
type Status string

const (
	StatusPending   Status = "pending"
	StatusActive    Status = "active"
	StatusSuspended Status = "suspended"
)

func (s Status) Valid() bool {
	return s == StatusPending || s == StatusActive || s == StatusSuspended
}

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

// EventType enumerates analytics event kinds posted by the mobile app.
type EventType string

const (
	EventImpression   EventType = "impression"
	EventViewStart    EventType = "view_start"
	EventProgress     EventType = "progress"
	EventViewComplete EventType = "view_complete"
	EventLike         EventType = "like"
	EventUnlike       EventType = "unlike"
	EventFollow       EventType = "follow"
	EventShare        EventType = "share"
	EventRating       EventType = "rating"
)

func (e EventType) Valid() bool {
	switch e {
	case EventImpression, EventViewStart, EventProgress, EventViewComplete,
		EventLike, EventUnlike, EventFollow, EventShare, EventRating:
		return true
	}
	return false
}

// Platform / Language are optional event dimensions.
type Platform string

const (
	PlatformIOS     Platform = "ios"
	PlatformAndroid Platform = "android"
)

func (p Platform) Valid() bool { return p == PlatformIOS || p == PlatformAndroid }

type Language string

const (
	LangRU Language = "ru"
	LangEN Language = "en"
)

func (l Language) Valid() bool { return l == LangRU || l == LangEN }

// CanonicalTags is the closed set of training-focus tags (RU canonical → EN).
// Video tags are validated against these keys.
var CanonicalTags = map[string]string{
	"Руки":             "Hands",
	"Корпус":           "Body",
	"Атака":            "Attack",
	"Разминка":         "Warm-up",
	"Боксёрский мешок": "Heavy bag",
	"Защита":           "Defense",
	"Пас":              "Passing",
	"Слабая нога":      "Weak foot",
	"Кардио":           "Cardio",
	"Работа ног":       "Footwork",
	"Выносливость":     "Endurance",
	"Медленный темп":   "Slow tempo",
	"Быстрый темп":     "Fast tempo",
	"До 10 минут":      "Under 10 min",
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
