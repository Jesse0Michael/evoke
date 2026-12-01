package cli

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
)

// Complete outputs completion candidates for the current word.
// Called by the shell completion script via `evoke __complete <args...>`.
func Complete(args []string) int {
	// The last arg is the word being completed; preceding args give context.
	// Shell scripts pass: evoke __complete image <words...> <current>
	if len(args) < 2 {
		// Complete subcommands.
		for _, cmd := range []string{"login", "image", "edit", "paint", "mesh", "chat", "audio", "inspect", "tag", "discover", "knowledge", "push", "pull", "queue", "clear", "view", "settings", "completion"} {
			fmt.Println(cmd)
		}
		return 0
	}

	subcmd := args[0]
	// current is the word being completed (may be empty).
	current := args[len(args)-1]

	// image, chat and audio take the same inputs (selectors, paths, registry
	// refs); they differ only in flags.
	switch subcmd {
	case "image":
		return completeInputs(current, []string{"-b", "--out", "-v", "--verbose"}, false)
	case "edit", "paint":
		return completeInputs(current, []string{"-i", "--input", "-b", "-v", "--verbose"}, false)
	case "mesh":
		return completeInputs(current, []string{"-i", "--input", "-v", "--verbose"}, false)
	case "chat":
		return completeInputs(current, []string{"--stream", "--no-tui", "--new", "-v", "--verbose"}, false)
	case "audio":
		return completeInputs(current, []string{"-o", "--output", "-v", "--verbose"}, false)
	case "inspect":
		return completeInputs(current, []string{"-v", "--verbose"}, false)
	case "tag":
		return completeTag(args[1:])
	case "knowledge":
		// knowledge takes a corpus directory, not .evoke inputs.
		return completeKnowledge(current)
	case "pull":
		return completeRegistryRefs(current)
	default:
		return 0
	}
}

// completeKnowledge completes the knowledge command: directories to build from,
// plus its flags.
func completeKnowledge(current string) int {
	if strings.HasPrefix(current, "-") {
		for _, f := range []string{"-o", "--output", "--model", "--url", "--max-tokens", "--overlap", "--exclude", "-v", "--verbose"} {
			if strings.HasPrefix(f, current) {
				fmt.Println(f)
			}
		}
		return 0
	}
	return completeDirs(current)
}

// completeDirs lists directories matching the partial path.
func completeDirs(prefix string) int {
	dir := "."
	if i := strings.LastIndex(prefix, "/"); i >= 0 {
		dir = prefix[:i+1]
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		name := e.Name() + "/"
		if dir != "." || strings.HasPrefix(prefix, "./") {
			name = dir + e.Name() + "/"
		}
		if strings.HasPrefix(name, prefix) {
			fmt.Println(name)
		}
	}
	return 0
}

// completeInputs outputs completion candidates for commands that compose .evoke
// inputs: registry references, local paths, the given flags, or index tags
// and file names. filesOnly restricts the default case to file names only —
// evoke tag names one specific file, and a tag-selector suggestion usually
// resolves to several, which would just error as ambiguous.
func completeInputs(current string, flags []string, filesOnly bool) int {
	// Registry references.
	if strings.HasPrefix(current, "@") {
		return completeRegistryRefs(current)
	}

	// Local paths (starts with ./ or ../ or /).
	if strings.HasPrefix(current, "./") || strings.HasPrefix(current, "../") || strings.HasPrefix(current, "/") {
		return completeLocalPaths(current)
	}

	// Flags.
	if strings.HasPrefix(current, "-") {
		for _, f := range flags {
			if strings.HasPrefix(f, current) {
				fmt.Println(f)
			}
		}
		return 0
	}

	if filesOnly {
		return completeFileNames(current)
	}

	// Default: complete tags and file names from the index.
	return completeTags(current)
}

// completeTags queries the index.db for all known tags and file names matching the prefix.
func completeTags(prefix string) int {
	idx, err := openDefaultIndex()
	if err != nil {
		return 0 // silently fail — don't break the shell
	}
	defer func() { _ = idx.Close() }()

	// If prefix contains "+", complete the last segment as a tag only.
	var tagPrefix string
	var base string
	if i := strings.LastIndex(prefix, "+"); i >= 0 {
		base = prefix[:i+1]
		tagPrefix = prefix[i+1:]
	} else {
		tagPrefix = prefix
	}

	tags, err := idx.allTags(context.Background(), tagPrefix)
	if err != nil {
		return 0
	}

	for _, tag := range tags {
		fmt.Println(base + tag)
	}

	// Also suggest file names (as local path completions) when not in multi-tag mode.
	if base == "" {
		if err := printFileNames(idx, tagPrefix); err != nil {
			return 0
		}
	}

	return 0
}

// completeFileNames queries the index.db for file names matching the prefix,
// with no tag-selector suggestions.
func completeFileNames(prefix string) int {
	idx, err := openDefaultIndex()
	if err != nil {
		return 0 // silently fail — don't break the shell
	}
	defer func() { _ = idx.Close() }()

	if err := printFileNames(idx, prefix); err != nil {
		return 0
	}
	return 0
}

// printFileNames prints every indexed file name matching prefix as a
// completion candidate, suffixed with .evoke.
func printFileNames(idx *sqliteIndex, prefix string) error {
	names, err := idx.allFileNames(context.Background(), prefix)
	if err != nil {
		return err
	}
	for _, name := range names {
		fmt.Println(name + ".evoke")
	}
	return nil
}

// completeTag completes the tag command: its subcommand (add/remove/list),
// then a target position completed like any other .evoke input — but file
// names only, never bare tag strings — then (for add/remove) a tag-name
// position completed against every tag already recorded in tags.json.
func completeTag(words []string) int {
	current := words[len(words)-1]
	prior := words[:len(words)-1]

	if len(prior) == 0 {
		for _, sub := range []string{"add", "remove", "list"} {
			if strings.HasPrefix(sub, current) {
				fmt.Println(sub)
			}
		}
		return 0
	}

	if len(prior) == 1 {
		return completeInputs(current, []string{"-v", "--verbose"}, true)
	}

	// add/remove take one or more tag names; list takes none.
	if prior[0] == "add" || prior[0] == "remove" {
		return completeKnownTags(current)
	}
	return 0
}

// completeKnownTags lists every distinct tag already recorded in tags.json.
func completeKnownTags(prefix string) int {
	t, err := tags()
	if err != nil {
		return 0
	}

	seen := make(map[string]bool)
	for _, list := range t.Files {
		for _, tag := range list {
			seen[tag] = true
		}
	}
	names := make([]string, 0, len(seen))
	for tag := range seen {
		names = append(names, tag)
	}
	sort.Strings(names)
	for _, tag := range names {
		if strings.HasPrefix(tag, prefix) {
			fmt.Println(tag)
		}
	}
	return 0
}

// completeRegistryRefs lists registry references from the manifest.
func completeRegistryRefs(prefix string) int {
	m, err := manifest()
	if err != nil {
		return 0
	}
	for ref := range m.Artifacts {
		if strings.HasPrefix(ref, prefix) {
			fmt.Println(ref)
		}
	}
	return 0
}

// completeLocalPaths lists .evoke files matching the partial path.
func completeLocalPaths(prefix string) int {
	dir := "."
	if i := strings.LastIndex(prefix, "/"); i >= 0 {
		dir = prefix[:i+1]
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}

	for _, e := range entries {
		name := dir + e.Name()
		if e.IsDir() {
			name += "/"
		}
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		if e.IsDir() || strings.HasSuffix(e.Name(), ".evoke") {
			fmt.Println(name)
		}
	}
	return 0
}
