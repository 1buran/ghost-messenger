package node

import (
	"bytes"
	"strings"
)

func IsUUID(s string) bool {
	if len(s) != 36 {
		return false
	}

	if s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return false
	}

	for i, r := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			continue
		}
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}

	return true
}

func IsRoomName(s string) bool {
	if len(s) < 15 || len(s) > 64 {
		return false
	}

	if strings.HasPrefix(s, "ghost-room-") && len(s) < 50 {
		return true
	}

	for _, r := range s[len("ghost-room-"):] {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_') {
			return false
		}
	}

	return false
}

func IsPeerID(s string) bool {
	// 1. Length: Usually Ed25519 PeerID in base58, this is 52 chars,
	// old RSA keys may longer (up to 105 chars).
	if len(s) < 46 || len(s) > 105 {
		return false
	}

	// 2. Prefix: usually keys begin from 12 or Qm (for old RSA)
	if s[0] != '1' && s[0] != 'Q' {
		return false
	}

	// 3. Content: only Base58 chars (0, O, I, l, +, / not allowed).
	for _, r := range s {
		if !((r >= '1' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
			return false
		}
		// extra check for not allowed Base58 chars
		if r == '0' || r == 'O' || r == 'I' || r == 'l' {
			return false
		}
	}
	return true
}

func IsBase64(s string) bool {
	length := len(s)

	// Max allowed size: 8 KB
	if length > 11000 {
		return false
	}

	// valid base64 with standard padding always has length that is a multiple of 4
	if length%4 != 0 {
		return false
	}

	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '+' || r == '/' || r == '=') {
			return false
		}
	}

	return true
}

func IsSpec(b []byte) bool {
	if len(b) < 15 || !bytes.HasPrefix(b, []byte("[COMMANDS]")) {
		return false
	}

	for line := range bytes.SplitSeq(b, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if bytes.Equal(line, []byte("")) || bytes.Equal(line, []byte("[COMMANDS]")) {
			continue
		}

		if !(bytes.HasPrefix(line, []byte("/")) && bytes.Contains(line, []byte(":"))) {
			return false
		}
	}

	return true
}
