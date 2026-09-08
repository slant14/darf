package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/darf/portal/internal/domain"
)

func TestHashPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if strings.Contains(hash, "correct horse") {
		t.Fatal("hash must not contain the plaintext")
	}
	if !CheckPassword(hash, "correct horse battery staple") {
		t.Error("the correct password was rejected")
	}
	if CheckPassword(hash, "wrong password") {
		t.Error("an incorrect password was accepted")
	}
}

func TestHashPasswordIsSalted(t *testing.T) {
	a, err := HashPassword("same-password")
	if err != nil {
		t.Fatal(err)
	}
	b, err := HashPassword("same-password")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Error("two hashes of the same password are identical: the salt is not random")
	}
}

func TestCheckPasswordRejectsMalformedHash(t *testing.T) {
	if CheckPassword("not-a-bcrypt-hash", "anything") {
		t.Error("a malformed hash must never verify")
	}
}

func newAuthenticator() *Authenticator {
	return NewAuthenticator([]byte("test-secret-value"), 15*time.Minute, 7*24*time.Hour)
}

func TestIssueAndParseAccess(t *testing.T) {
	a := newAuthenticator()
	token, err := a.IssueAccess("admin-1", "", domain.RoleAdmin, domain.StatusActive)
	if err != nil {
		t.Fatalf("IssueAccess: %v", err)
	}
	claims, err := a.ParseAccess(token)
	if err != nil {
		t.Fatalf("ParseAccess: %v", err)
	}
	if claims.Subject != "admin-1" {
		t.Errorf("subject = %q, want %q", claims.Subject, "admin-1")
	}
	if claims.Role != domain.RoleAdmin {
		t.Errorf("role = %q, want %q", claims.Role, domain.RoleAdmin)
	}
	if claims.Status != domain.StatusActive {
		t.Errorf("status = %q, want %q", claims.Status, domain.StatusActive)
	}
}

func TestAccessAndRefreshTokensAreNotInterchangeable(t *testing.T) {
	a := newAuthenticator()
	access, err := a.IssueAccess("u1", "club-1", domain.RoleOwner, domain.StatusActive)
	if err != nil {
		t.Fatal(err)
	}
	refresh, err := a.IssueRefresh("u1")
	if err != nil {
		t.Fatal(err)
	}
	// A refresh token must not authenticate a request, and an access token must
	// not be spendable at the refresh endpoint.
	if _, err := a.ParseAccess(refresh); err == nil {
		t.Error("a refresh token was accepted as an access token")
	}
	if _, err := a.ParseRefresh(access); err == nil {
		t.Error("an access token was accepted as a refresh token")
	}
}

func TestParseRejectsForeignSignature(t *testing.T) {
	issuer := newAuthenticator()
	token, err := issuer.IssueAccess("u1", "club-1", domain.RoleOwner, domain.StatusActive)
	if err != nil {
		t.Fatal(err)
	}
	other := NewAuthenticator([]byte("a-different-secret"), 15*time.Minute, time.Hour)
	if _, err := other.ParseAccess(token); err == nil {
		t.Error("a token signed with another secret was accepted")
	}
}

func TestParseRejectsExpiredToken(t *testing.T) {
	expired := NewAuthenticator([]byte("test-secret-value"), -time.Minute, time.Hour)
	token, err := expired.IssueAccess("u1", "club-1", domain.RoleOwner, domain.StatusActive)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := expired.ParseAccess(token); err == nil {
		t.Error("an expired token was accepted")
	}
}

func TestParseRejectsGarbage(t *testing.T) {
	a := newAuthenticator()
	for _, token := range []string{"", "not.a.jwt", "aaa.bbb.ccc"} {
		if _, err := a.ParseAccess(token); err == nil {
			t.Errorf("ParseAccess(%q) accepted a malformed token", token)
		}
	}
}

func TestAccessTokenCarriesTheClub(t *testing.T) {
	a := newAuthenticator()
	token, err := a.IssueAccess("owner-1", "club-42", domain.RoleOwner, domain.StatusActive)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := a.ParseAccess(token)
	if err != nil {
		t.Fatal(err)
	}
	// Club scoping rides on the token so middleware can authorise without a
	// database round-trip on every request.
	if claims.ClubID != "club-42" {
		t.Errorf("club = %q, want %q", claims.ClubID, "club-42")
	}
	if claims.Role != domain.RoleOwner {
		t.Errorf("role = %q, want owner", claims.Role)
	}
}

func TestEffectiveStatusFoldsInTheClubStatus(t *testing.T) {
	clubID := "club-1"
	active := &domain.User{ID: "u1", ClubID: &clubID, Role: domain.RoleOwner, Status: domain.StatusActive}

	suspendedClub := &domain.Club{ID: clubID, Status: domain.StatusSuspended}
	if got := EffectiveStatus(active, suspendedClub); got != domain.StatusSuspended {
		t.Errorf("an active owner of a suspended club = %q, want suspended", got)
	}

	pendingClub := &domain.Club{ID: clubID, Status: domain.StatusPending}
	if got := EffectiveStatus(active, pendingClub); got != domain.StatusPending {
		t.Errorf("an owner of a club awaiting approval = %q, want pending", got)
	}

	liveClub := &domain.Club{ID: clubID, Status: domain.StatusActive}
	pendingUser := &domain.User{ID: "u2", ClubID: &clubID, Role: domain.RoleStaff, Status: domain.StatusPending}
	if got := EffectiveStatus(pendingUser, liveClub); got != domain.StatusPending {
		t.Errorf("a pending staff account in a live club = %q, want pending", got)
	}
	if got := EffectiveStatus(active, liveClub); got != domain.StatusActive {
		t.Errorf("an active owner of a live club = %q, want active", got)
	}

	admin := &domain.User{ID: "a1", Role: domain.RoleAdmin, Status: domain.StatusActive}
	if got := EffectiveStatus(admin, nil); got != domain.StatusActive {
		t.Errorf("a platform admin belongs to no club, got %q", got)
	}
}
