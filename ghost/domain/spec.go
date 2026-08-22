package domain

import "bytes"

// IsBase64 reports whether s is a base64 string with standard padding and
// a length of at most 11 000 bytes (8 KiB decoded).
func IsBase64(s string) bool {
	length := len(s)

	// Max allowed size: 8 KB
	if length > 11000 {
		return false
	}

	// valid base64 with standard padding always has length that is a multiple of 4
	if length == 0 || length%4 != 0 {
		return false
	}

	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') &&
			(r < '0' || r > '9') && r != '+' && r != '/' && r != '=' {
			return false
		}
	}

	return true
}

// IsSpec reports whether b is a valid bot command manifest: it starts with
// "[COMMANDS]" and every non-empty line is a "/cmd: description" pair.
func IsSpec(b []byte) bool {
	if len(b) < 15 || !bytes.HasPrefix(b, []byte("[COMMANDS]")) {
		return false
	}

	for line := range bytes.SplitSeq(b, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if bytes.Equal(line, []byte("")) || bytes.Equal(line, []byte("[COMMANDS]")) {
			continue
		}

		if !bytes.HasPrefix(line, []byte("/")) || !bytes.Contains(line, []byte(":")) {
			return false
		}
	}

	return true
}
