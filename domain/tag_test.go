package domain

import (
	"strings"
	"testing"
)

func TestNormalizeTag(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "valid", raw: "Gym", want: "Gym"},
		{name: "trimmed", raw: "  Gram  ", want: "Gram"},
		{name: "html stripped", raw: "<b>Gym</b>", want: "Gym"},
		{name: "html attributes stripped", raw: `<span class="x">Gym</span>`, want: "Gym"},
		{name: "script stripped", raw: "<script>alert(1)</script>Gym", want: "Gym"},
		{name: "html only", raw: "<b> </b>", wantErr: true},
		{name: "empty", raw: "", wantErr: true},
		{name: "whitespace only", raw: "   ", wantErr: true},
		{name: "max length", raw: strings.Repeat("a", tagMaxLength), want: strings.Repeat("a", tagMaxLength)},
		{name: "html does not count toward length", raw: "<b>" + strings.Repeat("a", tagMaxLength) + "</b>", want: strings.Repeat("a", tagMaxLength)},
		{name: "unicode max length", raw: strings.Repeat("я", tagMaxLength), want: strings.Repeat("я", tagMaxLength)},
		{name: "too long", raw: strings.Repeat("a", tagMaxLength+1), wantErr: true},
		{name: "control character", raw: "a\nb", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := NormalizeTag(tt.raw)
			if (err != nil) != tt.wantErr {
				t.Fatalf("❌ NormalizeTag(%q) error = %v, wantErr %v", tt.raw, err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("❌ NormalizeTag(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}
