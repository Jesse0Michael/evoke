package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jesse0michael/evoke/internal/client"
	"github.com/jesse0michael/evoke/internal/generate"
	"github.com/jesse0michael/evoke/internal/generate/comfyui"
	evoke "github.com/jesse0michael/evoke/pkg/evoke"
	"github.com/kelseyhightower/envconfig"
)

type generateConfig struct {
	ComfyURL string `envconfig:"COMFY_URL" default:"http://127.0.0.1:8188"`
}

// externalBackend is an optional hook a local, untracked file may set during init.
var externalBackend func(ctx context.Context, composition *evoke.Composition) (gen generate.Generator, claimed bool, err error)

// Image resolves inputs (selectors, local paths, registry references),
// merges the selected .evoke documents, and submits the result to ComfyUI.
func Image(args []string, verbose bool) int {
	fs := flag.NewFlagSet("image", flag.ContinueOnError)
	fs.BoolVar(&verbose, "v", verbose, "verbose output")
	fs.BoolVar(&verbose, "verbose", verbose, "verbose output")
	batch := fs.Int("b", 1, "number of images to generate")
	out := fs.String("out", "", "wait for each image and download it into this directory")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	if *batch < 1 {
		fmt.Fprintln(os.Stderr, "evoke image: -b must be at least 1")
		return 2
	}

	ctx := context.Background()

	gen, code := comfyClient("image", verbose)
	if code != 0 {
		return code
	}

	return composeAndSubmit(ctx, "image", fs.Args(), verbose, func(ctx context.Context, composition *evoke.Composition) (*generate.Result, error) {
		if externalBackend != nil {
			if extGen, claimed, err := externalBackend(ctx, composition); claimed {
				if err != nil {
					return nil, err
				}
				if *out != "" {
					return nil, fmt.Errorf("--out needs a ComfyUI generation")
				}
				return extGen.Generate(ctx, composition)
			}
		}
		result, err := gen.Generate(ctx, composition)
		if err != nil || *out == "" {
			return result, err
		}
		paths, err := downloadSaved(ctx, gen, result.PromptID, *out)
		if err != nil {
			return nil, err
		}
		for _, p := range paths {
			result.Message += "\n" + savedPrefix + p
		}
		return result, nil
	}, *batch)
}

// savedPrefix marks each line --out prints for a downloaded image, so a caller
// reading the output can find the files among the resolution trace.
const savedPrefix = "saved: "

// savedPollInterval is how often --out checks whether a generation finished.
const savedPollInterval = time.Second

// downloadSaved waits for a generation to finish and writes every image its
// Image Saver produced into dir, returning the paths written.
func downloadSaved(ctx context.Context, gen *comfyui.Client, promptID, dir string) ([]string, error) {
	if promptID == "" {
		return nil, fmt.Errorf("--out needs a ComfyUI prompt id")
	}
	outputs, err := gen.AwaitSaved(ctx, promptID, savedPollInterval)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create %s: %w", dir, err)
	}
	paths := make([]string, 0, len(outputs))
	for _, o := range outputs {
		data, err := gen.Download(ctx, o)
		if err != nil {
			return nil, err
		}
		path, err := filepath.Abs(filepath.Join(dir, filepath.Base(o.Filename)))
		if err != nil {
			return nil, fmt.Errorf("failed to resolve output path: %w", err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return nil, fmt.Errorf("failed to write %s: %w", path, err)
		}
		paths = append(paths, path)
	}
	return paths, nil
}

// savedPaths reads the files an `evoke image --out` run downloaded out of
// everything it printed.
func savedPaths(out string) []string {
	var paths []string
	for line := range strings.SplitSeq(out, "\n") {
		if p, ok := strings.CutPrefix(strings.TrimSpace(line), savedPrefix); ok {
			paths = append(paths, p)
		}
	}
	return paths
}

