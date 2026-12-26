package main

import (
	"strings"
	"testing"
)

func TestGetVersion(t *testing.T) {
	original := version
	t.Cleanup(func() { version = original })

	for injected, want := range map[string]string{
		"v1.2.3":         "1.2.3",
		"1.2.3":          "1.2.3",
		"v1.2.3-4-gabcd": "1.2.3-4-gabcd",
	} {
		version = injected
		if got := getVersion(); got != want {
			t.Errorf("getVersion() with %q = %q, want %q", injected, got, want)
		}
	}

	// The embedded version depends on the toolchain and the checkout, so check
	// only the properties that always hold.
	version = ""
	if got := getVersion(); got == "" || strings.HasPrefix(got, "v") {
		t.Errorf("getVersion() without an injected version = %q", got)
	}
}
