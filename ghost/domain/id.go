// Package domain contains the core validation rules of Ghost Messenger.
// It must not depend on libp2p, storage, or transport packages.
package domain

// IsUUID reports whether s is a valid UUID string in canonical form
// (8-4-4-4-12 hex digits).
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
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return false
		}
	}

	return true
}

// IsPeerID reports whether s looks like a libp2p peer ID in base58.
// Length: usually 52 chars for Ed25519 IDs, up to 105 for old RSA keys.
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
		if (r < '1' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
		// extra check for not allowed Base58 chars
		if r == '0' || r == 'O' || r == 'I' || r == 'l' {
			return false
		}
	}
	return true
}
