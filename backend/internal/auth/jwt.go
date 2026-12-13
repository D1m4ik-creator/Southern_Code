// Package auth signs and verifies the two kinds of REST session credentials.
package auth

import (
	"bytes"
	"encoding/hex"
	"errors"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/workflow"
	"github.com/golang-jwt/jwt/v5"
)

const (
	AccessTTL       = 15 * time.Minute
	RefreshTTL      = 30 * 24 * time.Hour
	issuer          = "southern-code"
	accessAudience  = "southern-code:access"
	refreshAudience = "southern-code:refresh"
)

type Signer struct{ access, refresh []byte }

func New(accessHex, refreshHex string) (*Signer, error) {
	a, errA := hex.DecodeString(accessHex)
	r, errR := hex.DecodeString(refreshHex)
	if errA != nil || errR != nil || len(a) != 32 || len(r) != 32 || bytes.Equal(a, r) {
		return nil, errors.New("JWT_ACCESS_KEY and JWT_REFRESH_KEY must be distinct 32-byte hex secrets, run scripts/init.ps1")
	}
	return &Signer{access: a, refresh: r}, nil
}

type Claims struct {
	jwt.RegisteredClaims
	SessionID string `json:"sid"`
}

type Pair struct {
	Access, Refresh               string
	AccessExpires, RefreshExpires time.Time
}

func (s *Signer) Issue(login, id string, at, deadline time.Time) (Pair, error) {
	at = at.UTC().Truncate(time.Second)
	deadline = deadline.UTC().Truncate(time.Second)
	if !deadline.After(at) || deadline.After(at.Add(RefreshTTL)) {
		return Pair{}, workflow.ErrSession
	}
	accessDeadline := at.Add(AccessTTL)
	if deadline.Before(accessDeadline) {
		accessDeadline = deadline
	}
	sign := func(key []byte, audience string, expires time.Time) (string, error) {
		c := Claims{RegisteredClaims: jwt.RegisteredClaims{
			Issuer: issuer, Subject: login, Audience: jwt.ClaimStrings{audience},
			IssuedAt: jwt.NewNumericDate(at), ExpiresAt: jwt.NewNumericDate(expires), ID: mentor.ID(),
		}, SessionID: id}
		return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(key)
	}
	access, err := sign(s.access, accessAudience, accessDeadline)
	if err != nil {
		return Pair{}, err
	}
	refresh, err := sign(s.refresh, refreshAudience, deadline)
	if err != nil {
		return Pair{}, err
	}
	return Pair{Access: access, Refresh: refresh, AccessExpires: accessDeadline, RefreshExpires: deadline}, nil
}

func (s *Signer) Access(raw string) (Claims, error) {
	return verify(raw, s.access, accessAudience, AccessTTL)
}

func (s *Signer) Refresh(raw string) (Claims, error) {
	return verify(raw, s.refresh, refreshAudience, RefreshTTL)
}

func verify(raw string, key []byte, audience string, ttl time.Duration) (Claims, error) {
	if len(raw) == 0 || len(raw) > 2048 {
		return Claims{}, workflow.ErrSession
	}
	var c Claims
	token, err := jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return key, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(issuer), jwt.WithAudience(audience),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithStrictDecoding())
	if err != nil || !token.Valid || c.IssuedAt == nil || c.ExpiresAt == nil ||
		!c.ExpiresAt.After(c.IssuedAt.Time) || c.ExpiresAt.Sub(c.IssuedAt.Time) > ttl ||
		!mentor.ValidLogin(c.Subject) || len(c.SessionID) != 32 || len(c.ID) != 32 {
		return Claims{}, workflow.ErrSession
	}
	return c, nil
}
