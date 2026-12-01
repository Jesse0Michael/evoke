package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jesse0michael/evoke/internal/generate"
	evoke "github.com/jesse0michael/evoke/pkg/evoke"
)

// Mesh reconstructs a source image as a textured 3D model. Inputs are optional
// and only their MESH settings are read, since the model is conditioned on the
// image alone; with none, the architecture defaults apply.
func Mesh(args []string, verbose bool) int {
	fs := flag.NewFlagSet("mesh", flag.ContinueOnError)
	fs.BoolVar(&verbose, "v", verbose, "verbose output")
	fs.BoolVar(&verbose, "verbose", verbose, "verbose output")
	var source string
	fs.StringVar(&source, "i", "", "source image to reconstruct")
	fs.StringVar(&source, "input", "", "source image to reconstruct")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	if source == "" {
		fmt.Fprintln(os.Stderr, "evoke mesh: -i is required")
		return 2
	}

	ctx := context.Background()

	s, err := settings()
	if err != nil {
		fmt.Fprintf(os.Stderr, "evoke mesh: %v\n", err)
		return 1
	}
	output := meshOutputPath(source, resolveOutputDir(s))

	gen, code := comfyClient("mesh", verbose)
	if code != 0 {
		return code
	}

	// Upload before resolving inputs so an unreadable source or an unreachable
	// backend fails before any selector is rolled.
	image, err := gen.Upload(ctx, source)
	if err != nil {
		fmt.Fprintf(os.Stderr, "evoke mesh: %v\n", err)
		return 1
	}
	fmt.Printf("%s => %s\n", source, image)

	submit := func(ctx context.Context, composition *evoke.Composition) (*generate.Result, error) {
		return gen.Mesh(ctx, composition, image, output)
	}

	if fs.NArg() == 0 {
		result, err := submit(ctx, &evoke.Composition{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "evoke mesh: %v\n", err)
			return 1
		}
		if verbose && result.Payload != "" {
			fmt.Println("=== ComfyUI Request ===")
			fmt.Println(result.Payload)
			fmt.Println()
		}
		fmt.Println(result.Message)
		return 0
	}

	return composeAndSubmit(ctx, "mesh", fs.Args(), verbose, submit, 1)
}

// meshOutputPath names a mesh after its source image: the image's directory
// relative to the image output root, then its file name without extension, so
// ill/gem/gem_00012_.png becomes ill/gem/gem_00012_ under the meshes root. A
// source outside the output root has no such directory and keeps only its name.
func meshOutputPath(source, outputDir string) string {
	stem := strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
	if outputDir == "" {
		return stem
	}

	absSource, err := filepath.Abs(source)
	if err != nil {
		return stem
	}
	absRoot, err := filepath.Abs(outputDir)
	if err != nil {
		return stem
	}
	rel, err := filepath.Rel(absRoot, filepath.Dir(absSource))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return stem
	}
	if rel == "." {
		return stem
	}
	return filepath.ToSlash(rel) + "/" + stem
}
