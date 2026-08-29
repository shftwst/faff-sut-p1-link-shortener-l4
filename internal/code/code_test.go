package code

import (
	"regexp"
	"testing"
)

var shape = regexp.MustCompile(`^[0-9A-Za-z]{7}$`)

func TestNewMatchesShape(t *testing.T) {
	for i := 0; i < 1000; i++ {
		c, err := New()
		if err != nil {
			t.Fatalf("New() error: %v", err)
		}
		if !shape.MatchString(c) {
			t.Fatalf("code %q does not match ^[0-9A-Za-z]{7}$", c)
		}
	}
}

func TestNewIsRandom(t *testing.T) {
	seen := make(map[string]struct{})
	for i := 0; i < 1000; i++ {
		c, err := New()
		if err != nil {
			t.Fatalf("New() error: %v", err)
		}
		seen[c] = struct{}{}
	}
	// With 62^7 possible values, 1000 draws colliding would be extraordinary.
	if len(seen) < 999 {
		t.Fatalf("expected near-unique codes, got %d distinct of 1000", len(seen))
	}
}
