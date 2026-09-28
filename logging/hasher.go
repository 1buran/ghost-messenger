package logging

import (
	"hash/fnv"
	"slices"
	"strings"
)

// hashLogMessage returns the FNV hash of the given log message.
func hashLogMessage(msg string) uint64 {
	lower := strings.ToLower(msg)

	// Replace the symbols that could affect uniqueness. Consider these messages:
	//
	//	✕ Connect to Azazel: [/ip4/22.1.1.1/tcp/41231 /ip4/10.10.10.1/tcp/54781]
	//	✕ Connect to Azazel: [/ip4/10.10.10.1/tcp/54781 /ip4/22.1.1.1/tcp/41231]
	//
	// or their console variants:
	//
	//	✕ Connect to Azazel="[/ip4/22.1.1.1/tcp/41231 /ip4/10.10.10.1/tcp/54781]"
	//	✕ Connect to Azazel="[/ip4/10.10.10.1/tcp/54781 /ip4/22.1.1.1/tcp/41231]"
	//
	// Both pairs are the same message and must be throttled together, but split
	// into words they differ: one contains /ip4/10.10.10.1/tcp/54781 and not
	// /ip4/22.1.1.1/tcp/41231, the other one the opposite way. The hashes of the
	// whole messages would therefore differ. A simple way to neutralize that is to
	// replace the symbols that stick to the words with a space and to sort the
	// words before hashing.
	replacer := strings.NewReplacer("[", " ", "]", " ", "=", " ", "\"", " ")
	cleanMsg := replacer.Replace(lower)

	words := strings.Fields(cleanMsg)
	slices.Sort(words)
	h := fnv.New64a()
	for _, word := range words {
		_, _ = h.Write([]byte(word))
	}

	return h.Sum64()
}
