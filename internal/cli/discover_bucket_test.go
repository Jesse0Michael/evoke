package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/jesse0michael/evoke/pkg/evoke"
)

func TestParseBucketFilters(t *testing.T) {
	tests := []struct {
		name      string
		line      string
		expected  []evoke.Selector
		wantError bool
	}{
		{name: "blank means no filter", line: "  "},
		{
			name:     "tags and file names, with or without the extension",
			line:     "gem kreat.evoke",
			expected: []evoke.Selector{{Tags: []string{"gem"}, Raw: "gem"}, {Tags: []string{"kreat"}, Raw: "kreat"}},
		},
		{
			name:     "a selector requires every tag",
			line:     "gem+night",
			expected: []evoke.Selector{{Tags: []string{"gem", "night"}, Raw: "gem+night"}},
		},
		{name: "an empty tag is rejected", line: "gem+", wantError: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filters, err := parseBucketFilters(tt.line)

			require.Equal(t, tt.expected, filters)
			require.Equal(t, tt.wantError, err != nil)
		})
	}
}

// numberedImages is n image paths per character, newest first, interleaved
// across characters the way mod times from separate runs interleave.
func numberedImages(characters []string, n int) []string {
	var images []string
	for i := 1; i <= n; i++ {
		for _, c := range characters {
			images = append(images, fmt.Sprintf("/out/%s/%s-%d.png", c, c, i))
		}
	}
	return images
}

func TestSpreadOrder(t *testing.T) {
	tests := []struct {
		name     string
		images   []string
		expected []string
	}{
		{
			name:     "one character keeps its order",
			images:   numberedImages([]string{"aria"}, 25),
			expected: numberedImages([]string{"aria"}, 25),
		},
		{
			name: "characters take turns until the one with the most runs on alone",
			// 3 each of beta and cara against 15 of aria: the first three
			// rounds hold all three characters, then aria runs on alone.
			images: append(numberedImages([]string{"beta", "cara"}, 3), numberedImages([]string{"aria"}, 15)...),
			expected: []string{
				"/out/beta/beta-1.png", "/out/cara/cara-1.png", "/out/aria/aria-1.png",
				"/out/beta/beta-2.png", "/out/cara/cara-2.png", "/out/aria/aria-2.png",
				"/out/beta/beta-3.png", "/out/cara/cara-3.png", "/out/aria/aria-3.png",
				"/out/aria/aria-4.png", "/out/aria/aria-5.png", "/out/aria/aria-6.png", "/out/aria/aria-7.png",
				"/out/aria/aria-8.png", "/out/aria/aria-9.png", "/out/aria/aria-10.png", "/out/aria/aria-11.png",
				"/out/aria/aria-12.png", "/out/aria/aria-13.png", "/out/aria/aria-14.png", "/out/aria/aria-15.png",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.expected, spreadOrder(tt.images))
		})
	}
}

// listBuckets maps each bucket under root to the file names it holds.
func listBuckets(t *testing.T, root string) map[string][]string {
	t.Helper()
	buckets := map[string][]string{}
	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	for _, e := range entries {
		files, err := os.ReadDir(filepath.Join(root, e.Name()))
		require.NoError(t, err)
		names := []string{}
		for _, f := range files {
			names = append(names, f.Name())
		}
		buckets[e.Name()] = names
	}
	return buckets
}

