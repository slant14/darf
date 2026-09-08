package app

import (
	"github.com/darf/portal/internal/domain"
)

// bilingual is the app-facing pair where EN falls back to RU when absent.
type bilingual struct {
	RU string `json:"ru"`
	EN string `json:"en"`
}

func bl(ru string, en *string) bilingual {
	e := ru
	if en != nil && *en != "" {
		e = *en
	}
	return bilingual{RU: ru, EN: e}
}

func blNullable(ru, en *string) bilingual {
	r := ""
	if ru != nil {
		r = *ru
	}
	return bl(r, en)
}

// clubDTO is the club identity the app themes itself with: a student sees their
// own club's colours and crest inside DARF.
type clubDTO struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	PrimaryColor   string  `json:"primary_color"`
	SecondaryColor string  `json:"secondary_color"`
	LogoURL        *string `json:"logo_url"`
}

func newClubDTO(c *domain.Club) clubDTO {
	return clubDTO{
		ID:             c.ID,
		Name:           c.Name,
		PrimaryColor:   c.PrimaryColor,
		SecondaryColor: c.SecondaryColor,
		LogoURL:        c.LogoURL,
	}
}

// studentDTO is what the app knows about its user: a name and a club. Nothing
// else is collected, so nothing else can be returned.
type studentDTO struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Squad *string `json:"squad"`
}

func newStudentDTO(s *domain.Student) studentDTO {
	return studentDTO{ID: s.ID, Name: s.Name, Squad: s.Squad}
}

// cardDTO is one training in the app's feed.
type cardDTO struct {
	ID              string            `json:"id"`
	Title           bilingual         `json:"title"`
	Description     bilingual         `json:"description"`
	SkillLevel      domain.SkillLevel `json:"skill_level"`
	Tags            []string          `json:"tags"`
	DurationSeconds int               `json:"duration_seconds"`
	Points          int               `json:"points"`
	ThumbnailURL    *string           `json:"thumbnail_url"`
	PlaybackURL     *string           `json:"playback_url"`
	// Source separates the DARF library from the student's own club trainings.
	Source      string  `json:"source"` // "general" | "club"
	TrainerName *string `json:"trainer_name"`
}

func newCardDTO(v *domain.Video, trainerName *string) cardDTO {
	tags := v.Tags
	if tags == nil {
		tags = []string{}
	}
	source := "general"
	if v.ClubID != nil {
		source = "club"
	}
	return cardDTO{
		ID:              v.ID,
		Title:           bl(v.TitleRU, v.TitleEN),
		Description:     blNullable(v.DescriptionRU, v.DescriptionEN),
		SkillLevel:      v.SkillLevel,
		Tags:            tags,
		DurationSeconds: v.DurationSeconds,
		Points:          v.Points,
		ThumbnailURL:    v.ThumbnailURL,
		PlaybackURL:     v.PlaybackURL,
		Source:          source,
		TrainerName:     trainerName,
	}
}
