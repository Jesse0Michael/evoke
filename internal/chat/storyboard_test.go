package chat

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/jesse0michael/evoke/internal/comic"
)

// TestStoryboardRequest pins what a storyboard is grounded in and the sampling
// it runs under. Each sampling value is load-bearing: a seed would stop
// mlx_lm.server batching the aside into the running generation, and thinking
// left on lets a reasoning model spend the whole budget and return nothing.
func TestStoryboardRequest(t *testing.T) {
	tests := []struct {
		name         string
		mode         PictureMode
		appearance   string
		start        Look
		wantContains []string
		wantMissing  []string
	}{
		{
			name:       "an image is grounded in the files and asks for no framing or words",
			mode:       PictureImage,
			appearance: "blonde hair in bun, glasses",
			start:      Look{Apparel: "pencil skirt, silk blouse", Environment: "law office"},
			wantContains: []string{
				"- appearance: blonde hair in bun, glasses\n- apparel: pencil skirt, silk blouse\n- environment: law office",
				"one image each", "at most 3", `"apparel": the COMPLETE outfit in this moment`, "No camera framing",
			},
			wantMissing: []string{`"shot"`, `"dialogue"`},
		},
		{
			name: "a comic asks for framing and words, and an empty start reads as not set",
			mode: PictureComic,
			wantContains: []string{
				"- appearance: not set\n- apparel: not set\n- environment: not set",
				"1 to 4 panels", `"shot"`, `"dialogue"`, `"apparel": the COMPLETE outfit in this panel`,
			},
			wantMissing: []string{"No camera framing"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sess := NewSession(budgetPlan(4096, sys))
			sess.AddUser(u1)
			sess.AddAssistant(a1)

			req := StoryboardRequest(sess, tt.mode, tt.appearance, tt.start)

			require.Nil(t, req.Sampling.Seed)
			require.NotNil(t, req.Sampling.Thinking)
			require.False(t, *req.Sampling.Thinking)
			require.NotNil(t, req.Sampling.Temperature)
			require.Equal(t, storyboardTemperature, *req.Sampling.Temperature)
			require.Equal(t, storyboardMaxTokens, req.Sampling.MaxOutputTokens)
			require.Nil(t, req.Sampling.RepeatPenalty)
			// The character's own system prompt is replaced, not appended to.
			require.Equal(t, storyboardSystem(tt.mode, tt.appearance, tt.start), req.Messages[0].Content)
			require.NotContains(t, contents(req.Messages), sys)
			for _, s := range tt.wantContains {
				require.Contains(t, req.Messages[0].Content, s)
			}
			for _, s := range tt.wantMissing {
				require.NotContains(t, req.Messages[0].Content, s)
			}
		})
	}
}