func TestMoveToBucket(t *testing.T) {
	tests := []struct {
		name     string
		existing []string
		images   []string
		expected map[string][]string
	}{
		{
			name:     "first bucket",
			images:   []string{"aria/a.png", "beta/b.png"},
			expected: map[string][]string{"007-001": {"a.png", "b.png"}},
		},
		{
			name:     "numbering continues past existing buckets of the same name only",
			existing: []string{"007-001", "007-004", "stardew-009"},
			images:   []string{"aria/a.png"},
			expected: map[string][]string{
				"007-001": {}, "007-004": {}, "stardew-009": {},
				"007-005": {"a.png"},
			},
		},
		{
			name:     "a shared file name gets a suffix",
			images:   []string{"aria/gem.png", "beta/gem.png", "cara/gem.png"},
			expected: map[string][]string{"007-001": {"gem-1.png", "gem-2.png", "gem.png"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := t.TempDir()
			root := filepath.Join(t.TempDir(), "buckets")
			for _, dir := range tt.existing {
				require.NoError(t, os.MkdirAll(filepath.Join(root, dir), 0o755))
			}
			var images []string
			for _, image := range tt.images {
				path := filepath.Join(out, image)
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
				require.NoError(t, os.WriteFile(path, []byte(image), 0o600))
				images = append(images, path)
			}

			_, err := moveToBucket(images, root, "007")

			require.NoError(t, err)
			require.Equal(t, tt.expected, listBuckets(t, root))
			for _, image := range images {
				require.NoFileExists(t, image)
			}
		})
	}
}

// TestDiscoverModelBucketPrompt drives b, a typed filter, and enter against a
// real source index and real .evoke files, checking which images end up in
// the bucket.
func TestDiscoverModelBucketPrompt(t *testing.T) {
	// aria has 12 gem and 3 kreat images, beta 12 gem; within a source the
	// -01 image is the newest.
	spread := []string{}
	for _, character := range []string{"aria", "beta"} {
		for i := 1; i <= 10; i++ {
			spread = append(spread, fmt.Sprintf("%s-gem-%02d.png", character, i))
		}
	}

	// Removing the first image swaps in the next one in spread order: aria's
	// 11th, since aria and beta alternate.
	dropped := slices.DeleteFunc(slices.Clone(spread), func(name string) bool { return name == "aria-gem-01.png" })
	dropped = append(dropped, "aria-gem-11.png")
	slices.Sort(dropped)

	tests := []struct {
		name     string
		keys     []string
		line     string
		after    []string
		expected map[string][]string
		wantMode discoverMode
		wantIdx  int
		// wantReviewErr is the message on the review's own status bar.
		wantReviewErr string
		wantErr       string
		// wantScreen is text the frame must contain.
		wantScreen string
		// wantGone and wantKept are output images that must be deleted or
		// still on disk.
		wantGone, wantKept []string
	}{
		{
			name:       "enter shows the images without moving them",
			wantMode:   discoverBucketReview,
			wantScreen: "[1/20 +7]\033[0m  aria/aria-gem-01.png",
		},
		{
			name:     "right and left step through the images",
			after:    []string{"right", "right", "right", "left"},
			wantMode: discoverBucketReview,
			wantIdx:  2,
		},
		{
			name:     "left stops at the first image",
			after:    []string{"left"},
			wantMode: discoverBucketReview,
		},
		{
			name:     "right stops at the last image",
			after:    slices.Repeat([]string{"right"}, bucketSize+5),
			wantMode: discoverBucketReview,
			wantIdx:  bucketSize - 1,
		},
		{
			name:       "remove keeps the position on the image that took its place",
			after:      []string{"right", "r"},
			wantMode:   discoverBucketReview,
			wantIdx:    1,
			wantScreen: "[2/20 +6]",
		},
		{
			name:     "a removed image is replaced, never offered again, and stays on disk",
			after:    []string{"r", "b"},
			expected: map[string][]string{"characters-001": dropped},
			wantKept: []string{"aria/aria-gem-01.png"},
		},
		{
			// 27 images match and the bucket holds 20, so seven can be swapped in.
			name:          "remove is refused once nothing is left to take its place",
			after:         slices.Repeat([]string{"r"}, 8),
			wantMode:      discoverBucketReview,
			wantReviewErr: "no more images to replace it",
		},
		{
			name:     "d twice deletes the image and fills its place",
			after:    []string{"d", "d", "b"},
			expected: map[string][]string{"characters-001": dropped},
			wantGone: []string{"aria/aria-gem-01.png"},
		},
		{
			name:     "any other key after d cancels the delete",
			after:    []string{"d", "x"},
			wantMode: discoverBucketReview,
			wantKept: []string{"aria/aria-gem-01.png"},
		},
		{
			name:          "delete is refused once nothing is left to take its place",
			after:         append(slices.Repeat([]string{"r"}, 7), "d", "d"),
			wantMode:      discoverBucketReview,
			wantReviewErr: "no more images to replace it",
			wantKept:      []string{"beta/beta-gem-04.png"},
		},
		{
			name:     "any other key cancels",
			after:    []string{"right", "x"},
			wantMode: discoverBrowse,
		},
		{
			name:     "b again spreads evenly across the directory's characters",
			after:    []string{"right", "b"},
			expected: map[string][]string{"characters-001": spread},
		},
		{
			name:     "a file name keeps only images made from it",
			line:     "gem",
			after:    []string{"b"},
			expected: map[string][]string{"characters-001": spread},
		},
		{
			name:     "a tag on the pipeline files matches both",
			line:     "pipeline",
			after:    []string{"b"},
			expected: map[string][]string{"characters-001": spread},
		},
		{
			name:    "too few matching images is rejected",
			line:    "kreat",
			wantErr: "only 3 matching images, a bucket needs 20",
		},
		{
			name:    "a file with too few images of its own is rejected",
			keys:    []string{"right"},
			wantErr: "only 15 matching images, a bucket needs 20",
		},
		{
			name:    "a filter nothing carries is reported",
			line:    "nope",
			wantErr: `no file is tagged "nope"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("EVOKE_HOME", t.TempDir())
			root, out := t.TempDir(), t.TempDir()
			for path, tags := range map[string]string{
				"characters/aria.evoke": "character",
				"characters/beta.evoke": "character",
				"pipelines/gem.evoke":   "pipeline",
				"pipelines/kreat.evoke": "pipeline",
			} {
				full := filepath.Join(root, path)
				require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
				require.NoError(t, os.WriteFile(full, []byte("TAGS\n    "+tags+"\n\nNAME\n    test\n"), 0o644))
			}
			for _, dir := range []string{"aria", "beta"} {
				require.NoError(t, os.MkdirAll(filepath.Join(out, dir), 0o755))
			}
			for i := 1; i <= 12; i++ {
				age := time.Duration(i) * time.Minute
				writeSourceImage(t, filepath.Join(out, "aria"), fmt.Sprintf("aria-gem-%02d.png", i), []string{"characters/aria.evoke", "pipelines/gem.evoke"}, age)
				writeSourceImage(t, filepath.Join(out, "beta"), fmt.Sprintf("beta-gem-%02d.png", i), []string{"characters/beta.evoke", "pipelines/gem.evoke"}, age+30*time.Second)
			}
			for i := 1; i <= 3; i++ {
				writeSourceImage(t, filepath.Join(out, "aria"), fmt.Sprintf("aria-kreat-%02d.png", i), []string{"characters/aria.evoke", "pipelines/kreat.evoke"}, time.Hour+time.Duration(i)*time.Minute)
			}

			roots := []sourceRoot{{Path: root}}
			m := newDiscoverModel(buildDiscoverTree(roots), roots, testSourceIndex(t, out))
			var screen bytes.Buffer
			m.out = &screen
			m.bucketDir = filepath.Join(out, "buckets")
			require.NoError(t, os.MkdirAll(m.bucketDir, 0o755))

			var events []event
			for _, key := range tt.keys {
				events = append(events, event{key: key})
			}
			events = append(events, event{key: "b"})
			for _, r := range tt.line {
				events = append(events, event{key: string(r)})
			}
			events = append(events, event{key: "enter"})
			for _, key := range tt.after {
				events = append(events, event{key: key})
			}
			m = discoverPress(m, events...)

			expected := tt.expected
			if expected == nil {
				expected = map[string][]string{}
			}
			require.Contains(t, screen.String(), tt.wantScreen)
			require.Equal(t, tt.wantMode, m.mode)
			require.Equal(t, tt.wantIdx, m.review.idx)
			require.Equal(t, tt.wantReviewErr, m.review.errMsg)
			require.Equal(t, tt.wantErr, m.errMsg)
			require.Equal(t, expected, listBuckets(t, m.bucketDir))
			for _, image := range tt.wantGone {
				require.NoFileExists(t, filepath.Join(out, image))
			}
			for _, image := range tt.wantKept {
				require.FileExists(t, filepath.Join(out, image))
			}
		})
	}
}
