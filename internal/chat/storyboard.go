package chat

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/jesse0michael/evoke/internal/comic"
)

// PictureMode is what a storyboard is cut for. Both modes share one prompt,
// one answer shape, and one parser; a comic asks for two things an image does
// not.
type PictureMode int

const (
	// PictureImage is a scene image per moment. Framing is left out — it
	// belongs to the composition the caller chose (a character file's ?PROMPT,
	// or a shot file named on /image), and a model inventing "close-up" every
	// turn would fight it — and so are words, which an image cannot letter.
	PictureImage PictureMode = iota
	// PictureComic is a lettered comic page. It asks for framing, because a
	// page of identical framings does not read as a comic, and for dialogue.
	PictureComic
)

// Look is what the subject is wearing and where they are, as booru tags. It is
// the running state a storyboard starts from and hands on: what the character
// files say at first, then whatever the story has changed it to.
type Look struct {
	Apparel     string `json:"apparel,omitempty"`
	Environment string `json:"environment,omitempty"`
}

// Picture is what the character's own files say the renderer will draw: the
// starting point every storyboard is grounded in.
type Picture struct {
	// Appearance is the composition's APPEARANCE. It is reference only: the
	// files keep supplying it, so a storyboard restates none of it.
	Appearance string
	// Look is the composition's APPAREL and ENVIRONMENT, defaults included.
	Look Look
}

// storyboardTurns is how many of the newest messages a storyboard reads. Only
// the last reply is drawn, but a reply is often dialogue alone ("I'd love
// that."), so the moment has to be read from the exchange around it.
const storyboardTurns = 4

// storyboardMaxTokens caps the answer. Four panels of tags and abridged lines
// fit well inside it; anything longer is a model narrating instead of
// answering.
const storyboardMaxTokens = 2048

// storyboardTemperature is deliberately far below a character's. The sampling
// that makes prose feel alive makes tags drift, and an aside is the one place
// the two can be set independently.
const storyboardTemperature = 0.3

// maxImages caps how many scene images one reply becomes. Each is a full
// generation, so the cap is what keeps a long reply from queuing a batch.
const maxImages = 3

// maxLineWords is the longest balloon ParseStoryboard letters. The storyboard
// is asked for 15; the slack keeps a near miss rather than dropping it, while
// a whole paragraph is still refused.
const maxLineWords = 20

// maxPanelLines is how many balloons one panel carries. More than two covers
// the art the panel exists to show.
const maxPanelLines = 2

