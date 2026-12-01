package cli

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/jesse0michael/evoke/internal/chat"
	"github.com/jesse0michael/evoke/internal/comic"
)

// TestChatPictures covers the /image and /comic setting: what a command line
// does to it, what the header reports, and the command line a picture
// composes.
func TestChatPictures(t *testing.T) {
	tests := []struct {
		name       string
		lines      []string // command lines, applied in order
		wantStatus string   // reported by the last line applied
		wantFire   bool     // the last line should draw the reply on screen
		wantLabels string
		wantMode   chat.PictureMode
		wantImage  []string // the inputs stored for /image
		wantComic  []string // the inputs stored for /comic
		wantBase   []string
	}{
		{
			name:       "off until set",
			wantLabels: "/image · /comic",
			wantBase:   []string{"image", "gem.evoke"},
		},
		{
			name:       "a bare command is off: there are no inputs left",
			lines:      []string{"/image"},
			wantStatus: "image generation off",
			wantLabels: "/image · /comic",
			wantBase:   []string{"image", "gem.evoke"},
		},
		{
			name:       "the inputs come first on the command line, then the chat's files",
			lines:      []string{"/image ill mf"},
			wantStatus: "image generation on: ill mf",
			wantFire:   true,
			wantLabels: "/image - ill mf · /comic",
			wantImage:  []string{"ill", "mf"},
			wantBase:   []string{"image", "ill", "mf", "gem.evoke"},
		},
		{
			name:       "a quoted input survives as one argument",
			lines:      []string{`/comic ill "solo, 1girl"`},
			wantStatus: "comic generation on: ill solo, 1girl",
			wantFire:   true,
			wantLabels: "/image · /comic - ill solo, 1girl",
			wantMode:   chat.PictureComic,
			wantComic:  []string{"ill", "solo, 1girl"},
			wantBase:   []string{"image", "ill", "solo, 1girl", "gem.evoke"},
		},
		{
			name:       "clearing the inputs turns it off",
			lines:      []string{"/comic ill", "/comic"},
			wantStatus: "comic generation off",
			wantLabels: "/image · /comic",
			wantMode:   chat.PictureComic,
			wantBase:   []string{"image", "gem.evoke"},
		},
		{
			name:       "new inputs replace the old ones rather than adding to them",
			lines:      []string{"/image ill mf", "/image sdxl"},
			wantStatus: "image generation on: sdxl",
			wantFire:   true,
			wantLabels: "/image - sdxl · /comic",
			wantImage:  []string{"sdxl"},
			wantBase:   []string{"image", "sdxl", "gem.evoke"},
		},
		{
			name:       "re-issuing the same inputs fires again",
			lines:      []string{"/image ill", "/image ill"},
			wantStatus: "image generation on: ill",
			wantFire:   true,
			wantLabels: "/image - ill · /comic",
			wantImage:  []string{"ill"},
			wantBase:   []string{"image", "ill", "gem.evoke"},
		},
		{
			name:       "turning comic on turns image off",
			lines:      []string{"/image mf", "/comic ill"},
			wantStatus: "comic generation on: ill · image generation off",
			wantFire:   true,
			wantLabels: "/image · /comic - ill",
			wantMode:   chat.PictureComic,
			wantComic:  []string{"ill"},
			wantBase:   []string{"image", "ill", "gem.evoke"},
		},
		{
			name:       "turning image on turns comic off",
			lines:      []string{"/comic ill", "/image mf"},
			wantStatus: "image generation on: mf · comic generation off",
			wantFire:   true,
			wantLabels: "/image - mf · /comic",
			wantImage:  []string{"mf"},
			wantBase:   []string{"image", "mf", "gem.evoke"},
		},
		{
			name:       "clearing the mode that is off leaves the other alone",
			lines:      []string{"/comic ill", "/image"},
			wantStatus: "image generation off",
			wantLabels: "/image · /comic - ill",
			wantMode:   chat.PictureComic,
			wantComic:  []string{"ill"},
			wantBase:   []string{"image", "ill", "gem.evoke"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A literal prompt input merges with no file behind it, so its empty
			// source must not reach the argument list.
			plan := &chat.Plan{Sources: []string{"gem.evoke", ""}}
			sess := chat.NewSession(testChatPlan())
			pics := newChatPictures(plan, sess)

			var status string
			var fire bool
			for _, line := range tt.lines {
				status, fire = pics.set(line, sess)
			}

			require.Equal(t, tt.wantStatus, status)
			require.Equal(t, tt.wantFire, fire)
			require.Equal(t, tt.wantLabels, pics.labels(chatStyle{}))
			require.Equal(t, tt.wantMode, pics.mode)
			require.Equal(t, tt.wantBase, pics.baseArgs())
			// The setting is handed to the session on every change, so quitting
			// right after one still stores it.
			require.Equal(t, tt.wantImage, sess.ImageInputs())
			require.Equal(t, tt.wantComic, sess.ComicInputs())
		})
	}
}

