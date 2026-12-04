package cli

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// bucketSize is how many images one bucket holds: the most Civitai accepts in
// a single post, so a bucket is one post's worth of images.
const bucketSize = 20

// bucketMode decides which of the matching images go into a bucket.
type bucketMode int

const (
	// bucketLinear takes the newest images first, the order the image pane
	// steps through with [ and ].
	bucketLinear bucketMode = iota
	bucketRandom
	// bucketSpread deals one image per character in turn, so a post shows as
	// many characters as the matching images allow.
	bucketSpread
)

// bucketRequest is the bucket prompt parsed: a mode, then source file names
// every image must have been made from, or with a leading "-", must not.
type bucketRequest struct {
	mode    bucketMode
	require []string
	exclude []string
}

// parseBucketRequest reads the prompt line. Modes may be abbreviated to their
// first letter, and a source name may be typed with or without .evoke.
func parseBucketRequest(line string) (bucketRequest, error) {
	words := strings.Fields(line)
	if len(words) == 0 {
		return bucketRequest{}, fmt.Errorf("no mode given")
	}

	var req bucketRequest
	switch strings.ToLower(words[0]) {
	case "linear", "l":
		req.mode = bucketLinear
	case "random", "r":
		req.mode = bucketRandom
	case "spread", "s":
		req.mode = bucketSpread
	default:
		return bucketRequest{}, fmt.Errorf("unknown bucket mode %q: use linear, random or spread", words[0])
	}

	for _, w := range words[1:] {
		if name, ok := strings.CutPrefix(w, "-"); ok {
			if name = strings.TrimSuffix(name, ".evoke"); name != "" {
				req.exclude = append(req.exclude, name)
			}
			continue
		}
		req.require = append(req.require, strings.TrimSuffix(w, ".evoke"))
	}
	return req, nil
}

// bucketCandidates is every output image made from node — the file itself, or
// any file beneath a directory — that passes req's source filters and is not
// already in a bucket under skipDir, newest first.
func bucketCandidates(idx sourceIndex, roots []sourceRoot, node *discoverNode, req bucketRequest, skipDir string) []string {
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

	for _, name := range req.require {
		named := imageSet(idx.imagesNamed(name))
		for image := range modTimes {
			if !named[image] {
				delete(modTimes, image)
			}
		}
	}
	for _, name := range req.exclude {
		for _, image := range idx.imagesNamed(name) {
			delete(modTimes, image)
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
	return images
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

func imageSet(images []string) map[string]bool {
	set := make(map[string]bool, len(images))
	for _, image := range images {
		set[image] = true
	}
	return set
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

// pickBucket chooses up to bucketSize of images, which arrive newest first.
//
// Spread treats an image's directory as its character: the output directory
// is named by the composition's NAME, which the character file supplies.
// Characters take turns in a random order, and each one's images are
// shuffled, so repeated buckets don't keep drawing the same newest images.
func pickBucket(images []string, mode bucketMode, rng *rand.Rand) []string {
	n := min(bucketSize, len(images))
	switch mode {
	case bucketRandom:
		picked := make([]string, 0, n)
		for _, i := range rng.Perm(len(images))[:n] {
			picked = append(picked, images[i])
		}
		return picked

	case bucketSpread:
		var characters []string
		byCharacter := map[string][]string{}
		for _, image := range images {
			dir := filepath.Dir(image)
			if _, ok := byCharacter[dir]; !ok {
				characters = append(characters, dir)
			}
			byCharacter[dir] = append(byCharacter[dir], image)
		}
		rng.Shuffle(len(characters), func(i, j int) { characters[i], characters[j] = characters[j], characters[i] })
		for _, c := range characters {
			group := byCharacter[c]
			rng.Shuffle(len(group), func(i, j int) { group[i], group[j] = group[j], group[i] })
		}

		picked := make([]string, 0, n)
		for round := 0; len(picked) < n; round++ {
			for _, c := range characters {
				if group := byCharacter[c]; round < len(group) && len(picked) < n {
					picked = append(picked, group[round])
				}
			}
		}
		return picked

	default:
		return images[:n]
	}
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

// submitBucket moves one bucket of the selection's images into the bucket
// directory, reporting where they went. A blank line cancels.
func (m *discoverModel) submitBucket() {
	line := m.promptInput
	m.mode, m.promptInput = discoverBrowse, ""
	if strings.TrimSpace(line) == "" {
		return
	}

	req, err := parseBucketRequest(line)
	if err != nil {
		m.errMsg = err.Error()
		return
	}
	sel := m.selected()
	if sel == nil {
		return
	}
	if m.bucketDir == "" {
		m.errMsg = "no output directory configured"
		return
	}

	images := bucketCandidates(m.sources, m.roots, sel, req, m.bucketDir)
	if len(images) == 0 {
		m.errMsg = "no images to bucket"
		return
	}

	picked := pickBucket(images, req.mode, m.rng)
	dir, err := moveToBucket(picked, m.bucketDir, strings.TrimSuffix(sel.name, ".evoke"))
	// Moved images are gone from where the caches remember them, even when a
	// later move failed.
	m.imageCache = map[string][]string{}
	m.detailCache = map[string][]string{}
	if err != nil {
		m.errMsg = firstLine(err.Error())
		return
	}
	m.noteMsg = fmt.Sprintf("moved %d to %s", len(picked), dir)
}
