package api

import (
	"errors"
	"testing"

	"golang.org/x/time/rate"
)

func TestModelConcurrencyLimit(t *testing.T) {
	srv := &server{
		aiLimit: rate.NewLimiter(rate.Inf, 4),
		aiSlots: make(chan struct{}, 2),
	}
	srv.Assistant.Model = new(diagramModel)
	first, err := srv.acquireModel()
	if err != nil {
		t.Fatal(err)
	}
	second, err := srv.acquireModel()
	if err != nil {
		t.Fatal(err)
	}
	defer second()
	if _, err := srv.acquireModel(); !errors.Is(err, errLimit) {
		t.Fatalf("want busy response, got %v", err)
	}
	first()
	next, err := srv.acquireModel()
	if err != nil {
		t.Fatal(err)
	}
	next()
}