// runEvokeSelf runs one of this CLI's own subcommands as a child process and
// returns everything it printed. Both the viewer and the chat session generate
// images this way rather than calling the command in process: these commands
// write their resolution trace to stdout, which would land in the middle of an
// absolutely-positioned frame or an alt-screen UI, and a child's output can
// simply be captured instead. os.Executable is the binary actually running, so
// a session started from ./bin does not silently drive a different evoke on PATH.
//
// Stdin stays nil for the same reason chafa's does — a child that inherits the
// terminal swallows the keystrokes typed while it runs. Leaving it nil points it
// at the null device.
func runEvokeSelf(ctx context.Context, args []string) (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("failed to locate the evoke binary: %w", err)
	}

	child := exec.CommandContext(ctx, self, args...)
	var out bytes.Buffer
	child.Stdout, child.Stderr = &out, &out
	if err := child.Run(); err != nil {
		if text := strings.TrimSpace(out.String()); text != "" {
			return "", fmt.Errorf("%s", text)
		}
		return "", fmt.Errorf("evoke %s: %w", args[0], err)
	}
	return out.String(), nil
}

// resolveLocalPathDoc reads, parses, and validates a local .evoke file.
func resolveLocalPathDoc(raw string) (*evoke.Document, error) {
	path, err := resolveLocalFilePath(raw)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", path, err)
	}
	doc, err := evoke.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	doc.Source = path
	if err := evoke.Validate(doc); err != nil {
		return nil, fmt.Errorf("validation failed for %s: %w", path, err)
	}
	return doc, nil
}

// resolveLocalPathWithIndex tries to resolve a local path, falling back to the index by filename.
func resolveLocalPathWithIndex(ctx context.Context, raw string, idx *sqliteIndex) (*evoke.Document, string, error) {
	doc, err := resolveLocalPathDoc(raw)
	if err == nil {
		path, _ := resolveLocalFilePath(raw)
		return doc, path, nil
	}

	// Fall back to index lookup by filename (bare name like "ill.evoke").
	if idx == nil {
		return nil, "", err
	}
	name := strings.TrimSuffix(filepath.Base(raw), ".evoke")
	indexPath, findErr := idx.findByName(ctx, name)
	if findErr != nil {
		return nil, "", err // return original error
	}

	data, readErr := os.ReadFile(indexPath)
	if readErr != nil {
		return nil, "", fmt.Errorf("failed to read %s: %w", indexPath, readErr)
	}
	doc, parseErr := evoke.Parse(data)
	if parseErr != nil {
		return nil, "", fmt.Errorf("failed to parse %s: %w", indexPath, parseErr)
	}
	doc.Source = indexPath
	if valErr := evoke.Validate(doc); valErr != nil {
		return nil, "", fmt.Errorf("validation failed for %s: %w", indexPath, valErr)
	}
	return doc, indexPath, nil
}

// resolveRegistryRef resolves a @namespace/name reference through the manifest and library.
// It pulls from the registry if the artifact is not locally available.
func resolveRegistryRef(ctx context.Context, ci classifiedInput, manifest *Manifest, settings *Settings) (*evoke.Document, bool, error) {
	if err := validateRegistrySlug(ci.Namespace); err != nil {
		return nil, false, fmt.Errorf("invalid registry reference %q: %w", ci.Raw, err)
	}
	if err := validateRegistrySlug(ci.Name); err != nil {
		return nil, false, fmt.Errorf("invalid registry reference %q: %w", ci.Raw, err)
	}

	homeDir, err := home()
	if err != nil {
		return nil, false, err
	}

	libPath := libraryPath(homeDir, ci.Namespace, ci.Name)

	// Check manifest for existing entry.
	if art, ok := manifest.Artifacts[ci.Raw]; ok {
		fullPath := art.File
		if !filepath.IsAbs(fullPath) {
			fullPath = homeDir + "/" + fullPath
		}
		data, err := os.ReadFile(fullPath)
		if err == nil {
			doc, err := evoke.Parse(data)
			if err != nil {
				return nil, false, fmt.Errorf("failed to parse library file %s: %w", fullPath, err)
			}
			doc.Source = ci.Raw
			if err := evoke.Validate(doc); err != nil {
				return nil, false, fmt.Errorf("validation failed for library file %s: %w", fullPath, err)
			}
			return doc, false, nil
		}
		// File missing from library — fall through to pull.
	}

	// Pull from registry.
	registryURL := settings.Registry
	if registryURL == "" {
		registryURL = "http://localhost:8080"
	}

	doc, sha, err := pullFromRegistry(ctx, registryURL, ci.Namespace, ci.Name, libPath)
	if err != nil {
		return nil, false, fmt.Errorf("failed to pull %s: %w", ci.Raw, err)
	}

	// Update manifest.
	relPath := "library/" + ci.Namespace + "/" + ci.Name + ".evoke"
	manifest.Artifacts[ci.Raw] = Artifact{
		File:     relPath,
		Registry: registryURL,
		Revision: "latest",
		SHA256:   sha,
	}

	return doc, true, nil
}