// TestChatPicturesResumes covers the round trip: a setting and a look made in
// one session are what the next one opens with, and --new opens off.
func TestChatPicturesResumes(t *testing.T) {
	tests := []struct {
		name     string
		line     string
		resume   bool
		wantMode chat.PictureMode
		wantArgs []string
		wantLook bool
	}{
		{name: "resuming restores an image setting", line: "/image ill mf", resume: true, wantArgs: []string{"ill", "mf"}, wantLook: true},
		{name: "resuming restores a comic setting", line: "/comic ill", resume: true, wantMode: chat.PictureComic, wantArgs: []string{"ill"}, wantLook: true},
		{name: "--new opens off, from the character's files", line: "/comic ill", resume: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := testChatPlan()
			path := filepath.Join(t.TempDir(), chat.MemoryKey([]string{"gem"}))

			first := chat.NewSession(plan)
			require.NoError(t, first.Remember(path, []string{"gem"}, true))
			pics := newChatPictures(plan, first)
			_, _ = pics.set(tt.line, first)
			first.SetLook(chat.Look{Apparel: "test-apparel"})
			require.NoError(t, first.Save())

			next := chat.NewSession(plan)
			require.NoError(t, next.Remember(path, []string{"gem"}, tt.resume))
			resumed := newChatPictures(plan, next)

			require.Equal(t, tt.wantMode, resumed.mode)
			require.Equal(t, tt.wantArgs, resumed.args)
			_, hasLook := next.Look()
			require.Equal(t, tt.wantLook, hasLook)
		})
	}
}

// TestChatPicturesStoryboard covers one storyboard against a backend: what it
// is grounded in, the look it hands on, and the fallback when the answer is
// unusable.
func TestChatPicturesStoryboard(t *testing.T) {
	const reply = `*She hangs her coat by the door.* "You came."`
	files := chat.Look{Apparel: "test-coat, test-boots", Environment: "test-office"}
	tests := []struct {
		name        string
		mode        chat.PictureMode
		stored      *chat.Look // the look the story had already reached
		answer      string
		wantStart   chat.Look
		wantMoments []comic.Panel
		wantLook    chat.Look
		wantFallbk  bool
		wantError   bool
	}{
		{
			name:        "the first storyboard starts from the character's files",
			mode:        chat.PictureImage,
			answer:      `{"panels":[{"action":"she hangs her coat by the door","tags":"doorway","apparel":"test-boots","environment":""}]}`,
			wantStart:   files,
			wantMoments: []comic.Panel{{Action: "she hangs her coat by the door", Tags: "doorway", Apparel: "test-boots", Environment: "test-office"}},
			wantLook:    chat.Look{Apparel: "test-boots", Environment: "test-office"},
		},
		{
			name:        "a later storyboard starts from where the story got to",
			mode:        chat.PictureComic,
			stored:      &chat.Look{Apparel: "test-dress", Environment: "test-office"},
			answer:      `{"panels":[{"shot":"upper body","action":"she smiles","tags":"smile","dialogue":[{"kind":"speech","text":"You came."}]}]}`,
			wantStart:   chat.Look{Apparel: "test-dress", Environment: "test-office"},
			wantMoments: []comic.Panel{{Shot: "upper body", Action: "she smiles", Tags: "smile", Apparel: "test-dress", Environment: "test-office", Dialogue: []comic.Line{{Kind: comic.Speech, Text: "You came."}}}},
			wantLook:    chat.Look{Apparel: "test-dress", Environment: "test-office"},
		},
		{
			name:        "an unusable image storyboard draws the reply in the look it started from",
			mode:        chat.PictureImage,
			answer:      "She hangs her coat.",
			wantStart:   files,
			wantMoments: []comic.Panel{{Tags: reply, Apparel: "test-coat, test-boots", Environment: "test-office"}},
			wantLook:    files,
			wantFallbk:  true,
		},
		{
			name:      "an unusable comic storyboard draws nothing",
			mode:      chat.PictureComic,
			answer:    "She hangs her coat.",
			wantStart: files,
			wantLook:  files,
			wantError: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := testChatPlan()
			sess := chat.NewSession(plan)
			sess.AddUser("hello")
			sess.AddAssistant(reply)
			if tt.stored != nil {
				sess.SetLook(*tt.stored)
			}
			pics := chatPictures{picture: chat.Picture{Appearance: "test-appearance", Look: files}, mode: tt.mode, args: []string{"ill"}}
			fb := &fakeBackend{replies: []string{tt.answer}}

			req, start := pics.request(sess)
			sb := pics.storyboard(t.Context(), fb, req, reply, start)

			require.Equal(t, tt.wantStart, start)
			require.Contains(t, req.Messages[0].Content, "appearance: test-appearance")
			require.Contains(t, req.Messages[0].Content, "apparel: "+tt.wantStart.Apparel)
			require.Equal(t, tt.wantMoments, sb.moments)
			require.Equal(t, tt.wantLook, sb.look)
			require.Equal(t, tt.wantFallbk, sb.fallback != "")
			require.Equal(t, tt.wantError, sb.err != nil)
		})
	}
}

