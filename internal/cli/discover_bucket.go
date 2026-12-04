package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/jesse0michael/evoke/pkg/evoke"
)

// bucketSize is how many images one bucket holds: the most Civitai accepts in
// a single post, so a bucket is one post's worth of images.
const bucketSize = 20

// parseBucketFilters reads the prompt line as selectors — tags, or file names,
// which are implicit tags. A name may be typed with or without .evoke.
func parseBucketFilters(line string) ([]evoke.Selector, error) {
	var filters []evoke.Selector
	for _, word := range strings.Fields(line) {
		sel, err := evoke.ParseSelector(strings.TrimSuffix(word, ".evoke"))
		if err != nil {
			return nil, err
		}
		filters = append(filters, sel)
	}
	return filters, nil
}

// filesMatching lists every file in the tree that sel selects, by its TAGS or
// its own file name.
func filesMatching(tree *discoverNode, sel evoke.Selector) []string {
	var matched []string
	for _, path := range evokeFilesUnder(tree) {
		data, err := os.ReadFile(path) //nolint:gosec // path comes from the discover tree
		if err != nil {
			continue
		}
		doc, err := evoke.Parse(data)
		if err != nil {
			continue
		}
		name := strings.ToLower(strings.TrimSuffix(filepath.Base(path), ".evoke"))
		doc.Metadata.Tags = append(doc.Metadata.Tags, name)
		if evoke.MatchSelector(doc, sel) {
			matched = append(matched, path)
		}
	}
	return matched
}

// selectionImages is every output image made from node — the file itself, or
// any file beneath a directory — that was also made from a file matching each
// filter and is not under skipDir, newest first.
func selectionImages(idx sourceIndex, roots []sourceRoot, tree, node *discoverNode, filters []evoke.Selector, skipDir string) ([]string, error) {
	modTimes := map[string]int64{}
	for _, file := range evokeFilesUnder(node) {
		for _, image := range idx.imagesFor(file, roots) {
			if _, seen := modTimes[image]; seen || isWithin(image, skipDir) {
				continue
			}
			info, err := os.Stat(image)
			if err != nil {
				continue
			}
			modTimes[image] = info.ModTime().UnixNano()
		}
	}

	for _, filter := range filters {
		files := filesMatching(tree, filter)
		if len(files) == 0 {
			return nil, fmt.Errorf("no file is tagged %q", filter.Raw)
		}
		madeFrom := map[string]bool{}
		for _, file := range files {
			for _, image := range idx.imagesFor(file, roots) {
				madeFrom[image] = true
			}
		}
		for image := range modTimes {
			if !madeFrom[image] {
				delete(modTimes, image)
			}
		}
	}

	images := make([]string, 0, len(modTimes))
	for image := range modTimes {
		images = append(images, image)
	}
	sort.Slice(images, func(i, j int) bool {
		a, b := images[i], images[j]
		if modTimes[a] != modTimes[b] {
			return modTimes[a] > modTimes[b]
		}
		return a < b
	})
	return images, nil
}

// evokeFilesUnder lists node itself when it is a file, or every file anywhere
// beneath it when it is a directory.
func evokeFilesUnder(node *discoverNode) []string {
	if !node.isDir {
		return []string{node.path}
	}
	var files []string
	for _, c := range node.children {
		files = append(files, evokeFilesUnder(c)...)
	}
	return files
}

// isWithin reports whether path sits anywhere beneath dir. An empty dir
// contains nothing.
func isWithin(path, dir string) bool {
	if dir == "" {
		return false
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != "." && !strings.HasPrefix(rel, "..")
}

// spreadOrder arranges images, which arrive newest first, so every prefix is
// an even draw: one image per character in turn, until every image is placed.
// An image's directory is its character: the output directory is named by the
// composition's NAME, which the character file supplies. Within each round the
// character with the newest image goes first.
func spreadOrder(images []string) []string {
	var characters []string
	byCharacter := map[string][]string{}
	for _, image := range images {
		dir := filepath.Dir(image)
		if _, ok := byCharacter[dir]; !ok {
			characters = append(characters, dir)
		}
		byCharacter[dir] = append(byCharacter[dir], image)
	}

	ordered := make([]string, 0, len(images))
	for round := 0; len(ordered) < len(images); round++ {
		for _, c := range characters {
			if group := byCharacter[c]; round < len(group) {
				ordered = append(ordered, group[round])
			}
		}
	}
	return ordered
}

// bucketDir is where buckets of images are moved to, directly under the output
// directory; empty when none is configured.
func (m *discoverModel) bucketDir() string {
	if m.outputDir == "" {
		return ""
	}
	return filepath.Join(m.outputDir, "buckets")
}

// moveToBucket moves images into the next numbered bucket for name under root
// (name-001, name-002, …), returning the bucket's directory. Numbering
// continues past any bucket already there, so a posted-and-deleted bucket's
// number is never reused while a later one still exists.
func moveToBucket(images []string, root, name string) (string, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", fmt.Errorf("failed to create bucket directory: %w", err)
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return "", fmt.Errorf("failed to read bucket directory: %w", err)
	}
	next := 1
	for _, e := range entries {
		suffix, ok := strings.CutPrefix(e.Name(), name+"-")
		if !ok {
			continue
		}
		if num, err := strconv.Atoi(suffix); err == nil && num >= next {
			next = num + 1
		}
	}

	dir := filepath.Join(root, fmt.Sprintf("%s-%03d", name, next))
	if err := os.Mkdir(dir, 0o755); err != nil {
		return "", fmt.Errorf("failed to create bucket: %w", err)
	}
	for _, image := range images {
		if err := os.Rename(image, freeBucketPath(dir, filepath.Base(image))); err != nil {
			return dir, fmt.Errorf("failed to move %s: %w", image, err)
		}
	}
	return dir, nil
}

