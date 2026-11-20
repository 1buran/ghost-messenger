package domain

import "testing"

func TestFileSize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		size int64
		want string
	}{
		{size: 0, want: "0 B"},
		{size: 999, want: "999 B"},
		{size: 1000, want: "1.00 KB"},
		{size: 1536, want: "1.54 KB"},
		{size: 2_500_000, want: "2.50 MB"},
		{size: 18_000_000_000, want: "18.00 GB"},
	}

	for _, tt := range tests {
		if got := FileSize(tt.size); got != tt.want {
			t.Errorf("❌ FileSize(%d) = %q, want %q", tt.size, got, tt.want)
		}
	}
}
