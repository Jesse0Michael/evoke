package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jesse0michael/evoke/internal/chat"
	"github.com/jesse0michael/evoke/internal/comic"
)

// chatPictures is the state of the chat session's /image and /comic commands:
// pictures drawn from the conversation as it happens. They are one feature in
// two modes — the same setting, the same storyboard, the same documents — and
// differ only at the end: an image is fired and forgotten, a comic is waited
// for, laid out, and lettered.
//
// It is off until one of them is issued, so an ordinary chat never queues a
// generation — the feature costs GPU time on someone else's machine, and
// inferring that a conversation wants pictures is not something a chat can do.
// The inputs are the whole setting: naming them turns a mode on, a bare command
// turns it off, and there is no separate switch, so the header and the state
// cannot disagree. Only one mode is on at a time, since a reply drawn twice
// costs twice the GPU time for one picture nobody asked for.
//
// A picture is one `evoke image` composition: the inputs, the .evoke files the
// chat itself resolved, and the picture's own written document (see
// pictureDocument). Argument order is not document order — prepareResolution
// puts every path, registry reference, and literal ahead of anything a
// selector resolves — so what decides the picture is the merge mode rather
// than the position. That works out: IMAGE/LORA/DETAILER settings layer per
// key with the last writer winning, so a pipeline file named in the inputs sets
// the sampler, while NAME stays singular and the character file's wins, which
// keeps the output directory named for the character.
type chatPictures struct {
	// files are the .evoke files the chat resolved, not the selectors it was
	// started with: a selector re-resolved here could roll a different file
	// than the one the character is being played from.
	files     []string
	character string       // names the directories documents and pages go to
	picture   chat.Picture // what the files draw: the storyboard's starting point
	mode      chat.PictureMode
	args      []string // the inputs the mode was set with; empty means off
}

// newChatPictures prepares the commands for a session, carrying over whatever
// setting the resumed conversation was last drawing with — so a session picked
// up again is still making the pictures it was, without being asked twice. A
// conversation with none (or one started with --new) opens off.
//
// Only real sources carry over — a literal prompt argument merges into a chat
// with no file behind it, so its source is empty and there is nothing to pass on.
func newChatPictures(plan *chat.Plan, sess *chat.Session) chatPictures {
	files := make([]string, 0, len(plan.Sources))
	for _, s := range plan.Sources {
		if s != "" {
			files = append(files, s)
		}
	}
	c := chatPictures{files: files, character: plan.Display.CharacterName, picture: plan.Picture}
	if inputs := sess.ComicInputs(); len(inputs) > 0 {
		c.mode, c.args = chat.PictureComic, inputs
	} else {
		c.mode, c.args = chat.PictureImage, sess.ImageInputs()
	}
	return c
}

// pictureCommand reads /image or /comic off a line, and what follows it. A
// longer word that happens to start with one is not a command, so both
// front-ends agree on what counts as one.
func pictureCommand(line string) (chat.PictureMode, string, bool) {
	for _, mode := range []chat.PictureMode{chat.PictureImage, chat.PictureComic} {
		name := "/" + modeName(mode)
		if line == name {
			return mode, "", true
		}
		if rest, ok := strings.CutPrefix(line, name+" "); ok {
			return mode, strings.TrimSpace(rest), true
		}
	}
	return 0, "", false
}

func isPictureCommand(line string) bool {
	_, _, ok := pictureCommand(line)
	return ok
}

func modeName(mode chat.PictureMode) string {
	if mode == chat.PictureComic {
		return "comic"
	}
	return "image"
}

