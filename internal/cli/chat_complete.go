package cli

import (
	"context"
	"strings"
)

// chatSlashCommands are the commands tab completes at the start of a line.
// /image and /comic carry a trailing space because inputs follow them.
var chatSlashCommands = []string{"/comic ", "/context", "/image ", "/reset", "/voice"}

// maxTagSuggestions caps how many tags are offered for one prefix; the input
// shows one at a time, so a longer list only costs cycling.
const maxTagSuggestions = 50

// chatSuggestions returns the completions for the chat input as it stands.
// Each is the whole line with its last word completed, because the input
// matches suggestions against everything typed so far.
//
// A slash command completes while it is the only word. After /image or
// /comic, the word being typed completes against tags, including the segment
// after a "+" in a multi-tag selector. A quoted literal or an empty word gets
// nothing: there is no tag to finish.
func chatSuggestions(value string, tags []string) []string {
	if !strings.HasPrefix(value, "/") {
		return nil
	}
	space := strings.LastIndex(value, " ")
	if space < 0 {
		var out []string
		for _, c := range chatSlashCommands {
			if strings.HasPrefix(c, value) {
				out = append(out, c)
			}
		}
		return out
	}
	if !isPictureCommand(value) {
		return nil
	}

	word := value[space+1:]
	if word == "" || strings.ContainsAny(word, `"'`) {
		return nil
	}
	head := value[:space+1]
	if plus := strings.LastIndex(word, "+"); plus >= 0 {
		head += word[:plus+1]
		word = word[plus+1:]
	}
	word = strings.ToLower(word)

	var out []string
	for _, t := range tags {
		if strings.HasPrefix(t, word) && t != word {
			out = append(out, head+t)
			if len(out) == maxTagSuggestions {
				break
			}
		}
	}
	return out
}

// indexedTags reads every tag in the index for completion. Completion is a
// convenience, so an index that cannot be opened completes nothing rather than
// failing the chat.
func indexedTags(ctx context.Context) []string {
	idx, err := openDefaultIndex()
	if err != nil {
		return nil
	}
	defer func() { _ = idx.Close() }()
	tags, err := idx.allTags(ctx, "")
	if err != nil {
		return nil
	}
	return tags
}