// pullFromRegistry downloads a .evoke file from the registry and writes it to the library.
func pullFromRegistry(ctx context.Context, registryURL, namespace, name, libPath string) (*evoke.Document, string, error) {
	c, err := client.NewClient(registryURL)
	if err != nil {
		return nil, "", fmt.Errorf("failed to create registry client: %w", err)
	}

	// List versions to find the latest.
	listResp, err := c.ListVersions(ctx, namespace, name)
	if err != nil {
		return nil, "", fmt.Errorf("failed to list versions: %w", err)
	}
	defer func() { _ = listResp.Body.Close() }()

	if listResp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("registry returned %s for %s/%s", listResp.Status, namespace, name)
	}

	parsed, err := client.ParseListVersionsResponse(listResp)
	if err != nil {
		return nil, "", fmt.Errorf("failed to parse version list: %w", err)
	}
	versions := parsed.GetJSON200()
	if versions == nil || len(versions.Versions) == 0 {
		return nil, "", fmt.Errorf("no versions found for %s/%s", namespace, name)
	}

	// Get the latest version (highest version number).
	latest := versions.Versions[0]
	for _, v := range versions.Versions[1:] {
		if v.Version > latest.Version {
			latest = v
		}
	}

	// Pull the version content.
	getResp, err := c.GetVersion(ctx, namespace, name, latest.Version)
	if err != nil {
		return nil, "", fmt.Errorf("failed to get version: %w", err)
	}
	defer func() { _ = getResp.Body.Close() }()

	if getResp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("registry returned %s for version %d", getResp.Status, latest.Version)
	}

	data, err := io.ReadAll(getResp.Body)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read version content: %w", err)
	}

	// Parse and validate before writing.
	doc, err := evoke.Parse(data)
	if err != nil {
		return nil, "", fmt.Errorf("failed to parse pulled content: %w", err)
	}
	doc.Source = namespace + "/" + name
	if err := evoke.Validate(doc); err != nil {
		return nil, "", fmt.Errorf("validation failed for pulled content: %w", err)
	}

	// Calculate SHA-256.
	h := sha256.Sum256(data)
	sha := hex.EncodeToString(h[:])

	// Write to library.
	if err := os.MkdirAll(filepath.Dir(libPath), 0o755); err != nil {
		return nil, "", fmt.Errorf("failed to create library directory: %w", err)
	}
	if err := os.WriteFile(libPath, data, 0o644); err != nil {
		return nil, "", fmt.Errorf("failed to write library file: %w", err)
	}

	return doc, sha, nil
}

// resolveSelector resolves a tag/declaration selector through the index and cwd,
// choosing one of the matching files.
func resolveSelector(ctx context.Context, raw string, idx *sqliteIndex, roots []sourceRoot, affinityTags []string) (*evoke.Document, string, error) {
	candidates, sel, err := selectorCandidates(ctx, raw, idx, roots)
	if err != nil {
		return nil, "", err
	}
	return pickCandidate(candidates, sel, raw, affinityTags, idx, ctx, roots)
}

// selectorCandidates resolves a selector to every .evoke file that matches it,
// erroring if none do.
func selectorCandidates(ctx context.Context, raw string, idx *sqliteIndex, roots []sourceRoot) ([]indexCandidate, evoke.Selector, error) {
	candidates, sel, err := candidatesForSelector(ctx, raw, idx, roots)
	if err != nil {
		return nil, sel, err
	}
	if len(candidates) == 0 {
		return nil, sel, fmt.Errorf("no files match selector %q", raw)
	}
	return candidates, sel, nil
}

