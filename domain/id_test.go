package domain

import (
	"strings"
	"testing"
)

func TestIsUUID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		s    string
		want bool
	}{
		{name: "valid lowercase", s: "123e4567-e89b-12d3-a456-426614174000", want: true},
		{name: "valid uppercase", s: "123E4567-E89B-12D3-A456-426614174000", want: true},
		{name: "empty", s: "", want: false},
		{name: "too short", s: "123e4567-e89b-12d3-a456", want: false},
		{name: "too long", s: "123e4567-e89b-12d3-a456-4266141740000", want: false},
		{name: "missing hyphens", s: "123e4567e89b12d3a456426614174000", want: false},
		{name: "wrong hyphen positions", s: "123e456-7-e89b-12d3-a456-426614174000", want: false},
		{name: "non hex char", s: "123e4567-e89b-12d3-a456-42661417400g", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := IsUUID(tt.s); got != tt.want {
				t.Fatalf("❌ IsUUID(%q) = %v, want %v", tt.s, got, tt.want)
			}
		})
	}
}

func TestIsPeerID(t *testing.T) {
	t.Parallel()

	ed25519Like := strings.Repeat("1", 52)
	rsaLike := "Qm" + strings.Repeat("a", 44)

	tests := []struct {
		name string
		s    string
		want bool
	}{
		{name: "ed25519-like", s: ed25519Like, want: true},
		{name: "rsa-like", s: rsaLike, want: true},
		{name: "empty", s: "", want: false},
		{name: "too short", s: strings.Repeat("1", 45), want: false},
		{name: "too long", s: strings.Repeat("1", 106), want: false},
		{name: "bad prefix", s: "A" + strings.Repeat("1", 51), want: false},
		{name: "contains zero", s: "12D3KooW0" + strings.Repeat("1", 42), want: false},
		{name: "contains uppercase O", s: "12D3KooW" + "O" + strings.Repeat("1", 42), want: false},
		{name: "non base58 char", s: "12D3KooW" + strings.Repeat("$", 44), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := IsPeerID(tt.s); got != tt.want {
				t.Fatalf("❌ IsPeerID(%q) = %v, want %v", tt.s, got, tt.want)
			}
		})
	}
}
