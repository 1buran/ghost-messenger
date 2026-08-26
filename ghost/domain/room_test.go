package domain

import "testing"

func TestIsRoomName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		s    string
		want bool
	}{
		{name: "minimal valid", s: "ghost-room-abcd", want: true},
		{name: "bot room", s: "ghost-room-bot-Echo", want: true},
		{name: "underscore allowed", s: "ghost-room-my_room_1", want: true},
		{name: "digits allowed", s: "ghost-room-1234567890", want: true},
		{name: "empty", s: "", want: false},
		{name: "too short", s: "ghost-room-abc", want: false},
		{name: "too long", s: "ghost-room-" + "a" + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", want: false},
		{name: "missing prefix", s: "aaaaaaaaaaaaaaa", want: false},
		{name: "uppercase after prefix", s: "ghost-room-ABCD", want: true},
		{name: "space after prefix", s: "ghost-room-ab d", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := IsRoomName(tt.s); got != tt.want {
				t.Fatalf("❌ IsRoomName(%q) = %v, want %v", tt.s, got, tt.want)
			}
		})
	}
}