func TestStoryboardLines(t *testing.T) {
	files := chat.Look{Apparel: "test-coat", Environment: "test-office"}
	image := chatPictures{picture: chat.Picture{Look: files}, mode: chat.PictureImage}
	comicMode := chatPictures{picture: chat.Picture{Look: files}, mode: chat.PictureComic}
	tests := []struct {
		name     string
		sb       storyboard
		expected []string
	}{
		{
			name:     "a single scene reads unnumbered, and an unchanged look is not repeated",
			sb:       storyboard{pictures: image, moments: []comic.Panel{{Action: "she sits", Tags: "couch", Apparel: "test-coat", Environment: "test-office"}}},
			expected: []string{"scene: she sits, couch"},
		},
		{
			name: "several scenes are numbered, and a look the story changed is shown",
			sb: storyboard{pictures: image, moments: []comic.Panel{
				{Action: "she stands", Tags: "doorway", Apparel: "test-dress", Environment: "test-office"},
				{Action: "she sits", Tags: "couch", Apparel: "test-dress", Environment: "test-hallway"},
			}},
			expected: []string{"scene 1/2: she stands, doorway · apparel: test-dress", "scene 2/2: she sits, couch · apparel: test-dress · environment: test-hallway"},
		},
		{
			name:     "a fallback says why the reply was used",
			sb:       storyboard{pictures: image, fallback: "(test-error) using the reply: ", moments: []comic.Panel{{Tags: "She smiles at you.", Apparel: "test-coat", Environment: "test-office"}}},
			expected: []string{"scene: (test-error) using the reply: She smiles at you."},
		},
		{
			name:     "panels carry their framing and lettering",
			sb:       storyboard{pictures: comicMode, moments: []comic.Panel{{Shot: "close-up", Action: "she smiles", Apparel: "test-coat", Environment: "test-office", Dialogue: []comic.Line{{Kind: comic.Speech, Text: "You came."}}}}},
			expected: []string{`panel 1: close-up, she smiles · speech "You came."`},
		},
		{
			name:     "a failed storyboard is one error line",
			sb:       storyboard{pictures: comicMode, err: errors.New("test-error")},
			expected: []string{"comic: test-error"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.expected, tt.sb.lines(chatStyle{}))
		})
	}
}

func TestPictureDocument(t *testing.T) {
	files := chat.Look{Apparel: "pencil skirt, silk blouse", Environment: "law office"}
	tests := []struct {
		name     string
		panel    comic.Panel
		expected string
	}{
		{
			name:     "an unchanged look is left to the character's files",
			panel:    comic.Panel{Shot: "pov, upper body", Action: "she slides a folder toward you", Tags: "desk, folder", Apparel: "silk blouse,  pencil skirt", Environment: "Law Office"},
			expected: "PROMPT\n    pov, upper body, she slides a folder toward you, desk, folder\n\n",
		},
		{
			name:     "a look the story changed is explicit",
			panel:    comic.Panel{Shot: "wide shot", Action: "she stands at the window", Apparel: "cream silk blouse", Environment: "mahogany office, city skyline"},
			expected: "PROMPT\n    wide shot, she stands at the window\n\nAPPAREL\n    cream silk blouse\n\nENVIRONMENT\n    mahogany office, city skyline\n\n",
		},
		{
			name:     "a leading # would read as a comment",
			panel:    comic.Panel{Action: "#1 she waves", Apparel: "pencil skirt, silk blouse", Environment: "law office"},
			expected: "PROMPT\n    1 she waves\n\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.expected, pictureDocument(tt.panel, files))
		})
	}
}

func TestSameTags(t *testing.T) {
	tests := []struct {
		name     string
		a, b     string
		expected bool
	}{
		{name: "both empty", expected: true},
		{name: "order, case, and spacing do not matter", a: "Silk  Blouse, pencil skirt", b: "pencil skirt,silk blouse", expected: true},
		{name: "a repeated tag does not matter", a: "skirt, skirt", b: "skirt", expected: true},
		{name: "a tag added is a change", a: "skirt, heels", b: "skirt", expected: false},
		{name: "empty against something is a change", a: "", b: "skirt", expected: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.expected, sameTags(tt.a, tt.b))
		})
	}
}