// candidatesForSelector resolves a selector to every .evoke file that matches
// it, refreshing the index once when the first lookup finds nothing. It never
// errors on an empty result, leaving that to the caller (generate's
// selectorCandidates wants an error immediately; inspect wants to report "no
// matches" itself).
func candidatesForSelector(ctx context.Context, raw string, idx *sqliteIndex, roots []sourceRoot) ([]indexCandidate, evoke.Selector, error) {
	sel, err := evoke.ParseSelector(raw)
	if err != nil {
		return nil, sel, err
	}

	candidates, err := candidatesMatchingSelector(ctx, sel, idx, roots)
	if err != nil {
		return nil, sel, err
	}

	if len(candidates) == 0 {
		// Refresh and retry once.
		for _, root := range roots {
			if _, refreshErr := idx.refreshRoot(ctx, root); refreshErr != nil {
				fmt.Fprintf(os.Stderr, "warning: failed to refresh %s: %v\n", root.Path, refreshErr)
			}
		}
		candidates, err = candidatesMatchingSelector(ctx, sel, idx, roots)
		if err != nil {
			return nil, sel, fmt.Errorf("index lookup failed after refresh: %w", err)
		}
	}

	return candidates, sel, nil
}

// candidatesMatchingSelector resolves every file whose effective tag set —
// its parsed TAGS block, the implicit filename tag, and any local override
// recorded by `evoke tag add` (tags.json) — satisfies the selector. Each
// requested tag is resolved independently against the index, the working
// directory, and tags.json, and the per-tag results are intersected, so a
// selector mixing a native and an override tag ("nurse+fav") matches a file
// carrying one of each; a selector is otherwise unaware of which store a tag
// came from.
func candidatesMatchingSelector(ctx context.Context, sel evoke.Selector, idx *sqliteIndex, roots []sourceRoot) ([]indexCandidate, error) {
	sets := make([][]indexCandidate, 0, len(sel.Tags))
	for _, tag := range sel.Tags {
		tagSel := evoke.Selector{Tags: []string{tag}}
		matches, err := idx.find(ctx, roots, tagSel.Tags)
		if err != nil {
			return nil, fmt.Errorf("index lookup failed: %w", err)
		}
		matches = append(matches, findInCwd(tagSel)...)
		matches = append(matches, overrideCandidatesForTag(tag, roots)...)
		sets = append(sets, deduplicateCandidates(matches))
	}
	return intersectCandidates(sets), nil
}

// intersectCandidates returns the candidates present, by path, in every set.
func intersectCandidates(sets [][]indexCandidate) []indexCandidate {
	if len(sets) == 0 {
		return nil
	}
	counts := make(map[string]int)
	byPath := make(map[string]indexCandidate)
	for _, set := range sets {
		seen := make(map[string]bool, len(set))
		for _, c := range set {
			if seen[c.Path] {
				continue
			}
			seen[c.Path] = true
			counts[c.Path]++
			byPath[c.Path] = c
		}
	}
	var result []indexCandidate
	for path, count := range counts {
		if count == len(sets) {
			result = append(result, byPath[path])
		}
	}
	return result
}

// overrideCandidatesForTag returns files whose local tag association — set by
// `evoke tag add` and stored in tags.json rather than the file itself (see
// Tags in home.go) — carries tag, resolved back to a path the same way tag.go
// keyed it: root-relative, or a bare basename for a file outside every root.
// A selector doesn't care whether a tag came from the file's own TAGS block
// or from here, so these are unioned with native matches.
func overrideCandidatesForTag(tag string, roots []sourceRoot) []indexCandidate {
	t, err := tags()
	if err != nil {
		return nil
	}
	var candidates []indexCandidate
	for key, fileTags := range t.Files {
		if !containsTagFold(fileTags, tag) {
			continue
		}
		path, rootPath, ok := resolveOverrideKey(key, roots)
		if !ok {
			continue
		}
		candidates = append(candidates, indexCandidate{
			Path:         path,
			RelativePath: key,
			Name:         filepath.Base(key),
			RootPath:     rootPath,
		})
	}
	return candidates
}