// set applies an /image or /comic line. It returns the line to report and
// whether to draw the reply already on screen.
//
// Naming inputs turns that mode on with them, and turns the other mode off. A
// bare command turns its own mode off and leaves the other alone. Re-issuing
// the same inputs draws again: trying a setting against the reply already on
// screen is the whole reason to change one mid-conversation.
func (c *chatPictures) set(line string, sess *chat.Session) (status string, fire bool) {
	mode, rest, _ := pictureCommand(line)
	args := splitArgs(rest)
	if len(args) == 0 {
		if mode == c.mode {
			c.args = nil
		}
		c.store(sess)
		return modeName(mode) + " generation off", false
	}
	status = modeName(mode) + " generation on: " + strings.Join(args, " ")
	if c.on() && c.mode != mode {
		status += " · " + modeName(c.mode) + " generation off"
	}
	c.mode, c.args = mode, args
	c.store(sess)
	return status, true
}

// store hands the setting to the session. Writing it the moment it changes
// rather than at the next turn means setting it and quitting keeps it, which
// is the only behavior that makes resuming trustworthy.
func (c chatPictures) store(sess *chat.Session) {
	sess.SetImageInputs(nil)
	sess.SetComicInputs(nil)
	if c.mode == chat.PictureComic {
		sess.SetComicInputs(c.args)
	} else {
		sess.SetImageInputs(c.args)
	}
}

// on reports whether a reply is drawn.
func (c chatPictures) on() bool { return len(c.args) > 0 }

// labels renders both commands for the header: the bare command while it is
// off, and what it is set to — highlighted — while it is on, so the setting
// steering every picture stays on screen rather than scrolling out of the log.
func (c chatPictures) labels(st chatStyle) string {
	parts := make([]string, 0, 2)
	for _, mode := range []chat.PictureMode{chat.PictureImage, chat.PictureComic} {
		name := "/" + modeName(mode)
		if c.on() && c.mode == mode {
			parts = append(parts, st.active(name+" - "+strings.Join(c.args, " ")))
			continue
		}
		parts = append(parts, st.dim(name))
	}
	return strings.Join(parts, st.dim(" · "))
}

// request builds the storyboard aside and returns the look it starts from: the
// look the story has reached once a storyboard has reported one, and the
// character files' until then. Build it on the goroutine that owns the
// session; the request shares nothing with it.
func (c chatPictures) request(sess *chat.Session) (chat.CompletionRequest, chat.Look) {
	start, ok := sess.Look()
	if !ok {
		start = c.picture.Look
	}
	return chat.StoryboardRequest(sess, c.mode, c.picture.Appearance, start), start
}

// storyboard is a reply cut into pictures, ready to render. It carries the
// setting it was cut under, so changing the setting while it renders does not
// change what it draws.
type storyboard struct {
	pictures chatPictures
	moments  []comic.Panel
	// look is where the story ends: the next storyboard's starting point.
	look chat.Look
	// fallback says why the reply itself is being drawn, empty when the
	// storyboard worked.
	fallback string
	err      error
}

// storyboard asks the model to cut the reply into pictures. It is safe to run
// alongside the conversation.
//
// For an image, a failed storyboard falls back to drawing the reply itself in
// the look it started from: narration is a poor prompt, but no picture at all
// is worse, and the reason travels with it. A comic has no such fallback — a
// page without panels has nothing to letter.
func (c chatPictures) storyboard(ctx context.Context, client chatBackend, req chat.CompletionRequest, reply string, start chat.Look) storyboard {
	sb := storyboard{pictures: c, look: start}
	text, _, err := client.Complete(ctx, req)
	if err == nil {
		sb.moments, sb.look, err = chat.ParseStoryboard(text, reply, c.mode, start)
	}
	if err == nil {
		return sb
	}
	if c.mode == chat.PictureComic {
		sb.err = fmt.Errorf("storyboard: %w", err)
		return sb
	}
	sb.fallback = fmt.Sprintf("(%v) using the reply: ", err)
	sb.moments = []comic.Panel{{Tags: strings.Join(strings.Fields(reply), " "), Apparel: start.Apparel, Environment: start.Environment}}
	return sb
}

