package domain

import (
	"strings"
	"testing"
)

func TestIsBase64(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		s    string
		want bool
	}{
		{name: "valid padded", s: "aGVsbG8=", want: true},
		{name: "valid unpadded content with padding char", s: "QUJDRA==", want: true},
		{name: "empty", s: "", want: false},
		{name: "length not multiple of four", s: "abc", want: false},
		{name: "invalid char", s: "aGVsbG8!", want: false},
		{name: "too large", s: strings.Repeat("A", 11004), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := IsBase64(tt.s); got != tt.want {
				t.Fatalf("❌ IsBase64(%q) = %v, want %v", tt.s, got, tt.want)
			}
		})
	}
}

func TestIsSpec(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		b    []byte
		want bool
	}{
		{name: "valid spec", b: []byte("[COMMANDS]\n/help: list commands\n/stop: stop"), want: true},
		{name: "valid single command", b: []byte("[COMMANDS]\n/help: list"), want: true},
		{name: "empty", b: nil, want: false},
		{name: "missing header", b: []byte("/help: list commands"), want: false},
		{name: "line without colon", b: []byte("[COMMANDS]\n/help list"), want: false},
		{name: "line without slash", b: []byte("[COMMANDS]\nhelp: list"), want: false},
		{name: "blank lines ignored", b: []byte("[COMMANDS]\n\n/help: list\n\n"), want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := IsSpec(tt.b); got != tt.want {
				t.Fatalf("❌ IsSpec(%q) = %v, want %v", tt.b, got, tt.want)
			}
		})
	}
}