// overrideTagsFor returns path's tags.json tags, lowercased to match the case
// selectors and native tags are compared in.
func overrideTagsFor(path string, roots []sourceRoot) []string {
	t, err := tags()
	if err != nil {
		return nil
	}
	raw := t.Files[rootRelativeKey(path, roots)]
	lowered := make([]string, len(raw))
	for i, tag := range raw {
		lowered[i] = strings.ToLower(tag)
	}
	return lowered
}

// containsTagFold reports whether tags contains tag, case-insensitively —
// local tags are typed ad hoc at the CLI rather than authored under the style
// guide's lowercase convention, so matching them is lenient.
func containsTagFold(tags []string, tag string) bool {
	for _, t := range tags {
		if strings.EqualFold(t, tag) {
			return true
		}
	}
	return false
}

// resolveOverrideKey resolves a tags.json key back to a file on disk: a
// root-relative path under one of roots, or a bare basename in the working
// directory for a file tagged outside every root — the same fallback
// rootRelativeKey uses when keying it.
func resolveOverrideKey(key string, roots []sourceRoot) (path, rootPath string, ok bool) {
	for _, root := range roots {
		candidate := filepath.Join(root.Path, key)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, root.Path, true
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		candidate := filepath.Join(cwd, key)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, "", true
		}
	}
	return "", "", false
}

// pickCandidate selects a candidate (weighted by affinity tag overlap if provided),
// reads/parses/validates it, and confirms it matches.
func pickCandidate(candidates []indexCandidate, sel evoke.Selector, raw string, affinityTags []string, idx *sqliteIndex, ctx context.Context, roots []sourceRoot) (*evoke.Document, string, error) {
	candidates = preferNameMatches(candidates, sel)

	var chosen indexCandidate
	if len(candidates) == 1 {
		chosen = candidates[0]
	} else if len(affinityTags) == 0 || idx == nil {
		chosen = candidates[rand.IntN(len(candidates))]
	} else {
		chosen = pickByAffinity(ctx, candidates, affinityTags, idx)
	}

	return loadCandidate(chosen, sel, raw, roots)
}

// loadCandidate reads, parses, and validates a chosen file, applying the
// implicit base-name tag the indexer adds and any local tags.json override,
// and confirming the file still matches the selector it was found by.
func loadCandidate(chosen indexCandidate, sel evoke.Selector, raw string, roots []sourceRoot) (*evoke.Document, string, error) {
	data, err := os.ReadFile(chosen.Path)
	if err != nil {
		return nil, "", fmt.Errorf("selected file %s is no longer accessible: %w", chosen.Path, err)
	}

	doc, err := evoke.Parse(data)
	if err != nil {
		return nil, "", fmt.Errorf("failed to parse %s: %w", chosen.Path, err)
	}
	doc.Source = chosen.Path
	if err := evoke.Validate(doc); err != nil {
		return nil, "", fmt.Errorf("validation failed for %s: %w", chosen.Path, err)
	}

	// Add filename (without extension) as an implicit tag, matching what the indexer does.
	baseName := strings.ToLower(strings.TrimSuffix(chosen.Name, ".evoke"))
	if baseName != "" && !containsTag(doc.Metadata.Tags, baseName) {
		doc.Metadata.Tags = append(doc.Metadata.Tags, baseName)
	}
	for _, tag := range overrideTagsFor(chosen.Path, roots) {
		if !containsTag(doc.Metadata.Tags, tag) {
			doc.Metadata.Tags = append(doc.Metadata.Tags, tag)
		}
	}

	if !evoke.MatchSelector(doc, sel) {
		return nil, "", fmt.Errorf("selected file %s no longer matches selector %q (file may have changed)", chosen.Path, raw)
	}

	return doc, chosen.Path, nil
}

