package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/workflow"
)

func TestMCPUserRejectsMalformedCredentials(t *testing.T) {
	// A nil database ensures malformed credentials are rejected before querying.
	s := &Store{}
	for _, token := range []string{"", strings.Repeat("a", 64), "sc_mcp_" + strings.Repeat("a", 63), "sc_mcp_" + strings.Repeat("g", 64), "sc_mcp_" + strings.Repeat("a", 65)} {
		if _, err := s.MCPUser(context.Background(), token); !errors.Is(err, workflow.ErrLogin) {
			t.Errorf("MCPUser(%q) error = %v", token, err)
		}
	}
}

func TestRotateMCPTokenRejectsExpiredDeadline(t *testing.T) {
	s := &Store{}
	token, err := s.RotateMCPToken(context.Background(), "mentor", time.Now().Add(-time.Second))
	if token != "" || !errors.Is(err, mentor.ErrInvalid) {
		t.Fatalf("RotateMCPToken returned token=%q, error=%v", token, err)
	}
}