// lines renders the storyboard for the transcript before anything is drawn, so
// a picture that came out wrong can be read back against what it was asked
// for. Apparel and environment are shown only where the story has moved them
// away from the character's files.
func (sb storyboard) lines(st chatStyle) []string {
	if sb.err != nil {
		return []string{st.errorText(modeName(sb.pictures.mode)+": ") + sb.err.Error()}
	}
	baseline := sb.pictures.picture.Look
	lines := make([]string, 0, len(sb.moments))
	for i, p := range sb.moments {
		line := sb.label("scene", i) + ": " + sb.fallback + panelPrompt(p)
		if !sameTags(p.Apparel, baseline.Apparel) {
			line += " · apparel: " + p.Apparel
		}
		if !sameTags(p.Environment, baseline.Environment) {
			line += " · environment: " + p.Environment
		}
		for _, l := range p.Dialogue {
			line += fmt.Sprintf(" · %s %q", l.Kind, l.Text)
		}
		lines = append(lines, st.dim(line))
	}
	return lines
}

// label names picture i of the storyboard. Comic panels are always numbered;
// a single scene image reads unnumbered, several are numbered so each result
// can be matched to its scene.
func (sb storyboard) label(word string, i int) string {
	if sb.pictures.mode == chat.PictureComic {
		return fmt.Sprintf("panel %d", i+1)
	}
	if len(sb.moments) == 1 {
		return word
	}
	return fmt.Sprintf("%s %d/%d", word, i+1, len(sb.moments))
}

// render draws the storyboard and returns the result lines. Every picture is
// queued at once; ComfyUI works through them in order either way, and
// submitting together leaves it no idle gap between one and the next.
func (sb storyboard) render(ctx context.Context, st chatStyle) []string {
	if sb.err != nil || len(sb.moments) == 0 {
		return nil
	}
	if sb.pictures.mode == chat.PictureComic {
		return sb.renderPage(ctx, st)
	}
	return sb.renderImages(ctx, st)
}

// renderImages fires one `evoke image` per scene and reports what each said.
func (sb storyboard) renderImages(ctx context.Context, st chatStyle) []string {
	outs := make([]string, len(sb.moments))
	errs := make([]error, len(sb.moments))
	dir, err := sceneDir(sb.pictures.character)
	stamp := time.Now().Format("20060102_150405")
	var wg sync.WaitGroup
	for i, p := range sb.moments {
		if err != nil {
			errs[i] = err
			continue
		}
		doc := filepath.Join(dir, fmt.Sprintf("%s_%d.evoke", stamp, i+1))
		if werr := os.WriteFile(doc, []byte(pictureDocument(p, sb.pictures.picture.Look)), 0o644); werr != nil {
			errs[i] = fmt.Errorf("failed to write %s: %w", doc, werr)
			continue
		}
		args := append(sb.pictures.baseArgs(), doc)
		wg.Go(func() {
			outs[i], errs[i] = runEvokeSelf(ctx, args)
		})
	}
	wg.Wait()

	var lines []string
	for i := range sb.moments {
		label := sb.label("image", i)
		switch {
		case errs[i] != nil:
			lines = append(lines, st.errorText(label+": ")+errs[i].Error())
		case lastLine(outs[i]) != "":
			lines = append(lines, st.dim(label+": "+lastLine(outs[i])))
		}
	}
	return lines
}