// preferNameMatches narrows candidates to those whose base name is exactly the
// requested tag, so a file named for the tag outranks files that merely carry it
// as a tag: asking for "sumi" resolves sumi.evoke rather than rolling among
// sumi.evoke, sumi-winter.evoke, and sumi-beach.evoke. This outranks affinity
// because a base name is the caller naming the file, not a heuristic about which
// file goes with the others.
//
// Multi-tag selectors are left alone: no file is named "sumi+winter", so
// matching one tag of several would let a single-facet file beat one that
// genuinely carries every requested tag.
func preferNameMatches(candidates []indexCandidate, sel evoke.Selector) []indexCandidate {
	if len(candidates) < 2 || len(sel.Tags) != 1 {
		return candidates
	}

	var named []indexCandidate
	for _, c := range candidates {
		// Index candidates carry an extension-less name, cwd candidates keep it.
		if strings.ToLower(strings.TrimSuffix(c.Name, ".evoke")) == sel.Tags[0] {
			named = append(named, c)
		}
	}
	if len(named) == 0 {
		return candidates
	}
	return named
}

// pickByAffinity selects a candidate by tag overlap with the files already
// resolved for this composition, rolling among ties.
func pickByAffinity(ctx context.Context, candidates []indexCandidate, affinityTags []string, idx *sqliteIndex) indexCandidate {
	affinitySet := make(map[string]bool, len(affinityTags))
	for _, t := range affinityTags {
		affinitySet[t] = true
	}

	return pickTopAffinity(candidates, affinitySet, func(c indexCandidate) []string {
		tags, err := idx.tagsForFile(ctx, c.Path)
		if err != nil {
			return nil
		}
		return tags
	})
}

// pickTopAffinity scores each candidate by how many affinity tags it carries
// and rolls among the highest scorers, so a file sharing a broad tag (a
// franchise) loses to one that also shares a specific tag (the character it
// was made for). Candidates sharing nothing are excluded entirely, unless no
// candidate shares anything, in which case the roll covers them all.
func pickTopAffinity(candidates []indexCandidate, affinity map[string]bool, tagsFor func(indexCandidate) []string) indexCandidate {
	best := 0
	var top []indexCandidate
	for _, c := range candidates {
		score := 0
		for _, t := range tagsFor(c) {
			if affinity[t] {
				score++
			}
		}
		switch {
		case score == 0 || score < best:
			continue
		case score > best:
			best = score
			top = []indexCandidate{c}
		default:
			top = append(top, c)
		}
	}

	if len(top) == 0 {
		return candidates[rand.IntN(len(candidates))]
	}
	return top[rand.IntN(len(top))]
}

