package domain

import "testing"

func TestValidateAlias(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		alias   string
		wantErr bool
	}{
		{name: "valid", alias: "Alice", wantErr: false},
		{name: "minimal length", alias: "abcde", wantErr: false},
		{name: "empty", alias: "", wantErr: true},
		{name: "too short", alias: "abcd", wantErr: true},
		{name: "reserved prefix", alias: "ghost-alice", wantErr: true},
		{name: "reserved word without dash is allowed", alias: "ghost", wantErr: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := ValidateAlias(tt.alias)
			if (err != nil) != tt.wantErr {
				t.Fatalf("❌ ValidateAlias(%q) error = %v, wantErr %v", tt.alias, err, tt.wantErr)
			}
		})
	}
}