// renderPage generates every panel, waits for them, and lays the art out as a
// lettered page. A panel that fails is reported and left out; the page is
// drawn from the ones that worked.
func (sb storyboard) renderPage(ctx context.Context, st chatStyle) []string {
	fail := func(err error) []string { return []string{st.errorText("comic: ") + err.Error()} }
	root, err := comicRoot()
	if err != nil {
		return fail(err)
	}
	dir := filepath.Join(root, slug(sb.pictures.character))
	stamp := time.Now().Format("20060102_150405")

	paths, errs := sb.generatePanels(ctx, filepath.Join(dir, "tmp", stamp))
	var kept comic.Page
	var art []image.Image
	var lines []string
	for i, p := range sb.moments {
		if errs[i] == nil {
			img, err := decodeImage(paths[i])
			if err == nil {
				p.Image = paths[i]
				kept.Panels = append(kept.Panels, p)
				art = append(art, img)
				continue
			}
			errs[i] = err
		}
		lines = append(lines, st.errorText(fmt.Sprintf("comic: panel %d: ", i+1))+errs[i].Error())
	}
	if len(art) == 0 {
		return append(lines, fail(fmt.Errorf("no panel was generated"))...)
	}
	page, err := writeComicPage(dir, stamp, kept, art)
	if err != nil {
		return append(lines, fail(err)...)
	}
	return append(lines, st.dim("comic: "+page))
}

// generatePanels runs every panel's generation at once and waits for all of
// them. Each panel gets a directory of its own, holding its document and its
// downloaded art, since the backend names files after the composition and
// every panel shares one.
func (sb storyboard) generatePanels(ctx context.Context, dir string) ([]string, []error) {
	paths := make([]string, len(sb.moments))
	errs := make([]error, len(sb.moments))
	var wg sync.WaitGroup
	for i, p := range sb.moments {
		panelDir := filepath.Join(dir, strconv.Itoa(i+1))
		doc := filepath.Join(panelDir, "panel.evoke")
		if err := os.MkdirAll(panelDir, 0o755); err != nil {
			errs[i] = fmt.Errorf("failed to create %s: %w", panelDir, err)
			continue
		}
		if err := os.WriteFile(doc, []byte(pictureDocument(p, sb.pictures.picture.Look)), 0o644); err != nil {
			errs[i] = fmt.Errorf("failed to write %s: %w", doc, err)
			continue
		}
		args := append(sb.pictures.baseArgs("--out", panelDir), doc)
		wg.Go(func() {
			out, err := runEvokeSelf(ctx, args)
			if err != nil {
				errs[i] = err
				return
			}
			saved := savedPaths(out)
			if len(saved) == 0 {
				errs[i] = fmt.Errorf("evoke image downloaded nothing: %s", lastLine(out))
				return
			}
			paths[i] = saved[0]
		})
	}
	wg.Wait()
	return paths, errs
}

// baseArgs is the fixed part of a picture's command line: any flags, then the
// inputs the mode was set with, then the .evoke files the chat resolved. The
// picture's own document is appended to this.
func (c chatPictures) baseArgs(flags ...string) []string {
	args := make([]string, 0, 1+len(flags)+len(c.args)+len(c.files)+1)
	args = append(args, "image")
	args = append(args, flags...)
	args = append(args, c.args...)
	args = append(args, c.files...)
	return args
}

// pictureDocument is the .evoke document a picture is generated from.
//
// It is a document rather than a literal prompt because a literal claims to
// state the clothing and the place, suppressing the character's ?APPAREL and
// ?ENVIRONMENT defaults even when it says nothing about either, which draws
// the character with nothing on.
//
// APPAREL and ENVIRONMENT are written only where the story has moved them away
// from what the character's files already draw (baseline). Unchanged, the
// files keep supplying them as they would for any `evoke image`; changed, the
// story's version is explicit and replaces the default.
//
// PROMPT is always explicit, so a character's ?PROMPT subject count drops out;
// a count belongs in the inputs.
func pictureDocument(p comic.Panel, baseline chat.Look) string {
	apparel, environment := p.Apparel, p.Environment
	if sameTags(apparel, baseline.Apparel) {
		apparel = ""
	}
	if sameTags(environment, baseline.Environment) {
		environment = ""
	}

	var b strings.Builder
	for _, d := range []struct{ name, value string }{
		{"PROMPT", panelPrompt(p)},
		{"APPAREL", apparel},
		{"ENVIRONMENT", environment},
	} {
		// A value line starting with # would parse as a comment.
		value := strings.TrimLeft(d.value, "# ")
		if value == "" {
			continue
		}
		fmt.Fprintf(&b, "%s\n    %s\n\n", d.name, value)
	}
	return b.String()
}

