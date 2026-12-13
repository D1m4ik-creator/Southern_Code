package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/golang-jwt/jwt/v5"
)

func TestCredentialValidation(t *testing.T) {
	a, b := strings.Repeat("12", 32), strings.Repeat("34", 32)
	for _, key := range []string{"", a, "abcd", strings.Repeat("xx", 32)} {
		if _, err := New(a, key); err == nil {
			t.Fatal("invalid configuration accepted")
		}
	}
	s, err := New(a, b)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Second)
	id := mentor.ID()
	pair, err := s.Issue("trainee", id, at, at.Add(RefreshTTL))
	if err != nil {
		t.Fatal(err)
	}
	claims, err := s.Access(pair.Access)
	if err != nil || claims.SessionID != id || claims.Subject != "trainee" {
		t.Fatal("invalid access")
	}
	if _, err := s.Refresh(pair.Access); err == nil {
		t.Fatal("accepted access in place of refresh")
	}
	if _, err := s.Access(pair.Refresh); err == nil {
		t.Fatal("accepted refresh in place of access")
	}
	for _, tc := range []string{"audience", "issuer", "missing exp", "algorithm", "expired"} {
		t.Run(tc, func(t *testing.T) {
			c := claims
			method := jwt.SigningMethodHS256
			switch tc {
			case "audience":
				c.Audience = jwt.ClaimStrings{refreshAudience}
			case "issuer":
				c.Issuer = "other"
			case "missing exp":
				c.ExpiresAt = nil
			case "algorithm":
				method = jwt.SigningMethodHS512
			case "expired":
				c.IssuedAt = jwt.NewNumericDate(at.Add(-time.Hour))
				c.ExpiresAt = jwt.NewNumericDate(at.Add(-time.Hour + AccessTTL))
			}
			raw, err := jwt.NewWithClaims(method, c).SignedString(s.access)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Access(raw); err == nil {
				t.Fatal("invalid signed JWT accepted")
			}
		})
	}
	near, err := s.Issue("trainee", id, at, at.Add(time.Minute))
	if err != nil || !near.AccessExpires.Equal(near.RefreshExpires) {
		t.Fatal("access outlives session")
	}
	if _, err := s.Issue("trainee", id, at, at); err == nil {
		t.Fatal("session revived after deadline")
	}
}
