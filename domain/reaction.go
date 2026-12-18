package domain

import (
	"fmt"
	"slices"
)

// Reaction is one entry of the fixed reaction palette. Code is the value sent
// on the wire and stored in history; Emoji is the fully-qualified Unicode
// sequence the client renders; Hint is the short human-readable hint used for
// tooltips and screen readers.
type Reaction struct {
	Code  string
	Emoji string
	Hint  string
}

// ReactionGroup is one picker group, in CLDR order.
type ReactionGroup struct {
	Name  string
	Items []Reaction
}

// ReactionGroups is the full reaction palette. It is derived from Unicode
// emoji-test.txt 18.0 (2026-04-30): the selected face-*, heart, hand,
// person-fantasy, sky & weather, event, money, tool and symbol subgroups,
// fully-qualified base sequences only (skin-tone variants are excluded).
// Shortcodes follow gemoji where available and otherwise are slugs of the
// Unicode name. Keep the table append-only: never rename or reuse a code.
// Links:
//   - https://unicode.org/Public/emoji/latest/emoji-test.txt
//   - https://gist.github.com/rxaviers/7360908
var ReactionGroups = []ReactionGroup{
	{Name: "Smiling", Items: []Reaction{
		{Code: "grinning", Emoji: "😀", Hint: "grinning face"},
		{Code: "smiley", Emoji: "😃", Hint: "grinning face with big eyes"},
		{Code: "smile", Emoji: "😄", Hint: "grinning face with smiling eyes"},
		{Code: "grin", Emoji: "😁", Hint: "beaming face with smiling eyes"},
		{Code: "laughing", Emoji: "😆", Hint: "grinning squinting face"},
		{Code: "sweat_smile", Emoji: "😅", Hint: "grinning face with sweat"},
		{Code: "rofl", Emoji: "🤣", Hint: "rolling on the floor laughing"},
		{Code: "joy", Emoji: "😂", Hint: "face with tears of joy"},
		{Code: "slightly_smiling_face", Emoji: "🙂", Hint: "slightly smiling face"},
		{Code: "upside_down_face", Emoji: "🙃", Hint: "upside-down face"},
		{Code: "melting_face", Emoji: "🫠", Hint: "melting face"},
		{Code: "cracking_face", Emoji: "🫫", Hint: "cracking face"},
		{Code: "wink", Emoji: "😉", Hint: "winking face"},
		{Code: "blush", Emoji: "😊", Hint: "smiling face with smiling eyes"},
		{Code: "innocent", Emoji: "😇", Hint: "smiling face with halo"},
	}},
	{Name: "Affection", Items: []Reaction{
		{Code: "smiling_face_with_three_hearts", Emoji: "🥰", Hint: "smiling face with hearts"},
		{Code: "heart_eyes", Emoji: "😍", Hint: "smiling face with heart-eyes"},
		{Code: "star_struck", Emoji: "🤩", Hint: "star-struck"},
		{Code: "kissing_heart", Emoji: "😘", Hint: "face blowing a kiss"},
		{Code: "kissing", Emoji: "😗", Hint: "kissing face"},
		{Code: "relaxed", Emoji: "☺️", Hint: "smiling face"},
		{Code: "kissing_closed_eyes", Emoji: "😚", Hint: "kissing face with closed eyes"},
		{Code: "kissing_smiling_eyes", Emoji: "😙", Hint: "kissing face with smiling eyes"},
		{Code: "smiling_face_with_tear", Emoji: "🥲", Hint: "smiling face with tear"},
	}},
	{Name: "Tongue", Items: []Reaction{
		{Code: "yum", Emoji: "😋", Hint: "face savoring food"},
		{Code: "stuck_out_tongue", Emoji: "😛", Hint: "face with tongue"},
		{Code: "stuck_out_tongue_winking_eye", Emoji: "😜", Hint: "winking face with tongue"},
		{Code: "zany_face", Emoji: "🤪", Hint: "zany face"},
		{Code: "stuck_out_tongue_closed_eyes", Emoji: "😝", Hint: "squinting face with tongue"},
		{Code: "money_mouth_face", Emoji: "🤑", Hint: "money-mouth face"},
	}},
	{Name: "Hand", Items: []Reaction{
		{Code: "hugs", Emoji: "🤗", Hint: "smiling face with open hands"},
		{Code: "hand_over_mouth", Emoji: "🤭", Hint: "face with hand over mouth"},
		{Code: "face_with_open_eyes_and_hand_over_mouth", Emoji: "🫢", Hint: "face with open eyes and hand over mouth"},
		{Code: "face_with_peeking_eye", Emoji: "🫣", Hint: "face with peeking eye"},
		{Code: "shushing_face", Emoji: "🤫", Hint: "shushing face"},
		{Code: "thinking", Emoji: "🤔", Hint: "thinking face"},
		{Code: "saluting_face", Emoji: "🫡", Hint: "saluting face"},
	}},
	{Name: "Neutral", Items: []Reaction{
		{Code: "zipper_mouth_face", Emoji: "🤐", Hint: "zipper-mouth face"},
		{Code: "raised_eyebrow", Emoji: "🤨", Hint: "face with raised eyebrow"},
		{Code: "neutral_face", Emoji: "😐", Hint: "neutral face"},
		{Code: "expressionless", Emoji: "😑", Hint: "expressionless face"},
		{Code: "no_mouth", Emoji: "😶", Hint: "face without mouth"},
		{Code: "dotted_line_face", Emoji: "🫥", Hint: "dotted line face"},
		{Code: "face_in_clouds", Emoji: "😶‍🌫️", Hint: "face in clouds"},
		{Code: "smirk", Emoji: "😏", Hint: "smirking face"},
		{Code: "unamused", Emoji: "😒", Hint: "unamused face"},
		{Code: "roll_eyes", Emoji: "🙄", Hint: "face with rolling eyes"},
		{Code: "grimacing", Emoji: "😬", Hint: "grimacing face"},
		{Code: "face_exhaling", Emoji: "😮‍💨", Hint: "face exhaling"},
		{Code: "lying_face", Emoji: "🤥", Hint: "lying face"},
		{Code: "shaking_face", Emoji: "🫨", Hint: "shaking face"},
		{Code: "head_shaking_horizontally", Emoji: "🙂‍↔️", Hint: "head shaking horizontally"},
		{Code: "head_shaking_vertically", Emoji: "🙂‍↕️", Hint: "head shaking vertically"},
	}},
	{Name: "Sleepy", Items: []Reaction{
		{Code: "relieved", Emoji: "😌", Hint: "relieved face"},
		{Code: "pensive", Emoji: "😔", Hint: "pensive face"},
		{Code: "sleepy", Emoji: "😪", Hint: "sleepy face"},
		{Code: "drooling_face", Emoji: "🤤", Hint: "drooling face"},
		{Code: "sleeping", Emoji: "😴", Hint: "sleeping face"},
		{Code: "face_with_bags_under_eyes", Emoji: "🫩", Hint: "face with bags under eyes"},
	}},
	{Name: "Unwell", Items: []Reaction{
		{Code: "mask", Emoji: "😷", Hint: "face with medical mask"},
		{Code: "face_with_thermometer", Emoji: "🤒", Hint: "face with thermometer"},
		{Code: "face_with_head_bandage", Emoji: "🤕", Hint: "face with head-bandage"},
		{Code: "nauseated_face", Emoji: "🤢", Hint: "nauseated face"},
		{Code: "vomiting_face", Emoji: "🤮", Hint: "face vomiting"},
		{Code: "sneezing_face", Emoji: "🤧", Hint: "sneezing face"},
		{Code: "hot_face", Emoji: "🥵", Hint: "hot face"},
		{Code: "cold_face", Emoji: "🥶", Hint: "cold face"},
		{Code: "woozy_face", Emoji: "🥴", Hint: "woozy face"},
		{Code: "dizzy_face", Emoji: "😵", Hint: "face with crossed-out eyes"},
		{Code: "face_with_spiral_eyes", Emoji: "😵‍💫", Hint: "face with spiral eyes"},
		{Code: "exploding_head", Emoji: "🤯", Hint: "exploding head"},
	}},
	{Name: "Hat", Items: []Reaction{
		{Code: "cowboy_hat_face", Emoji: "🤠", Hint: "cowboy hat face"},
		{Code: "partying_face", Emoji: "🥳", Hint: "partying face"},
		{Code: "disguised_face", Emoji: "🥸", Hint: "disguised face"},
	}},
	{Name: "Glasses", Items: []Reaction{
		{Code: "sunglasses", Emoji: "😎", Hint: "smiling face with sunglasses"},
		{Code: "nerd_face", Emoji: "🤓", Hint: "nerd face"},
		{Code: "monocle_face", Emoji: "🧐", Hint: "face with monocle"},
	}},
	{Name: "Concerned", Items: []Reaction{
		{Code: "confused", Emoji: "😕", Hint: "confused face"},
		{Code: "face_with_diagonal_mouth", Emoji: "🫤", Hint: "face with diagonal mouth"},
		{Code: "worried", Emoji: "😟", Hint: "worried face"},
		{Code: "slightly_frowning_face", Emoji: "🙁", Hint: "slightly frowning face"},
		{Code: "frowning_face", Emoji: "☹️", Hint: "frowning face"},
		{Code: "open_mouth", Emoji: "😮", Hint: "face with open mouth"},
		{Code: "hushed", Emoji: "😯", Hint: "hushed face"},
		{Code: "astonished", Emoji: "😲", Hint: "astonished face"},
		{Code: "flushed", Emoji: "😳", Hint: "flushed face"},
		{Code: "distorted_face", Emoji: "🫪", Hint: "distorted face"},
		{Code: "pleading_face", Emoji: "🥺", Hint: "pleading face"},
		{Code: "face_holding_back_tears", Emoji: "🥹", Hint: "face holding back tears"},
		{Code: "frowning", Emoji: "😦", Hint: "frowning face with open mouth"},
		{Code: "anguished", Emoji: "😧", Hint: "anguished face"},
		{Code: "fearful", Emoji: "😨", Hint: "fearful face"},
		{Code: "cold_sweat", Emoji: "😰", Hint: "anxious face with sweat"},
		{Code: "disappointed_relieved", Emoji: "😥", Hint: "sad but relieved face"},
		{Code: "cry", Emoji: "😢", Hint: "crying face"},
		{Code: "sob", Emoji: "😭", Hint: "loudly crying face"},
		{Code: "scream", Emoji: "😱", Hint: "face screaming in fear"},
		{Code: "confounded", Emoji: "😖", Hint: "confounded face"},
		{Code: "persevere", Emoji: "😣", Hint: "persevering face"},
		{Code: "disappointed", Emoji: "😞", Hint: "disappointed face"},
		{Code: "sweat", Emoji: "😓", Hint: "downcast face with sweat"},
		{Code: "weary", Emoji: "😩", Hint: "weary face"},
		{Code: "tired_face", Emoji: "😫", Hint: "tired face"},
		{Code: "yawning_face", Emoji: "🥱", Hint: "yawning face"},
	}},
	{Name: "Negative", Items: []Reaction{
		{Code: "triumph", Emoji: "😤", Hint: "face with steam from nose"},
		{Code: "rage", Emoji: "😡", Hint: "enraged face"},
		{Code: "angry", Emoji: "😠", Hint: "angry face"},
		{Code: "cursing_face", Emoji: "🤬", Hint: "face with symbols on mouth"},
		{Code: "smiling_imp", Emoji: "😈", Hint: "smiling face with horns"},
		{Code: "imp", Emoji: "👿", Hint: "angry face with horns"},
		{Code: "skull", Emoji: "💀", Hint: "skull"},
		{Code: "skull_and_crossbones", Emoji: "☠️", Hint: "skull and crossbones"},
	}},
	{Name: "Costume", Items: []Reaction{
		{Code: "poop", Emoji: "💩", Hint: "pile of poo"},
		{Code: "clown_face", Emoji: "🤡", Hint: "clown face"},
		{Code: "japanese_ogre", Emoji: "👹", Hint: "ogre"},
		{Code: "japanese_goblin", Emoji: "👺", Hint: "goblin"},
		{Code: "ghost", Emoji: "👻", Hint: "ghost"},
		{Code: "alien", Emoji: "👽", Hint: "alien"},
		{Code: "space_invader", Emoji: "👾", Hint: "alien monster"},
		{Code: "robot", Emoji: "🤖", Hint: "robot"},
	}},
	{Name: "Hearts", Items: []Reaction{
		{Code: "love_letter", Emoji: "💌", Hint: "love letter"},
		{Code: "cupid", Emoji: "💘", Hint: "heart with arrow"},
		{Code: "gift_heart", Emoji: "💝", Hint: "heart with ribbon"},
		{Code: "sparkling_heart", Emoji: "💖", Hint: "sparkling heart"},
		{Code: "heartpulse", Emoji: "💗", Hint: "growing heart"},
		{Code: "heartbeat", Emoji: "💓", Hint: "beating heart"},
		{Code: "revolving_hearts", Emoji: "💞", Hint: "revolving hearts"},
		{Code: "two_hearts", Emoji: "💕", Hint: "two hearts"},
		{Code: "heart_decoration", Emoji: "💟", Hint: "heart decoration"},
		{Code: "heavy_heart_exclamation", Emoji: "❣️", Hint: "heart exclamation"},
		{Code: "broken_heart", Emoji: "💔", Hint: "broken heart"},
		{Code: "heart_on_fire", Emoji: "❤️‍🔥", Hint: "heart on fire"},
		{Code: "mending_heart", Emoji: "❤️‍🩹", Hint: "mending heart"},
		{Code: "heart", Emoji: "❤️", Hint: "red heart"},
		{Code: "pink_heart", Emoji: "🩷", Hint: "pink heart"},
		{Code: "orange_heart", Emoji: "🧡", Hint: "orange heart"},
		{Code: "yellow_heart", Emoji: "💛", Hint: "yellow heart"},
		{Code: "green_heart", Emoji: "💚", Hint: "green heart"},
		{Code: "blue_heart", Emoji: "💙", Hint: "blue heart"},
		{Code: "light_blue_heart", Emoji: "🩵", Hint: "light blue heart"},
		{Code: "purple_heart", Emoji: "💜", Hint: "purple heart"},
		{Code: "brown_heart", Emoji: "🤎", Hint: "brown heart"},
		{Code: "black_heart", Emoji: "🖤", Hint: "black heart"},
		{Code: "grey_heart", Emoji: "🩶", Hint: "grey heart"},
		{Code: "white_heart", Emoji: "🤍", Hint: "white heart"},
	}},
	{Name: "Hands", Items: []Reaction{
		{Code: "wave", Emoji: "👋", Hint: "waving hand"},
		{Code: "ok_hand", Emoji: "👌", Hint: "ok hand"},
		{Code: "pinched_fingers", Emoji: "🤌", Hint: "pinched fingers"},
		{Code: "pinching_hand", Emoji: "🤏", Hint: "pinching hand"},
		{Code: "v", Emoji: "✌️", Hint: "victory hand"},
		{Code: "crossed_fingers", Emoji: "🤞", Hint: "crossed fingers"},
		{Code: "hand_with_index_finger_and_thumb_crossed", Emoji: "🫰", Hint: "hand with index finger and thumb crossed"},
		{Code: "love_you_gesture", Emoji: "🤟", Hint: "love-you gesture"},
		{Code: "metal", Emoji: "🤘", Hint: "sign of the horns"},
		{Code: "call_me_hand", Emoji: "🤙", Hint: "call me hand"},
		{Code: "middle_finger", Emoji: "🖕", Hint: "middle finger"},
		{Code: "index_pointing_at_the_viewer", Emoji: "🫵", Hint: "index pointing at the viewer"},
		{Code: "fist", Emoji: "✊", Hint: "raised fist"},
		{Code: "punch", Emoji: "👊", Hint: "oncoming fist"},
		{Code: "raised_hands", Emoji: "🙌", Hint: "raising hands"},
	}},
	{Name: "Fantasy", Items: []Reaction{
		{Code: "santa", Emoji: "🎅", Hint: "santa claus"},
		{Code: "vampire", Emoji: "🧛", Hint: "vampire"},
		{Code: "mage", Emoji: "🧙", Hint: "mage"},
	}},
	{Name: "Weather", Items: []Reaction{
		{Code: "last_quarter_moon_face", Emoji: "🌜", Hint: "last quarter moon face"},
		{Code: "full_moon_face", Emoji: "🌝", Hint: "full moon face"},
		{Code: "cloud", Emoji: "☁️", Hint: "cloud"},
		{Code: "cloud_with_lightning_and_rain", Emoji: "⛈️", Hint: "cloud with lightning and rain"},
		{Code: "sun_behind_cloud", Emoji: "⛅", Hint: "sun behind cloud"},
		{Code: "cloud_with_rain", Emoji: "🌧️", Hint: "cloud with rain"},
		{Code: "cloud_with_snow", Emoji: "🌨️", Hint: "cloud with snow"},
		{Code: "zap", Emoji: "⚡", Hint: "high voltage"},
		{Code: "snowflake", Emoji: "❄️", Hint: "snowflake"},
		{Code: "snowman", Emoji: "☃️", Hint: "snowman"},
		{Code: "fire", Emoji: "🔥", Hint: "fire"},
	}},
	{Name: "Event", Items: []Reaction{
		{Code: "tada", Emoji: "🎉", Hint: "party popper"},
		{Code: "sparkles", Emoji: "✨", Hint: "sparkles"},
		{Code: "rocket", Emoji: "🚀", Hint: "rocket"},
		{Code: "christmas_tree", Emoji: "🎄", Hint: "christmas tree"},
		{Code: "jack_o_lantern", Emoji: "🎃", Hint: "jack-o-lantern"},
	}},
	{Name: "Money", Items: []Reaction{
		{Code: "moneybag", Emoji: "💰", Hint: "money bag"},
		{Code: "dollar", Emoji: "💲", Hint: "heavy dollar sign"},
		{Code: "money_with_wings", Emoji: "💸", Hint: "money with wings"},
		{Code: "coin", Emoji: "🪙", Hint: "coin"},
		{Code: "currency_exchange", Emoji: "💱", Hint: "currency exchange"},
	}},
	{Name: "Tools", Items: []Reaction{
		{Code: "hammer", Emoji: "🔨", Hint: "hammer"},
		{Code: "axe", Emoji: "🪓", Hint: "axe"},
		{Code: "pick", Emoji: "⛏️", Hint: "pick"},
		{Code: "hammer_and_pick", Emoji: "⚒️", Hint: "hammer and pick"},
		{Code: "dagger", Emoji: "🗡️", Hint: "dagger"},
		{Code: "crossed_swords", Emoji: "⚔️", Hint: "crossed swords"},
		{Code: "shield", Emoji: "🛡️", Hint: "shield"},
		{Code: "wrench", Emoji: "🔧", Hint: "wrench"},
		{Code: "screwdriver", Emoji: "🪛", Hint: "screwdriver"},
		{Code: "gear", Emoji: "⚙️", Hint: "gear"},
		{Code: "link", Emoji: "🔗", Hint: "link"},
		{Code: "magnet", Emoji: "🧲", Hint: "magnet"},
		{Code: "shovel", Emoji: "🪏", Hint: "shovel"},
	}},
	{Name: "Marks", Items: []Reaction{
		{Code: "white_check_mark", Emoji: "✅", Hint: "check mark button"},
		{Code: "heavy_check_mark", Emoji: "✔️", Hint: "check mark"},
		{Code: "x", Emoji: "❌", Hint: "cross mark"},
	}},
}

