package comic

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

func TestRowWidths(t *testing.T) {
	tests := []struct {
		name     string
		n        int
		wide     bool
		expected [][]float64
	}{
		{name: "one panel", n: 1, wide: true, expected: [][]float64{{1}}},
		{name: "wide art stacks", n: 2, wide: true, expected: [][]float64{{1}, {1}}},
		{name: "tall art sits side by side", n: 2, wide: false, expected: [][]float64{{0.55, 0.45}}},
		{name: "three wide: a strip over a pair", n: 3, wide: true, expected: [][]float64{{1}, {0.58, 0.42}}},
		{name: "three tall: one row", n: 3, wide: false, expected: [][]float64{{0.36, 0.3, 0.34}}},
		{name: "four: rows of alternating widths", n: 4, wide: true, expected: [][]float64{{0.58, 0.42}, {0.42, 0.58}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.expected, rowWidths(tt.n, tt.wide))
		})
	}
}

func TestLayout(t *testing.T) {
	tests := []struct {
		name      string
		n         int
		art       image.Rectangle
		wantQuads []quad
		wantSize  image.Point
		wantWidth int
	}{
		{
			name:      "a lone panel is a rectangle",
			n:         1,
			art:       image.Rect(0, 0, 100, 50),
			wantQuads: []quad{{{8, 8}, {108, 8}, {108, 58}, {8, 58}}},
			wantSize:  image.Pt(116, 66),
			wantWidth: 100,
		},
		{
			name: "wide art stacks, banner height, along a tilted boundary",
			n:    2,
			art:  image.Rect(0, 0, 100, 50),
			wantQuads: []quad{
				{{8, 8}, {108, 8}, {108, 39.75}, {8, 36.25}},
				{{8, 44.25}, {108, 47.75}, {108, 76}, {8, 76}},
			},
			wantSize:  image.Pt(116, 84),
			wantWidth: 100,
		},
		{
			name: "tall art sits side by side across a leaning divider",
			n:    2,
			art:  image.Rect(0, 0, 50, 100),
			wantQuads: []quad{
				{{8, 8}, {58.68, 8}, {67.32, 116}, {8, 116}},
				{{66.68, 8}, {116, 8}, {116, 116}, {75.32, 116}},
			},
			wantSize:  image.Pt(124, 124),
			wantWidth: 50,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			quads, size, width := layout(tt.n, tt.art)

			// Corners are float arithmetic; compare them to the hundredth.
			for i := range quads {
				for j := range quads[i] {
					quads[i][j] = vec{math.Round(quads[i][j].x*100) / 100, math.Round(quads[i][j].y*100) / 100}
				}
			}
			require.Equal(t, tt.wantQuads, quads)
			require.Equal(t, tt.wantSize, size)
			require.Equal(t, tt.wantWidth, width)
		})
	}
}

func TestCropToFill(t *testing.T) {
	tests := []struct {
		name     string
		src      image.Rectangle
		cell     image.Point
		expected image.Rectangle
	}{
		{
			name:     "same shape: the whole image",
			src:      image.Rect(0, 0, 800, 1200),
			cell:     image.Pt(400, 600),
			expected: image.Rect(0, 0, 800, 1200),
		},
		{
			name:     "wider source: centered horizontally",
			src:      image.Rect(0, 0, 1200, 600),
			cell:     image.Pt(600, 600),
			expected: image.Rect(300, 0, 900, 600),
		},
		{
			name:     "taller source: biased toward the top",
			src:      image.Rect(0, 0, 600, 1400),
			cell:     image.Pt(600, 600),
			expected: image.Rect(0, 200, 600, 800),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.expected, cropToFill(tt.src, tt.cell))
		})
	}
}

func TestWrap(t *testing.T) {
	f, err := parsedFont()
	require.NoError(t, err)
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 20, DPI: 72, Hinting: font.HintingFull})
	require.NoError(t, err)
	defer func() { _ = face.Close() }()

	tests := []struct {
		name     string
		text     string
		width    int
		expected []string
	}{
		{name: "fits on one line", text: "You came.", width: 400, expected: []string{"You came."}},
		{name: "breaks between words", text: "I didn't think you would", width: 120, expected: []string{"I didn't think", "you would"}},
		{name: "a word wider than the line stands alone", text: "a extraordinarily b", width: 40, expected: []string{"a", "extraordinarily", "b"}},
		{name: "spacing is folded", text: "  You   came. ", width: 400, expected: []string{"You came."}},
		{name: "nothing to wrap", text: "   ", width: 400, expected: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.expected, wrap(face, tt.text, tt.width))
		})
	}
}

func TestRender(t *testing.T) {
	art := func(c color.RGBA) image.Image {
		img := image.NewRGBA(image.Rect(0, 0, 400, 600))
		for y := range 600 {
			for x := range 400 {
				img.SetRGBA(x, y, c)
			}
		}
		return img
	}
	red := color.RGBA{200, 0, 0, 255}
	tests := []struct {
		name      string
		page      Page
		art       []image.Image
		wantSize  image.Point
		wantError bool
	}{
		{
			name: "two lettered panels",
			page: Page{Panels: []Panel{
				{Dialogue: []Line{{Kind: Caption, Text: "Later."}, {Kind: Speech, Text: "You came."}}},
				{Dialogue: []Line{{Kind: Thought, Text: "Don't look away."}}},
			}},
			art:      []image.Image{art(red), art(red)},
			wantSize: image.Pt(848, 644),
		},
		{
			name:      "no panels",
			page:      Page{},
			wantError: true,
		},
		{
			name:      "too many panels",
			page:      Page{Panels: make([]Panel, MaxPanels+1)},
			art:       make([]image.Image, MaxPanels+1),
			wantError: true,
		},
		{
			name:      "art missing for a panel",
			page:      Page{Panels: make([]Panel, 2)},
			art:       []image.Image{art(red)},
			wantError: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img, err := Render(tt.page, tt.art)

			require.Equal(t, tt.wantError, err != nil)
			if tt.wantError {
				return
			}
			require.Equal(t, tt.wantSize, img.Bounds().Size())
			// The art fills the bottom of each panel, where nothing is lettered.
			require.Equal(t, red, img.RGBAAt(img.Bounds().Dx()/4, img.Bounds().Dy()-40))
		})
	}
}