func TestLastAssistantReply(t *testing.T) {
	tests := []struct {
		name  string
		turns []chat.Message
		want  string
	}{
		{name: "nothing said yet"},
		{
			name:  "the character's last line, not the user's",
			turns: []chat.Message{{Role: chat.RoleAssistant, Content: "first"}, {Role: chat.RoleAssistant, Content: "second"}, {Role: chat.RoleUser, Content: "and you?"}},
			want:  "second",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sess := chat.NewSession(testChatPlan())
			for _, m := range tt.turns {
				switch m.Role {
				case chat.RoleUser:
					sess.AddUser(m.Content)
				case chat.RoleAssistant:
					sess.AddAssistant(m.Content)
				}
			}

			require.Equal(t, tt.want, lastAssistantReply(sess))
		})
	}
}

func TestLastLine(t *testing.T) {
	tests := []struct {
		name string
		out  string
		want string
	}{
		{name: "empty output", out: "", want: ""},
		{name: "the result after a resolution trace", out: "gem => chat/gem.evoke\n\nComfyUI accepted (status: 200 OK)\n", want: "ComfyUI accepted (status: 200 OK)"},
		{name: "trailing blank lines are skipped", out: "queued\n\n   \n", want: "queued"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, lastLine(tt.out))
		})
	}
}

func TestChatSuggestions(t *testing.T) {
	tags := []string{"gem", "gem-winter", "ill", "illustrious", "mf"}
	tests := []struct {
		name     string
		value    string
		expected []string
	}{
		{name: "an ordinary message", value: "hello", expected: nil},
		{name: "every command after a bare slash", value: "/", expected: []string{"/comic ", "/context", "/image ", "/reset", "/voice"}},
		{name: "a command prefix", value: "/co", expected: []string{"/comic ", "/context"}},
		{name: "tags after /image", value: "/image i", expected: []string{"/image ill", "/image illustrious"}},
		{name: "tags after /comic, past earlier inputs", value: "/comic mf ge", expected: []string{"/comic mf gem", "/comic mf gem-winter"}},
		{name: "the segment after a plus", value: "/comic gem+i", expected: []string{"/comic gem+ill", "/comic gem+illustrious"}},
		{name: "a finished tag offers only longer ones", value: "/image ill", expected: []string{"/image illustrious"}},
		{name: "case is folded", value: "/image M", expected: []string{"/image mf"}},
		{name: "nothing for an empty word", value: "/image ", expected: nil},
		{name: "nothing inside a quoted literal", value: `/comic "solo`, expected: nil},
		{name: "other commands take no arguments", value: "/reset g", expected: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.expected, chatSuggestions(tt.value, tags))
		})
	}
}

func TestSavedPaths(t *testing.T) {
	tests := []struct {
		name     string
		out      string
		expected []string
	}{
		{name: "no downloads", out: "resolved gem.evoke\nqueued test-prompt\n", expected: nil},
		{
			name:     "downloads among the trace",
			out:      "resolved gem.evoke\nqueued test-prompt\nsaved: /tmp/test-dir/gem 1.png\nsaved: /tmp/test-dir/gem_2.png\n",
			expected: []string{"/tmp/test-dir/gem 1.png", "/tmp/test-dir/gem_2.png"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.expected, savedPaths(tt.out))
		})
	}
}

func TestSlug(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		expected string
	}{
		{name: "a plain name", in: "Gem", expected: "gem"},
		{name: "runs of other characters collapse", in: "  Ms. Rose--Hart  ", expected: "ms_rose_hart"},
		{name: "traversal cannot survive", in: "../../etc", expected: "etc"},
		{name: "nothing usable", in: "…", expected: "comic"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.expected, slug(tt.in))
		})
	}
}

func TestPanelPrompt(t *testing.T) {
	tests := []struct {
		name     string
		panel    comic.Panel
		expected string
	}{
		{
			name:     "framing, then action, then tags",
			panel:    comic.Panel{Shot: "pov, upper body", Action: "she slides a folder toward you", Tags: "desk, folder, silk blouse"},
			expected: "pov, upper body, she slides a folder toward you, desk, folder, silk blouse",
		},
		{
			name:     "missing parts leave no empty commas",
			panel:    comic.Panel{Action: "she closes the folder"},
			expected: "she closes the folder",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.expected, panelPrompt(tt.panel))
		})
	}
}
