package logging

import "testing"

func TestNewAcceptsValidCombinations(t *testing.T) {
	for _, format := range []string{"json", "text"} {
		if _, err := New("debug", format); err != nil {
			t.Fatalf("format %s: %v", format, err)
		}
	}
}

func TestNewRejectsUnknown(t *testing.T) {
	if _, err := New("trace", "json"); err == nil {
		t.Fatal("expected level error")
	}
	if _, err := New("info", "xml"); err == nil {
		t.Fatal("expected format error")
	}
}
