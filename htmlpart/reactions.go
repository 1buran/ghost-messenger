package htmlpart

import (
	"encoding/json"
	"html/template"
	"sort"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/types"
)

type reaction struct {
	Code  string
	Emoji string
	Hint  string
	Count int
}

type reactionRecord struct {
	From  string `json:"from"`
	Code  string `json:"code"`
	Emoji string `json:"emoji"`
}

// ReactionsHTML renders the floating reactions attached to one message. byFrom
// holds at most one reaction code per participant; the same code from several
// participants is shown once with a count.
func ReactionsHTML(byFrom map[types.GhostID]string) template.HTML {
	if len(byFrom) == 0 {
		return ""
	}

	records := make([]reactionRecord, 0, len(byFrom))
	reactions := make([]reaction, 0, len(byFrom))
	reactionIndex := make(map[string]int, len(byFrom))
	for from, code := range byFrom {
		palette, ok := domain.ReactionByCode(code)
		emoji, hint := palette.Emoji, palette.Hint
		if !ok {
			emoji, hint = domain.ReactionEmoji(code), code
		}

		records = append(records, reactionRecord{From: string(from), Code: code, Emoji: emoji})
		i, seen := reactionIndex[code]
		if !seen {
			i = len(reactions)
			reactionIndex[code] = i
			reactions = append(reactions, reaction{Code: code, Emoji: emoji, Hint: hint})
		}
		reactions[i].Count++
	}
	// The client parses records into a map, so their order is irrelevant.
	sort.Slice(reactions, func(i, j int) bool {
		if reactions[i].Count != reactions[j].Count {
			return reactions[i].Count > reactions[j].Count
		}
		return reactions[i].Code < reactions[j].Code
	})

	data, err := json.Marshal(records)
	if err != nil {
		return ""
	}

	return template.HTML(renderTemplate("reactions.html", map[string]any{ //nolint:gosec // the template escapes every field
		"Data":      string(data),
		"Reactions": reactions,
	}))
}
