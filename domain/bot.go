package domain

import "strings"

// MaxBotCommands bounds the command menu of one bot. The manifest travels in
// one chat message, so an unbounded list would be a frame-size problem.
const MaxBotCommands = 100

// IsBotCommandName reports whether s is a bot command name: a leading slash
// followed by 1..63 non-whitespace bytes.
func IsBotCommandName(s string) bool {
	return len(s) >= 2 && len(s) <= 64 && s[0] == '/' && !strings.ContainsAny(s, " \t\n\r")
}