// findInCwd checks .evoke files in the immediate working directory against a selector.
func findInCwd(sel evoke.Selector) []indexCandidate {
	cwd, err := os.Getwd()
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(cwd)
	if err != nil {
		return nil
	}
	var candidates []indexCandidate
	for _, e := range entries {
		if e.IsDir() || !e.Type().IsRegular() || filepath.Ext(e.Name()) != ".evoke" {
			continue
		}
		path := filepath.Join(cwd, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		doc, err := evoke.Parse(data)
		if err != nil {
			continue
		}
		baseName := strings.ToLower(strings.TrimSuffix(e.Name(), ".evoke"))
		if baseName != "" && !containsTag(doc.Metadata.Tags, baseName) {
			doc.Metadata.Tags = append(doc.Metadata.Tags, baseName)
		}
		if !evoke.MatchSelector(doc, sel) {
			continue
		}
		candidates = append(candidates, indexCandidate{
			Path:         path,
			RelativePath: e.Name(),
			Name:         e.Name(),
			RootPath:     cwd,
		})
	}
	return candidates
}

func containsTag(tags []string, tag string) bool {
	for _, t := range tags {
		if t == tag {
			return true
		}
	}
	return false
}

// deduplicateCandidates removes duplicate candidates by file path.
func deduplicateCandidates(candidates []indexCandidate) []indexCandidate {
	seen := make(map[string]bool, len(candidates))
	result := make([]indexCandidate, 0, len(candidates))
	for _, c := range candidates {
		if seen[c.Path] {
			continue
		}
		seen[c.Path] = true
		result = append(result, c)
	}
	return result
}

// comfyClient builds the ComfyUI client from the environment, reporting under
// the calling command's name. The int is the process exit code on failure.
func comfyClient(cmd string, verbose bool) (*comfyui.Client, int) {
	var cfg generateConfig
	if err := envconfig.Process("", &cfg); err != nil {
		fmt.Fprintf(os.Stderr, "evoke %s: %v\n", cmd, err)
		return nil, 1
	}

	gen := comfyui.New(cfg.ComfyURL)
	gen.Verbose = verbose
	return gen, 0
}

// composeAndSubmit resolves inputs, merges one composition per generation, and
// hands each to submit. It is the whole body `image` and `edit` share — the two
// commands differ only in what the backend is asked to do with a composition,
// so selector resolution, batching, and xall enumeration are defined once.
func composeAndSubmit(ctx context.Context, cmd string, rawArgs []string, verbose bool, submit func(context.Context, *evoke.Composition) (*generate.Result, error), batch int) int {
	// Classify all args and extract the xN batch count and xall enumeration marker.
	var classified []classifiedInput
	for _, raw := range rawArgs {
		classified = append(classified, classifyInput(raw))
	}
	classified, inlineBatch, enumerate := extractBatch(classified)
	if inlineBatch > 0 {
		batch = inlineBatch
	}

	inputArgs := make([]string, 0, len(classified))
	for _, ci := range classified {
		inputArgs = append(inputArgs, ci.Raw)
	}

	if len(inputArgs) == 0 {
		fmt.Fprintf(os.Stderr, "evoke %s: at least one input is required\n", cmd)
		return 2
	}

	settings, err := settings()
	if err != nil {
		fmt.Fprintf(os.Stderr, "evoke %s: %v\n", cmd, err)
		return 1
	}

	manifest, err := manifest()
	if err != nil {
		fmt.Fprintf(os.Stderr, "evoke %s: %v\n", cmd, err)
		return 1
	}

	// Resolve inputs (local paths, registry refs, literals, selectors) through
	// the shared resolution pipeline.
	res, err := prepareResolution(ctx, inputArgs, settings, manifest, verbose)
	if err != nil {
		fmt.Fprintf(os.Stderr, "evoke %s: %v\n", cmd, err)
		return 1
	}
	defer func() { _ = res.Close() }()

	if res.manifestChanged {
		if err := saveManifest(manifest); err != nil {
			fmt.Fprintf(os.Stderr, "evoke %s: failed to save manifest: %v\n", cmd, err)
			return 1
		}
	}

	// By default every generation re-resolves selectors in CLI order, re-rolling
	// random picks for variety. With xall the selector picks are enumerated up
	// front instead, and the batch count becomes a per-combination multiplier.
	total := batch
	docsFor := func(int) ([]*evoke.Document, error) { return res.documents(ctx) }

	if enumerate {
		variants, err := res.variants(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "evoke %s: %v\n", cmd, err)
			return 1
		}
		total = len(variants) * batch
		docsFor = func(i int) ([]*evoke.Document, error) { return res.documentsFor(variants[i/batch]) }
	}

	for i := range total {
		if total > 1 {
			fmt.Printf("\n--- batch %d/%d ---\n", i+1, total)
		}

		docs, err := docsFor(i)
		if err != nil {
			fmt.Fprintf(os.Stderr, "evoke %s: %v\n", cmd, err)
			return 1
		}

		fmt.Println()

		composition := evoke.Merge(docs)
		composition.Inputs = sanitizeSources(inputArgs, res.roots)
		composition.Sources = sanitizeSources(composition.Sources, res.roots)

		if verbose {
			fmt.Println("=== Composition ===")
			fmt.Println(evoke.Render(composition))
		}

		result, err := submit(ctx, composition)
		if err != nil {
			fmt.Fprintf(os.Stderr, "evoke %s: %v\n", cmd, err)
			return 1
		}

		if verbose && result.Payload != "" {
			fmt.Println("=== ComfyUI Request ===")
			fmt.Println(result.Payload)
			fmt.Println()
		}

		fmt.Println(result.Message)
	}

	return 0
}
