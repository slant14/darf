package domain

import "testing"

func TestSportIsClosedToTwoDisciplines(t *testing.T) {
	// The brief is explicit: soccer and boxing, no other sports ever.
	if !SportSoccer.Valid() || !SportBoxing.Valid() {
		t.Fatal("the two supported disciplines must validate")
	}
	for _, s := range []Sport{"tennis", "mma", "", "SOCCER"} {
		if s.Valid() {
			t.Errorf("Sport(%q) validated; the set must stay closed", s)
		}
	}
}

func TestSkillLevelOrdering(t *testing.T) {
	levels := []SkillLevel{LevelNovice, LevelBeginner, LevelIntermediate, LevelAdvanced, LevelExpert}
	for i, l := range levels {
		if !l.Valid() {
			t.Errorf("level %q should be valid", l)
		}
		if got := l.Order(); got != i+1 {
			t.Errorf("Order(%q) = %d, want %d", l, got, i+1)
		}
	}
	if SkillLevel("legendary").Valid() {
		t.Error("an unknown level must not validate")
	}
}

func TestVideoStatusCoversTheWholeLifecycle(t *testing.T) {
	for _, s := range []VideoStatus{
		VideoDraft, VideoUploading, VideoProcessing, VideoReady,
		VideoPublished, VideoArchived, VideoRejected, VideoFailed,
	} {
		if !s.Valid() {
			t.Errorf("status %q should be valid", s)
		}
	}
	if VideoStatus("deleted").Valid() {
		t.Error("an unknown status must not validate")
	}
}

func TestValidateTagsAcceptsTheCanonicalSet(t *testing.T) {
	all := make([]string, 0, len(CanonicalTags))
	for ru := range CanonicalTags {
		all = append(all, ru)
	}
	if err := ValidateTags(all); err != nil {
		t.Errorf("the full canonical set was rejected: %v", err)
	}
	if err := ValidateTags(nil); err != nil {
		t.Errorf("an empty tag list is valid, got %v", err)
	}
}

func TestValidateTagsRejectsUnknownTags(t *testing.T) {
	// Tags are stored in Russian; the English label is a display concern and is
	// not itself a valid stored value.
	for _, tag := range []string{"Hands", "Кроссфит", "", "руки"} {
		if err := ValidateTags([]string{tag}); err == nil {
			t.Errorf("ValidateTags(%q) accepted a tag outside the canonical set", tag)
		}
	}
}

func TestCanonicalTagsHaveEnglishLabels(t *testing.T) {
	if len(CanonicalTags) != 14 {
		t.Errorf("canonical tag count = %d, want the 14 listed in the brief", len(CanonicalTags))
	}
	for ru, en := range CanonicalTags {
		if en == "" {
			t.Errorf("tag %q has no English label", ru)
		}
	}
}

func TestRoleAndStatusValidation(t *testing.T) {
	if !RoleInstructor.Valid() || !RoleAdmin.Valid() {
		t.Error("both roles must validate")
	}
	if Role("superuser").Valid() {
		t.Error("an unknown role must not validate")
	}
	for _, s := range []Status{StatusPending, StatusActive, StatusSuspended} {
		if !s.Valid() {
			t.Errorf("status %q should be valid", s)
		}
	}
	if Status("deleted").Valid() {
		t.Error("an unknown account status must not validate")
	}
}

func TestEventTypeValidation(t *testing.T) {
	for _, e := range []EventType{
		EventImpression, EventViewStart, EventProgress, EventViewComplete,
		EventLike, EventUnlike, EventFollow, EventShare, EventRating,
	} {
		if !e.Valid() {
			t.Errorf("event type %q should be valid", e)
		}
	}
	if EventType("purchase").Valid() {
		t.Error("an unknown event type must not validate")
	}
}