func TestParseStoryboard(t *testing.T) {
	const reply = `*She leans on the railing as the wind picks up.* "You came." *A small smirk.* "I didn’t think you would. Not after what happened last night at the station."`
	start := Look{Apparel: "black hoodie", Environment: "rooftop, dusk"}
	tests := []struct {
		name      string
		text      string
		mode      PictureMode
		expected  []comic.Panel
		wantLook  Look
		wantError bool
	}{
		{
			name: "panels with abridged lines, in the look they started from",
			mode: PictureComic,
			text: `{"panels":[
				{"shot":"wide shot","action":"she leans on the railing","tags":"railing, wind","dialogue":[{"speaker":"Gem","kind":"caption","text":"She leans on the railing..."},{"speaker":"Gem","kind":"speech","text":"\"You came.\""}]},
				{"shot":"close-up","action":"she smirks","tags":"smirk","dialogue":[{"speaker":"Gem","kind":"speech","text":"I didn't think..."}]}
			]}`,
			expected: []comic.Panel{
				{Shot: "wide shot", Action: "she leans on the railing", Tags: "railing, wind", Apparel: "black hoodie", Environment: "rooftop, dusk", Dialogue: []comic.Line{
					{Speaker: "Gem", Kind: comic.Caption, Text: "She leans on the railing..."},
					{Speaker: "Gem", Kind: comic.Speech, Text: "You came."},
				}},
				{Shot: "close-up", Action: "she smirks", Tags: "smirk", Apparel: "black hoodie", Environment: "rooftop, dusk", Dialogue: []comic.Line{
					{Speaker: "Gem", Kind: comic.Speech, Text: "I didn't think..."},
				}},
			},
			wantLook: start,
		},
		{
			name: "a change carries forward to the pictures after it and to the next reply",
			mode: PictureImage,
			text: `{"panels":[
				{"action":"she pulls the hood up","tags":"wind","apparel":" black hoodie, hood up, ","environment":""},
				{"action":"she turns to you","tags":"smirk","apparel":"","environment":"rooftop, night."}
			]}`,
			expected: []comic.Panel{
				{Action: "she pulls the hood up", Tags: "wind", Apparel: "black hoodie, hood up", Environment: "rooftop, dusk"},
				{Action: "she turns to you", Tags: "smirk", Apparel: "black hoodie, hood up", Environment: "rooftop, night"},
			},
			wantLook: Look{Apparel: "black hoodie, hood up", Environment: "rooftop, night"},
		},
		{
			name: "an image carries no framing or words, whatever came back",
			mode: PictureImage,
			text: `{"panels":[{"shot":"close-up","action":"she smirks","tags":"smirk","dialogue":[{"kind":"speech","text":"You came."}]}]}`,
			expected: []comic.Panel{
				{Action: "she smirks", Tags: "smirk", Apparel: "black hoodie", Environment: "rooftop, dusk"},
			},
			wantLook: start,
		},
		{
			name:     "a fence and a preamble around the JSON are ignored",
			mode:     PictureComic,
			text:     "Here you go:\n```json\n{\"panels\":[{\"shot\":\"upper body\",\"tags\":\"smirk\"}]}\n```",
			expected: []comic.Panel{{Shot: "upper body", Tags: "smirk", Apparel: "black hoodie", Environment: "rooftop, dusk", Dialogue: []comic.Line{}}},
			wantLook: start,
		},
		{
			name: "a reordered or reworded line is written, not abridged",
			mode: PictureComic,
			text: `{"panels":[{"shot":"close-up","tags":"smirk","dialogue":[{"kind":"speech","text":"Smirk, you came."},{"kind":"speech","text":"I thought you would."}]}]}`,
			expected: []comic.Panel{
				{Shot: "close-up", Tags: "smirk", Apparel: "black hoodie", Environment: "rooftop, dusk", Dialogue: []comic.Line{}},
			},
			wantLook: start,
		},
		{
			name: "a line too long for a balloon is dropped",
			mode: PictureComic,
			text: `{"panels":[{"shot":"wide shot","tags":"rooftop","dialogue":[{"kind":"caption","text":"She leans on the railing as the wind picks up. You came. A small smirk. I didn't think you would. Not after what happened last night."}]}]}`,
			expected: []comic.Panel{
				{Shot: "wide shot", Tags: "rooftop", Apparel: "black hoodie", Environment: "rooftop, dusk", Dialogue: []comic.Line{}},
			},
			wantLook: start,
		},
		{
			name: "a panel letters at most two lines, and an unknown kind is speech",
			mode: PictureComic,
			text: `{"panels":[{"shot":"close-up","tags":"smirk","dialogue":[{"kind":"shout","text":"You came."},{"kind":"speech","text":"A small smirk."},{"kind":"speech","text":"I didn't think you would."}]}]}`,
			expected: []comic.Panel{
				{Shot: "close-up", Tags: "smirk", Apparel: "black hoodie", Environment: "rooftop, dusk", Dialogue: []comic.Line{{Kind: comic.Speech, Text: "You came."}, {Kind: comic.Speech, Text: "A small smirk."}}},
			},
			wantLook: start,
		},
		{
			name: "pictures with nothing to draw are dropped, and an image reply is capped at three",
			mode: PictureImage,
			text: `{"panels":[{"tags":""},{"tags":"1"},{"tags":"2"},{"tags":"3"},{"tags":"4"}]}`,
			expected: []comic.Panel{
				{Tags: "1", Apparel: "black hoodie", Environment: "rooftop, dusk"},
				{Tags: "2", Apparel: "black hoodie", Environment: "rooftop, dusk"},
				{Tags: "3", Apparel: "black hoodie", Environment: "rooftop, dusk"},
			},
			wantLook: start,
		},
		{
			name: "a comic page is capped at four",
			mode: PictureComic,
			text: `{"panels":[{"tags":"1"},{"tags":"2"},{"tags":"3"},{"tags":"4"},{"tags":"5"}]}`,
			expected: []comic.Panel{
				{Tags: "1", Apparel: "black hoodie", Environment: "rooftop, dusk", Dialogue: []comic.Line{}},
				{Tags: "2", Apparel: "black hoodie", Environment: "rooftop, dusk", Dialogue: []comic.Line{}},
				{Tags: "3", Apparel: "black hoodie", Environment: "rooftop, dusk", Dialogue: []comic.Line{}},
				{Tags: "4", Apparel: "black hoodie", Environment: "rooftop, dusk", Dialogue: []comic.Line{}},
			},
			wantLook: start,
		},
		{
			name:      "prose is not a storyboard",
			mode:      PictureImage,
			text:      "She smiles at you from the rooftop.",
			wantLook:  start,
			wantError: true,
		},
		{
			name:      "no pictures",
			mode:      PictureComic,
			text:      `{"panels":[]}`,
			wantLook:  start,
			wantError: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			panels, look, err := ParseStoryboard(tt.text, reply, tt.mode, start)

			require.Equal(t, tt.expected, panels)
			require.Equal(t, tt.wantLook, look)
			require.Equal(t, tt.wantError, err != nil)
		})
	}
}
