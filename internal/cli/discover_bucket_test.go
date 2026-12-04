package cli

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseBucketRequest(t *testing.T) {
	tests := []struct {
		name      string
		line      string
		expected  bucketRequest
		wantError bool
	}{
		{name: "linear", line: "linear", expected: bucketRequest{mode: bucketLinear}},
		{name: "abbreviated random", line: "r", expected: bucketRequest{mode: bucketRandom}},
		{name: "spread is case-insensitive", line: "Spread", expected: bucketRequest{mode: bucketSpread}},
		{
			name:     "required and excluded sources",
			line:     "s gem.evoke -nude kreat -butt.evoke",
			expected: bucketRequest{mode: bucketSpread, require: []string{"gem", "kreat"}, exclude: []string{"nude", "butt"}},
		},
		{name: "a bare dash is ignored", line: "l -", expected: bucketRequest{mode: bucketLinear}},
		{name: "unknown mode", line: "gem", wantError: true},
		{name: "blank", line: "  ", wantError: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := parseBucketRequest(tt.line)

			require.Equal(t, tt.expected, req)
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

func TestPickBucket(t *testing.T) {
	tests := []struct {
		name     string
		images   []string
		mode     bucketMode
		expected []string
	}{
		{
			name:     "linear takes the newest bucketSize",
			images:   numberedImages([]string{"aria"}, 25),
			mode:     bucketLinear,
			expected: numberedImages([]string{"aria"}, 20),
		},
		{
			name:     "fewer than bucketSize are all taken",
			images:   numberedImages([]string{"aria"}, 3),
			mode:     bucketLinear,
			expected: numberedImages([]string{"aria"}, 3),
		},
		{
			name:   "random draws bucketSize in seeded order",
			images: numberedImages([]string{"aria"}, 25),
			mode:   bucketRandom,
			expected: []string{
				"/out/aria/aria-6.png", "/out/aria/aria-24.png", "/out/aria/aria-11.png", "/out/aria/aria-4.png",
				"/out/aria/aria-22.png", "/out/aria/aria-12.png", "/out/aria/aria-16.png", "/out/aria/aria-17.png",
				"/out/aria/aria-14.png", "/out/aria/aria-8.png", "/out/aria/aria-21.png", "/out/aria/aria-2.png",
				"/out/aria/aria-13.png", "/out/aria/aria-7.png", "/out/aria/aria-23.png", "/out/aria/aria-25.png",
				"/out/aria/aria-3.png", "/out/aria/aria-9.png", "/out/aria/aria-10.png", "/out/aria/aria-1.png",
			},
		},
		{
			name: "spread deals one per character per round",
			// 15 of aria against 3 each of beta and cara: the first three
			// rounds hold all three characters, then aria fills the rest.
			images: append(numberedImages([]string{"beta", "cara"}, 3), numberedImages([]string{"aria"}, 15)...),
			mode:   bucketSpread,
			expected: []string{
				"/out/cara/cara-2.png", "/out/beta/beta-2.png", "/out/aria/aria-13.png",
				"/out/cara/cara-1.png", "/out/beta/beta-3.png", "/out/aria/aria-11.png",
				"/out/cara/cara-3.png", "/out/beta/beta-1.png", "/out/aria/aria-1.png",
				"/out/aria/aria-14.png", "/out/aria/aria-4.png", "/out/aria/aria-10.png", "/out/aria/aria-12.png",
				"/out/aria/aria-6.png", "/out/aria/aria-9.png", "/out/aria/aria-5.png", "/out/aria/aria-15.png",
				"/out/aria/aria-3.png", "/out/aria/aria-2.png", "/out/aria/aria-7.png",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rng := rand.New(rand.NewPCG(1, 2))

			result := pickBucket(tt.images, tt.mode, rng)

			require.Equal(t, tt.expected, result)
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

// TestDiscoverModelBucketPrompt drives b, a typed line, and enter against a
// real source index, checking which images end up in the bucket.
func TestDiscoverModelBucketPrompt(t *testing.T) {
	tests := []struct {
		name     string
		line     string
		selected int
		expected map[string][]string
		wantErr  string
		wantNote string
	}{
		{
			name:     "a directory buckets every file beneath it",
			line:     "linear",
			expected: map[string][]string{"characters-001": {"aria-gem.png", "aria-kreat.png", "beta-gem.png"}},
			wantNote: "moved 3 to {buckets}/characters-001",
		},
		{
			name:     "a file buckets only its own images",
			line:     "l",
			selected: 1,
			expected: map[string][]string{"alpha-001": {"alpha.png"}},
			wantNote: "moved 1 to {buckets}/alpha-001",
		},
		{
			name:     "a required source narrows the selection",
			line:     "l gem",
			expected: map[string][]string{"characters-001": {"aria-gem.png", "beta-gem.png"}},
			wantNote: "moved 2 to {buckets}/characters-001",
		},
		{
			name:     "an excluded source removes its images",
			line:     "l -gem",
			expected: map[string][]string{"characters-001": {"aria-kreat.png"}},
			wantNote: "moved 1 to {buckets}/characters-001",
		},
		{
			name:     "nothing left to bucket",
			line:     "l gem -gem",
			expected: map[string][]string{},
			wantErr:  "no images to bucket",
		},
		{
			name:     "an unknown mode is reported",
			line:     "sideways",
			expected: map[string][]string{},
			wantErr:  `unknown bucket mode "sideways": use linear, random or spread`,
		},
		{
			name:     "a blank line cancels",
			line:     "",
			expected: map[string][]string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("EVOKE_HOME", t.TempDir())
			out := t.TempDir()
			for _, dir := range []string{"aria", "beta", "alpha"} {
				require.NoError(t, os.MkdirAll(filepath.Join(out, dir), 0o755))
			}
			writeSourceImage(t, filepath.Join(out, "aria"), "aria-gem.png", []string{"characters/aria.evoke", "pipelines/gem.evoke"}, 3*time.Minute)
			writeSourceImage(t, filepath.Join(out, "aria"), "aria-kreat.png", []string{"characters/aria.evoke", "pipelines/kreat.evoke"}, 2*time.Minute)
			writeSourceImage(t, filepath.Join(out, "beta"), "beta-gem.png", []string{"characters/beta.evoke", "pipelines/gem.evoke"}, time.Minute)
			writeSourceImage(t, filepath.Join(out, "alpha"), "alpha.png", []string{"alpha.evoke"}, time.Minute)

			m := newDiscoverModel(syntheticTree(), []sourceRoot{{Path: "/root"}}, testSourceIndex(t, out))
			m.bucketDir = filepath.Join(out, "buckets")
			require.NoError(t, os.MkdirAll(m.bucketDir, 0o755))
			m.current().idx = tt.selected

			events := []event{{key: "b"}}
			for _, r := range tt.line {
				events = append(events, event{key: string(r)})
			}
			m = discoverPress(m, append(events, event{key: "enter"})...)

			require.Equal(t, discoverBrowse, m.mode)
			require.Equal(t, tt.wantErr, m.errMsg)
			require.Equal(t, strings.ReplaceAll(tt.wantNote, "{buckets}", m.bucketDir), m.noteMsg)
			require.Equal(t, tt.expected, listBuckets(t, m.bucketDir))
		})
	}
}