// freeBucketPath is dir/base, or dir/base with a -1, -2, … suffix before the
// extension when two characters' images share a file name.
func freeBucketPath(dir, base string) string {
	path := filepath.Join(dir, base)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; ; i++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return path
		}
		path = filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, i, ext))
	}
}

// startBucketReview resolves the images a bucket would take for the typed
// filters and shows them for approval; nothing moves yet. The typed line only
// narrows which images qualify, and an empty line qualifies them all. A
// selection with fewer than bucketSize qualifying images is rejected.
func (m *discoverModel) startBucketReview() {
	line := m.promptInput
	m.mode, m.promptInput = discoverBrowse, ""

	filters, err := parseBucketFilters(line)
	if err != nil {
		m.errMsg = err.Error()
		return
	}
	sel := m.selected()
	if sel == nil {
		return
	}
	if m.outputDir == "" {
		m.errMsg = "no output directory configured"
		return
	}

	images, err := selectionImages(m.sources, m.roots, m.stack[0].node, sel, filters, m.bucketDir())
	if err != nil {
		m.errMsg = err.Error()
		return
	}
	if len(images) < bucketSize {
		m.errMsg = fmt.Sprintf("only %d matching images, a bucket needs %d", len(images), bucketSize)
		return
	}

	ordered := spreadOrder(images)
	matches := make([]viewImage, len(ordered))
	for i, image := range ordered {
		matches[i] = newViewImage(m.outputDir, image)
	}

	m.review = newViewModel(m.outputDir, matches, bucketSize)
	m.review.out, m.review.draw, m.review.size = m.out, m.draw, m.size
	m.review.countMore = true
	m.review.controls = "\033[1;31m← → browse  r remove  d delete  b again to bucket  any other key cancel\033[0m"
	m.mode = discoverBucketReview
	m.clearScreen()
}

// reviewBucket steps through the picked images, takes one out of the bucket
// with r or deletes it with d (twice), accepts them all with b, and cancels on
// any other key.
func (m *discoverModel) reviewBucket(ev event) {
	m.review.errMsg = ""
	if ev.wheel != 0 {
		m.review.details.scroll(ev.wheel * wheelLines)
		return
	}

	if m.review.mode == modeConfirmDelete {
		m.review.mode = modeBrowse
		if ev.key == "d" || ev.key == "D" {
			m.deleteFromBucket()
		}
		return
	}

	switch ev.key {
	case "left", "h":
		m.review.idx = max(m.review.idx-1, 0)
		m.review.load()
	case "right", "l":
		m.review.idx = min(m.review.idx+1, m.review.shown-1)
		m.review.load()
	case "r", "R":
		m.replaceCurrent()
	case "d", "D":
		if m.canReplace() {
			m.review.mode = modeConfirmDelete
		}
	case "b", "B":
		m.commitBucket()
	default:
		m.endBucketReview()
	}
}

// canReplace reports whether another matching image can take the place of the
// one on screen, saying so when none can.
func (m *discoverModel) canReplace() bool {
	if len(m.review.images) <= m.review.shown {
		m.review.errMsg = "no more images to replace it"
		return false
	}
	return true
}

// replaceCurrent takes the image on screen out of the bucket, so the next
// matching image steps into the last place. The removed image is gone from the
// list, so it is not offered again.
func (m *discoverModel) replaceCurrent() {
	if !m.canReplace() {
		return
	}
	m.review.images = slices.Delete(m.review.images, m.review.idx, m.review.idx+1)
	m.review.load()
}

// deleteFromBucket deletes the image on screen from disk and fills its place
// in the bucket.
func (m *discoverModel) deleteFromBucket() {
	if err := os.Remove(m.review.images[m.review.idx].path); err != nil {
		m.review.errMsg = firstLine(err.Error())
		return
	}
	m.replaceCurrent()
}

// endBucketReview returns to browsing, wiping the review so the browser
// repaints over a clean screen. Images deleted or moved during the review are
// gone from the lists the browser cached.
func (m *discoverModel) endBucketReview() {
	m.mode, m.review = discoverBrowse, viewModel{}
	m.imageCache = map[string][]string{}
	m.detailCache = map[string][]string{}
	m.clearScreen()
}

// clearScreen blanks the terminal and forgets the drawn image, so the next
// paint draws its image again.
func (m *discoverModel) clearScreen() {
	m.painted = ""
	fmt.Fprint(m.out, kittyDeleteImages+eraseScreen)
}

// commitBucket moves the reviewed images into the next bucket, reporting where
// they went.
func (m *discoverModel) commitBucket() {
	picked := make([]string, m.review.shown)
	for i, image := range m.review.images[:m.review.shown] {
		picked[i] = image.path
	}
	m.endBucketReview()

	dir, err := moveToBucket(picked, m.bucketDir(), strings.TrimSuffix(m.selected().name, ".evoke"))
	if err != nil {
		m.errMsg = firstLine(err.Error())
		return
	}
	m.noteMsg = fmt.Sprintf("moved %d to %s", len(picked), dir)
}

// paintBucketReview draws the viewer's panes over the bucket's images.
func (m *discoverModel) paintBucketReview() {
	m.review.layout()
	m.review.paint()
}