// sameTags reports whether two tag lines name the same tags, in any order and
// spacing — a storyboard repeating an outfit unchanged rarely repeats it
// byte for byte.
func sameTags(a, b string) bool {
	set := func(s string) []string {
		var tags []string
		for t := range strings.SplitSeq(strings.ToLower(s), ",") {
			if t = strings.Join(strings.Fields(t), " "); t != "" {
				tags = append(tags, t)
			}
		}
		slices.Sort(tags)
		return slices.Compact(tags)
	}
	return slices.Equal(set(a), set(b))
}

// panelPrompt is a picture's PROMPT: the framing, then the action, then the
// tags. The order is the weight — CLIP favors earlier tokens — and the action
// leads the tags because the tags lean toward the character the composition
// already describes.
func panelPrompt(p comic.Panel) string {
	parts := make([]string, 0, 3)
	for _, s := range []string{p.Shot, p.Action, p.Tags} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, ", ")
}

// writeComicPage renders the page and writes it beside its JSON, which records
// the storyboard and the panel art so the page can be lettered again without
// generating anything.
func writeComicPage(dir, stamp string, page comic.Page, art []image.Image) (string, error) {
	img, err := comic.Render(page, art)
	if err != nil {
		return "", fmt.Errorf("failed to render page: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("failed to create %s: %w", dir, err)
	}

	path := filepath.Join(dir, stamp+".png")
	f, err := os.Create(path)
	if err != nil {
		return "", fmt.Errorf("failed to create %s: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("failed to write %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("failed to write %s: %w", path, err)
	}

	data, err := json.MarshalIndent(page, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to encode page: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, stamp+".json"), data, 0o644); err != nil {
		return "", fmt.Errorf("failed to write page JSON: %w", err)
	}
	return path, nil
}

// comicRoot is where pages are written: a comics directory inside the image
// output directory when one is configured, so `evoke view` browses pages with
// everything else, and inside the Evoke home otherwise. Panel art goes under a
// tmp/ directory there, which the viewer skips — it is already in the output
// as the backend saved it.
func comicRoot() (string, error) {
	s, err := settings()
	if err != nil {
		return "", err
	}
	if dir := resolveOutputDir(s); dir != "" {
		return filepath.Join(dir, "comics"), nil
	}
	h, err := home()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "comics"), nil
}

// sceneDir is where scene image documents are written: kept rather than
// deleted, so the composition behind an image can be read back. They live in
// the Evoke home rather than the output directory, since the image they
// produced is already there.
func sceneDir(character string) (string, error) {
	h, err := home()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(h, "scenes", slug(character))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("failed to create %s: %w", dir, err)
	}
	return dir, nil
}

func decodeImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("failed to decode %s: %w", path, err)
	}
	return img, nil
}

// slug makes a name safe as a directory: lowercase letters and digits, with
// every other run of characters collapsed to one underscore.
func slug(name string) string {
	var b strings.Builder
	pending := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if pending && b.Len() > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(r)
			pending = false
			continue
		}
		pending = true
	}
	if b.Len() == 0 {
		return "comic"
	}
	return b.String()
}

// lastAssistantReply is the most recent thing the character said — what a
// picture is drawn from. Empty when the character has not spoken yet.
func lastAssistantReply(sess *chat.Session) string {
	turns := sess.Turns()
	for i := len(turns) - 1; i >= 0; i-- {
		if turns[i].Role == chat.RoleAssistant {
			return turns[i].Content
		}
	}
	return ""
}

// lastLine is the last non-empty line of a child command's output: `evoke
// image` prints its resolution trace before the result, and only the result is
// worth a line in the transcript.
func lastLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return line
		}
	}
	return ""
}
