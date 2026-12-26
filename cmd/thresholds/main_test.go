package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestReplicateFlagValidation(t *testing.T) {
	tests := []struct {
		name      string
		paths     []string
		padded    bool
		extended  bool
		replicate bool
		want      string
	}{
		{"padded", []string{"a", "b"}, true, false, true, "-padded"},
		{"extended", []string{"a", "b"}, false, true, true, "-extended"},
		{"no files", nil, false, false, true, "at least two"},
		{"one file", []string{"a"}, false, false, true, "at least two"},
	}
	for _, tc := range tests {
		err := run(&bytes.Buffer{}, tc.paths, tc.padded, tc.extended, tc.replicate)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want substring %q", tc.name, err, tc.want)
		}
	}
}
