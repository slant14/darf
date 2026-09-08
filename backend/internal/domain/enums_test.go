package domain

import "testing"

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

func TestBillingPlanIsClosed(t *testing.T) {
	if !PlanMonthly.Valid() || !PlanYearly.Valid() {
		t.Fatal("both subscription plans must validate")
	}
	for _, p := range []BillingPlan{"weekly", "", "MONTHLY", "lifetime"} {
		if p.Valid() {
			t.Errorf("BillingPlan(%q) validated; the set must stay closed", p)
		}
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
	// not itself a valid stored value. Boxing vocabulary is gone for good.
	for _, tag := range []string{"Passing", "Боксёрский мешок", "Кроссфит", "", "пас"} {
		if err := ValidateTags([]string{tag}); err == nil {
			t.Errorf("ValidateTags(%q) accepted a tag outside the canonical set", tag)
		}
	}
}

func TestCanonicalTagsHaveEnglishLabels(t *testing.T) {
	for ru, en := range CanonicalTags {
		if en == "" {
			t.Errorf("tag %q has no English label", ru)
		}
	}
}

func TestRoleSeparatesClubAccountsFromPlatformStaff(t *testing.T) {
	for _, r := range []Role{RoleOwner, RoleStaff, RoleAdmin} {
		if !r.Valid() {
			t.Errorf("role %q should be valid", r)
		}
	}
	if Role("instructor").Valid() {
		t.Error("the retired instructor role must not validate")
	}
	if !RoleOwner.IsClub() || !RoleStaff.IsClub() {
		t.Error("owner and staff belong to a club")
	}
	if RoleAdmin.IsClub() {
		t.Error("platform admins must not be treated as club accounts")
	}
}

func TestStatusValidation(t *testing.T) {
	for _, s := range []Status{StatusPending, StatusActive, StatusSuspended} {
		if !s.Valid() {
			t.Errorf("status %q should be valid", s)
		}
	}
	if Status("deleted").Valid() {
		t.Error("an unknown account status must not validate")
	}
}

func TestCodeStatusLiveness(t *testing.T) {
	for _, s := range []CodeStatus{CodeIssued, CodeActive, CodeRevoked, CodeReplaced} {
		if !s.Valid() {
			t.Errorf("code status %q should be valid", s)
		}
	}
	if !CodeIssued.Live() || !CodeActive.Live() {
		t.Error("issued and activated codes are still scannable")
	}
	if CodeRevoked.Live() || CodeReplaced.Live() {
		t.Error("a retired code must never be scannable again")
	}
}

func TestEventTypeIsLimitedToTrainingSignals(t *testing.T) {
	for _, e := range []EventType{EventViewStart, EventProgress, EventViewComplete, EventRating} {
		if !e.Valid() {
			t.Errorf("event type %q should be valid", e)
		}
	}
	// Social-feed events were dropped with the instructor product.
	for _, e := range []EventType{"impression", "like", "share", "follow"} {
		if EventType(e).Valid() {
			t.Errorf("event type %q should no longer validate", e)
		}
	}
}

func TestRequestLifecycleValidation(t *testing.T) {
	for _, s := range []RequestStatus{
		RequestDraft, RequestSubmitted, RequestInReview, RequestQuoted,
		RequestAccepted, RequestDeclined, RequestDelivered,
	} {
		if !s.Valid() {
			t.Errorf("request status %q should be valid", s)
		}
	}
	if RequestStatus("paid").Valid() {
		t.Error("an unknown request status must not validate")
	}
	for _, c := range []Complexity{ComplexityStandard, ComplexityAdvanced, ComplexityExpert} {
		if !c.Valid() {
			t.Errorf("complexity %q should be valid", c)
		}
	}
}