// storyboardSystem builds the system prompt that replaces the character's for
// the storyboard. A roleplay prompt pulls the model toward answering in
// character, and the storyboard needs the opposite.
//
// It is grounded in what the character's files already draw. The appearance
// is there so the tags do not restate or contradict it. The apparel and
// environment are there as a starting point the answer must carry forward
// complete: a model that only reports what the last few turns mention draws a
// different outfit, or none, whenever the conversation stops describing it.
//
// It asks for an action phrase because tags describe how a character looks,
// and a composition that already carries the character's APPEARANCE turns tags
// alone into a portrait. The action is what the picture is for.
//
// The words are abridged from the reply, never written: a whole spoken
// paragraph does not fit a balloon, but a line the character never said must
// not either. ParseStoryboard enforces it; the instruction only makes it
// likely.
func storyboardSystem(mode PictureMode, appearance string, start Look) string {
	unit, cut := "moment", `Cut the LAST reply into moments, one image each. Usually the reply is a single moment; add a moment only when the action, the place, or the focus visibly changes, at most 3.`
	if mode == PictureComic {
		unit, cut = "panel", `Cut the LAST reply into 1 to 4 panels, the way a comic artist would. A panel is a beat: something happens, or something important is said. Favor the beats where someone does something - hands something over, leans in, stands up, opens or closes something - and the lines that matter most. Leave out filler and repetition. A panel can be pure action with no words.

The reader is "you" in the transcript. When a character does something to or toward you, draw it from your point of view: add "pov" to the shot, and show your hands when you use them.`
	}

	var b strings.Builder
	fmt.Fprintf(&b, "You storyboard the last reply of a roleplay transcript as images. You are not a character and never speak as one.\n\n")
	fmt.Fprintf(&b, "The renderer already draws the character like this. Start from it:\n- appearance: %s\n- apparel: %s\n- environment: %s\n\n",
		orNotSet(appearance), orNotSet(start.Apparel), orNotSet(start.Environment))
	fmt.Fprintf(&b, "%s\n\nFor each %s give:\n", cut, unit)
	if mode == PictureComic {
		b.WriteString(`- "shot": the camera framing as booru tags. Prefer framings that show the action and the place: "upper body", "cowboy shot", "full body", "wide shot", "from side", "from above". Use "close-up" only for a reaction, never for a panel with more than a few words. Vary the framing between panels.` + "\n")
	}
	b.WriteString(`- "action": what is happening, as one short plain phrase: who does what, to what. For example "she slides a manila folder across the desk toward you". Always give one, even for a quiet moment ("she watches you over her glasses").` + "\n")
	b.WriteString(`- "tags": comma-separated booru tags for what is visible: expression, pose, hands, the objects involved, light. Include the visual details the transcript implies for objects and surroundings. Weight the single most important detail like (detail:1.2). Leave out the appearance above - the renderer already draws it - unless the transcript changes it (hair let down, wet hair). No negation ("no shoes" draws shoes), no abstractions ("beautiful", "tense"), no subject count.`)
	if mode == PictureImage {
		b.WriteString(" No camera framing or shot type.")
	}
	b.WriteString("\n")
	b.WriteString(`- "apparel": the COMPLETE outfit in this ` + unit + `, as booru tags. Start from the apparel above and apply only what the transcript changes - something taken off, put on, or swapped. When nothing changed, repeat it unchanged. When it is not set, give only what the transcript states, or "".` + "\n")
	b.WriteString(`- "environment": the COMPLETE setting in this ` + unit + `, as booru tags, the same way: start from the environment above and apply only what the transcript changes.` + "\n")
	if mode == PictureComic {
		b.WriteString(`- "dialogue": at most 2 pieces of lettering, in reading order. Each is at most 15 words, ABRIDGED from the last reply: keep the words that carry the meaning, cut the rest, and mark a cut with "...". Use only the reply's own words in the reply's order - never add, change, or reorder a word. It must still read as natural speech, not as fragments. For example, from "I have to be honest with you, I never wanted any of this to happen to us." an abridged line is "I never wanted any of this to happen to us." "kind" is "speech" for spoken words, "thought" for inner thoughts, "caption" for a short piece of narration.` + "\n")
	}
	b.WriteString("\nReply with only JSON in this shape, with no preamble and no explanation:\n")
	if mode == PictureComic {
		b.WriteString(`{"panels":[{"shot":"...","action":"...","tags":"...","apparel":"...","environment":"...","dialogue":[{"speaker":"...","kind":"speech","text":"..."}]}]}`)
	} else {
		b.WriteString(`{"panels":[{"action":"...","tags":"...","apparel":"...","environment":"..."}]}`)
	}
	return b.String()
}

func orNotSet(s string) string {
	if s == "" {
		return "not set"
	}
	return s
}

// StoryboardRequest builds the aside that cuts the last reply into pictures,
// grounded in the character's appearance and the look the story has reached.
//
// Build it on the goroutine that owns the session — the returned request is a
// value with no reference back into the transcript, so the completion itself
// can run concurrently with the conversation.
func StoryboardRequest(sess *Session, mode PictureMode, appearance string, start Look) CompletionRequest {
	temp := storyboardTemperature
	// Thinking is switched off explicitly: a reasoning model can spend the whole
	// output budget on a chain of thought and return empty content, which for a
	// storyboard is a total loss.
	thinking := false
	// No seed, ever. mlx_lm.server only batches a request into the running
	// generation when it carries none (`args.seed is None` in _is_batchable), so
	// a seed here would make the aside queue behind the conversation instead of
	// decoding alongside it.
	return sess.Aside(storyboardSystem(mode, appearance, start), "Storyboard the last reply.", storyboardTurns, Sampling{
		Temperature:     &temp,
		MaxOutputTokens: storyboardMaxTokens,
		Thinking:        &thinking,
	})
}