// quickOnly holds quick-row entries that are not in the face or heart
// groups.
var quickOnly = []Reaction{
	{Code: "thumbsup", Emoji: "👍", Hint: "thumbs up"},
	{Code: "thumbsdown", Emoji: "👎", Hint: "thumbs down"},
	{Code: "handshake", Emoji: "🤝", Hint: "handshake"},
	{Code: "writing_hand", Emoji: "✍️", Hint: "writing hand"},
	{Code: "hundred", Emoji: "💯", Hint: "hundred points"},
}

// QuickPaletteGroups returns the groups offered when replacing a quick-row
// reaction: the quick-only entries first, then the face and heart groups.
func QuickPaletteGroups() []ReactionGroup {
	groups := make([]ReactionGroup, 0, len(ReactionGroups)+1)
	groups = append(groups, ReactionGroup{Name: "Common", Items: slices.Clone(quickOnly)})
	return append(groups, ReactionGroups...)
}

// QuickReactionSlots is the number of fixed slots in the quick reaction row.
const QuickReactionSlots = 8

var quickCodes = []string{
	"thumbsup",
	"thumbsdown",
	"handshake",
	"writing_hand",
	"heart",
	"heart_on_fire",
	"hundred",
	"rocket",
}

// QuickReactions is the default quick row used when no preference is stored.
var QuickReactions []Reaction

