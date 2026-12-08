package security

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func TestPasswordArgon2RoundTrip(t *testing.T) {
	h, err := HashPassword("S3cret!pass")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$") {
		t.Fatalf("unexpected hash format %q", h)
	}
	if ok, err := VerifyPassword(h, "S3cret!pass"); !ok || err != nil {
		t.Fatalf("expected match, got ok=%v err=%v", ok, err)
	}
	if ok, _ := VerifyPassword(h, "wrong"); ok {
		t.Fatal("wrong password matched")
	}
}

func TestPasswordBcryptAndUnknownFormat(t *testing.T) {
	b, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
	if ok, err := VerifyPassword(string(b), "pw"); !ok || err != nil {
		t.Fatalf("bcrypt verify failed: ok=%v err=%v", ok, err)
	}
	// The demo seed stores "argon2id$placeholder": must fail closed, not panic.
	if ok, err := VerifyPassword("argon2id$placeholder", "pw"); ok || err == nil {
		t.Fatal("placeholder hash must not verify")
	}
}

func TestTokens(t *testing.T) {
	tm := NewTokenManager([]byte(strings.Repeat("k", 32)), "test", time.Minute, time.Hour)
	uid, tid, mid := uuid.New(), uuid.New(), uuid.New()

	acc, err := tm.IssueAccess(uid, tid, mid)
	if err != nil {
		t.Fatal(err)
	}
	c, err := tm.Parse(acc.Token)
	if err != nil || c.Type != TokenAccess || *c.TenantID != tid || *c.MembershipID != mid {
		t.Fatalf("bad claims %+v err=%v", c, err)
	}
	if got, _ := c.UserID(); got != uid {
		t.Fatal("subject mismatch")
	}

	// Tampered signature
	if _, err := tm.Parse(acc.Token[:len(acc.Token)-2] + "xx"); err == nil {
		t.Fatal("tampered token accepted")
	}
	// Other issuer / secret
	other := NewTokenManager([]byte(strings.Repeat("z", 32)), "test", time.Minute, time.Hour)
	if _, err := other.Parse(acc.Token); err == nil {
		t.Fatal("token signed with another secret accepted")
	}
	// Expired
	expired := NewTokenManager([]byte(strings.Repeat("k", 32)), "test", -time.Minute, time.Hour)
	old, _ := expired.IssueUser(uid)
	if _, err := tm.Parse(old.Token); err == nil {
		t.Fatal("expired token accepted")
	}
}

func TestAPIKey(t *testing.T) {
	full, prefix, hash, err := NewAPIKey("live")
	if err != nil {
		t.Fatal(err)
	}
	got, err := SplitAPIKey(full)
	if err != nil || got != prefix {
		t.Fatalf("split: %q %v", got, err)
	}
	if !APIKeyMatches(full, hash) || APIKeyMatches(full+"x", hash) {
		t.Fatal("api key hash comparison wrong")
	}
	if _, err := SplitAPIKey("no-dot"); err == nil {
		t.Fatal("malformed key accepted")
	}
}