// ParseStoryboard reads the pictures out of a model's answer and the look the
// story ends on.
//
// Neither backend can constrain the output — mlx_lm.server has no
// response_format and no grammar — so the JSON is found rather than trusted:
// whatever surrounds the outermost braces (a code fence, a preamble) is
// ignored. Pictures with nothing to draw are dropped and the count is capped
// for the mode.
//
// A picture whose apparel or environment came back empty keeps the look it
// started from, so a model that skips a field leaves the outfit as it was
// rather than erasing it. The look returned is the last picture's: the
// starting point for the next reply.
//
// Every lettered line must be the reply's own words in the reply's order, with
// any in between cut. A line that is not was written rather than abridged, and
// it is dropped instead of being put in the character's mouth. So is a line
// too long for a balloon, and any past a panel's maxPanelLines. An image mode
// answer carries no framing and no words, whatever the model returned.
func ParseStoryboard(text, reply string, mode PictureMode, start Look) ([]comic.Panel, Look, error) {
	from, to := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if from < 0 || to < from {
		return nil, start, fmt.Errorf("the storyboard is not JSON: %q", clip(text, 120))
	}
	var answer comic.Page
	if err := json.Unmarshal([]byte(text[from:to+1]), &answer); err != nil {
		return nil, start, fmt.Errorf("failed to parse the storyboard: %w", err)
	}

	limit := maxImages
	if mode == PictureComic {
		limit = comic.MaxPanels
	}
	source := words(reply)
	look := start
	panels := make([]comic.Panel, 0, len(answer.Panels))
	for _, p := range answer.Panels {
		p.Shot = foldSpace(p.Shot)
		p.Action = strings.Trim(foldSpace(p.Action), " .")
		p.Tags = foldSpace(p.Tags)
		if p.Tags == "" && p.Action == "" {
			continue
		}
		if apparel := strings.Trim(foldSpace(p.Apparel), " ,."); apparel != "" {
			look.Apparel = apparel
		}
		if environment := strings.Trim(foldSpace(p.Environment), " ,."); environment != "" {
			look.Environment = environment
		}
		p.Apparel, p.Environment = look.Apparel, look.Environment

		if mode == PictureImage {
			p.Shot, p.Dialogue = "", nil
		} else {
			p.Dialogue = abridged(p.Dialogue, source)
		}
		panels = append(panels, p)
		if len(panels) == limit {
			break
		}
	}
	if len(panels) == 0 {
		return nil, start, fmt.Errorf("the storyboard has no pictures")
	}
	return panels, look, nil
}

// abridged keeps the lines that are the reply's own words, short enough for a
// balloon, at most maxPanelLines of them.
func abridged(dialogue []comic.Line, source []string) []comic.Line {
	lines := make([]comic.Line, 0, len(dialogue))
	for _, l := range dialogue {
		l.Text = strings.Trim(foldSpace(l.Text), `"“”*`)
		said := words(l.Text)
		if len(said) == 0 || len(said) > maxLineWords || !inOrder(said, source) {
			continue
		}
		if !l.Kind.Valid() {
			l.Kind = comic.Speech
		}
		lines = append(lines, l)
		if len(lines) == maxPanelLines {
			break
		}
	}
	return lines
}

// words splits text into lowercase words, ignoring punctuation, the asterisks
// roleplay wraps actions in, and the typographic form of an apostrophe.
func words(s string) []string {
	s = strings.ToLower(strings.NewReplacer("‘", "'", "’", "'").Replace(s))
	return strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\''
	})
}

// inOrder reports whether every word of line appears in source in the same
// order, with any number of source words between them.
func inOrder(line, source []string) bool {
	i := 0
	for _, w := range source {
		if i < len(line) && w == line[i] {
			i++
		}
	}
	return i == len(line)
}

func foldSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// clip shortens s for an error message.
func clip(s string, n int) string {
	s = foldSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