var reactionByCode map[string]Reaction

func init() {
	reactionByCode = make(map[string]Reaction)
	for _, group := range ReactionGroups {
		for _, reaction := range group.Items {
			reactionByCode[reaction.Code] = reaction
		}
	}
	for _, reaction := range quickOnly {
		reactionByCode[reaction.Code] = reaction
	}

	quick, err := QuickReactionsByCode(quickCodes)
	if err != nil {
		panic(err)
	}
	QuickReactions = quick
}

// DefaultQuickReactionCodes returns the codes of the default quick row.
func DefaultQuickReactionCodes() []string {
	return slices.Clone(quickCodes)
}

// QuickReactionsByCode resolves stored quick reaction codes to palette
// entries. It rejects a wrong number of codes, unknown codes and duplicates.
func QuickReactionsByCode(codes []string) ([]Reaction, error) {
	if len(codes) != QuickReactionSlots {
		return nil, fmt.Errorf("failed to resolve quick reactions: got %d codes, want %d", len(codes), QuickReactionSlots)
	}

	reactions := make([]Reaction, 0, len(codes))
	seen := make(map[string]struct{}, len(codes))
	for _, code := range codes {
		reaction, ok := reactionByCode[code]
		if !ok {
			return nil, fmt.Errorf("failed to resolve quick reaction %q: not in the palette", code)
		}
		if _, duplicate := seen[code]; duplicate {
			return nil, fmt.Errorf("failed to resolve quick reactions: %q is duplicated", code)
		}
		seen[code] = struct{}{}
		reactions = append(reactions, reaction)
	}
	return reactions, nil
}

// ReactionByCode returns the palette entry for code.
func ReactionByCode(code string) (Reaction, bool) {
	reaction, ok := reactionByCode[code]
	return reaction, ok
}

// IsReactionCode reports whether code belongs to the reaction palette.
func IsReactionCode(code string) bool {
	_, ok := reactionByCode[code]
	return ok
}

// ReactionEmoji returns the Unicode glyph for code, or :code: when the code is
// no longer in the palette (an old stored reaction).
func ReactionEmoji(code string) string {
	if reaction, ok := reactionByCode[code]; ok {
		return reaction.Emoji
	}
	return ":" + code + ":"
}
