package cli

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMeshOutputPath(t *testing.T) {
	tests := []struct {
		name      string
		source    string
		outputDir string
		expected  string
	}{
		{
			name:      "an image under the output root keeps its directory",
			source:    "/out/images/test-cast/test-character/test-image_00012_.png",
			outputDir: "/out/images",
			expected:  "test-cast/test-character/test-image_00012_",
		},
		{
			name:      "an image at the output root keeps only its name",
			source:    "/out/images/test-image.png",
			outputDir: "/out/images",
			expected:  "test-image",
		},
		{
			name:      "an image outside the output root keeps only its name",
			source:    "/elsewhere/test-character/test-image.png",
			outputDir: "/out/images",
			expected:  "test-image",
		},
		{
			name:      "a sibling directory sharing the root's prefix is outside it",
			source:    "/out/images-old/test-image.png",
			outputDir: "/out/images",
			expected:  "test-image",
		},
		{
			name:      "no output root keeps only the name",
			source:    "/out/images/test-character/test-image.png",
			outputDir: "",
			expected:  "test-image",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.expected, meshOutputPath(tt.source, tt.outputDir))
		})
	}
}
