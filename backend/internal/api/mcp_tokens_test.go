package api

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func TestMCPTokenRequiresEmptyBody(t *testing.T) {
	for _, body := range []string{"{}", " ", "x"} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		if err := emptyMCPTokenBody(r); !errors.Is(err, errBody) {
			t.Errorf("body %q error = %v", body, err)
		}
	}
	if err := emptyMCPTokenBody(httptest.NewRequest("POST", "/", nil)); err != nil {
		t.Fatalf("empty body rejected: %v", err)
	}
}

func TestMCPTokenActionsRejectTrainee(t *testing.T) {
	srv := &server{}
	u := mentor.User{Login: "trainee", Role: mentor.Trainee}
	for _, action := range []endpoint{srv.rotateMCPToken, srv.revokeMCPToken} {
		if err := action(httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil), u); !errors.Is(err, mentor.ErrForbidden) {
			t.Errorf("trainee action error = %v", err)
		}
	}
}
