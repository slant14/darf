package app

import "github.com/darf/portal/internal/domain"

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

type cardInstructor struct {
	ID          string       `json:"id"`
	Name        bilingual    `json:"name"`
	Sport       domain.Sport `json:"sport"`
	AccentColor string       `json:"accent_color"`
	Verified    bool         `json:"verified"`
}

type cardDTO struct {
	ID              string            `json:"id"`
	Title           bilingual         `json:"title"`
	Description     bilingual         `json:"description"`
	Sport           domain.Sport      `json:"sport"`
	SkillLevel      domain.SkillLevel `json:"skill_level"`
	Tags            []string          `json:"tags"`
	DurationSeconds int               `json:"duration_seconds"`
	Points          int               `json:"points"`
	IsFree          bool              `json:"is_free"`
	ThumbnailURL    *string           `json:"thumbnail_url"`
	PlaybackURL     *string           `json:"playback_url"`
	Instructor      cardInstructor    `json:"instructor"`
}

func newCardDTO(v *domain.Video, in *domain.Instructor) cardDTO {
	tags := v.Tags
	if tags == nil {
		tags = []string{}
	}
	c := cardDTO{
		ID:              v.ID,
		Title:           bl(v.TitleRU, v.TitleEN),
		Description:     blNullable(v.DescriptionRU, v.DescriptionEN),
		Sport:           v.Sport,
		SkillLevel:      v.SkillLevel,
		Tags:            tags,
		DurationSeconds: v.DurationSeconds,
		Points:          v.Points,
		IsFree:          v.IsFree,
		ThumbnailURL:    v.ThumbnailURL,
		PlaybackURL:     v.PlaybackURL,
	}
	if in != nil {
		c.Instructor = cardInstructor{
			ID:          in.ID,
			Name:        bl(in.NameRU, in.NameEN),
			Sport:       in.Sport,
			AccentColor: in.AccentColor,
			Verified:    in.Verified,
		}
	}
	return c
}

type profileDTO struct {
	ID          string       `json:"id"`
	Name        bilingual    `json:"name"`
	Sport       domain.Sport `json:"sport"`
	Bio         bilingual    `json:"bio"`
	AvatarURL   *string      `json:"avatar_url"`
	AccentColor string       `json:"accent_color"`
	Verified    bool         `json:"verified"`
}

func newProfileDTO(in *domain.Instructor) profileDTO {
	return profileDTO{
		ID:          in.ID,
		Name:        bl(in.NameRU, in.NameEN),
		Sport:       in.Sport,
		Bio:         blNullable(in.BioRU, in.BioEN),
		AvatarURL:   in.AvatarURL,
		AccentColor: in.AccentColor,
		Verified:    in.Verified,
	}
}
