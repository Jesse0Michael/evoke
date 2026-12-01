package comic

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"

	xdraw "golang.org/x/image/draw"
)

const (
	// gutterRatio is the space between panels, as a fraction of a panel's width.
	gutterRatio = 0.04
	// borderWidth is the panel outline, in pixels.
	borderWidth = 3.0
	// cropTopBias places a crop this far down the slack rather than centering
	// it: faces sit in the upper part of a figure, and a centered crop of a
	// portrait cut into a wide panel takes the head off first.
	cropTopBias = 0.25
	// rowTilt and dividerTilt angle the gutters: a row boundary drops this
	// many pixels per pixel across, a divider leans this many per pixel down.
	// Enough to read as drawn rather than ruled, not enough to be a gimmick.
	rowTilt     = 0.035
	dividerTilt = 0.08
	// bannerScale shortens a row holding a single panel above or below a row
	// of several, so it reads as a wide establishing strip rather than a page
	// of its own.
	bannerScale = 0.6
)

var (
	paper = color.RGBA{255, 255, 255, 255}
	ink   = color.RGBA{0, 0, 0, 255}
)

// rowWidths is each row's panel widths, as fractions of the content width.
// Wide art stacks into rows so it keeps its shape; tall art sits side by side.
// The widths are deliberately uneven, and alternate from row to row, so a page
// has a rhythm instead of a grid.
func rowWidths(n int, wide bool) [][]float64 {
	switch {
	case n == 1:
		return [][]float64{{1}}
	case n == 2 && wide:
		return [][]float64{{1}, {1}}
	case n == 2:
		return [][]float64{{0.55, 0.45}}
	case n == 3 && wide:
		return [][]float64{{1}, {0.58, 0.42}}
	case n == 3:
		return [][]float64{{0.36, 0.3, 0.34}}
	default:
		return [][]float64{{0.58, 0.42}, {0.42, 0.58}}
	}
}

// cellWidth is the width a panel would have in an even row of perRow. A lone
// panel keeps more of its resolution; panels sharing a row are narrower so the
// page stays readable.
func cellWidth(perRow, artWidth int) int {
	limit := 768
	if perRow == 1 {
		limit = 1024
	}
	return min(artWidth, limit)
}

// hline is the line y = a + b*x.
type hline struct{ a, b float64 }

// vline is the line x = c + d*y.
type vline struct{ c, d float64 }

func intersect(h hline, v vline) vec {
	x := (v.c + v.d*h.a) / (1 - v.d*h.b)
	return vec{x, h.a + h.b*x}
}

// quad is a convex panel outline, clockwise from the top-left corner.
type quad [4]vec

// layout returns each panel's outline, the page's size, and the nominal panel
// width lettering is sized from. Row boundaries and
// the dividers within a row are tilted, alternating direction, and the gutter
// runs along them, so every panel is a quadrilateral rather than a rectangle.
// Panels are sized from the first art's shape; art of another shape is cropped
// to fit.
func layout(n int, art image.Rectangle) ([]quad, image.Point, int) {
	aspect := float64(art.Dx()) / float64(art.Dy())
	rows := rowWidths(n, aspect > 1.1)
	perRow := 0
	for _, r := range rows {
		perRow = max(perRow, len(r))
	}
	cw := cellWidth(perRow, art.Dx())
	gutter := math.Max(8, float64(cw)*gutterRatio)
	width := float64(perRow*cw) + float64(perRow+1)*gutter
	content := width - 2*gutter

	heights := make([]float64, len(rows))
	total := gutter
	for i, r := range rows {
		heights[i] = content / float64(len(r)) / aspect
		if len(r) == 1 && len(rows) > 1 {
			heights[i] *= bannerScale
		}
		total += heights[i] + gutter
	}
	size := image.Pt(int(math.Ceil(width)), int(math.Ceil(total)))
	mid := width / 2

	// Boundaries between rows tilt alternately; the page's own edges do not.
	tops := []hline{{a: gutter}}
	bottoms := []hline{}
	y := gutter
	for i := range rows {
		y += heights[i]
		if i == len(rows)-1 {
			bottoms = append(bottoms, hline{a: y})
			break
		}
		tilt := rowTilt
		if i%2 == 1 {
			tilt = -tilt
		}
		center := y + gutter/2
		bottoms = append(bottoms, hline{a: center - gutter/2 - tilt*mid, b: tilt})
		tops = append(tops, hline{a: center + gutter/2 - tilt*mid, b: tilt})
		y += gutter
	}

	var panels []quad
	for i, r := range rows {
		top, bottom := tops[i], bottoms[i]
		rowMid := (top.a + top.b*mid + bottom.a + bottom.b*mid) / 2
		left := vline{c: gutter}
		x := gutter
		for j, w := range r {
			right := vline{c: width - gutter}
			var next vline
			if j < len(r)-1 {
				// The divider leans about the row's middle, so the panels on
				// either side keep their share of the width on average.
				x += w * (content - float64(len(r)-1)*gutter)
				lean := dividerTilt
				if (i+j)%2 == 1 {
					lean = -lean
				}
				center := x + gutter/2
				right = vline{c: center - gutter/2 - lean*rowMid, d: lean}
				next = vline{c: center + gutter/2 - lean*rowMid, d: lean}
				x += gutter
			}
			panels = append(panels, quad{intersect(top, left), intersect(top, right), intersect(bottom, right), intersect(bottom, left)})
			left = next
		}
	}
	return panels, size, cw
}

// bounds is the smallest pixel rectangle holding q.
func (q quad) bounds() image.Rectangle {
	minX, minY := q[0].x, q[0].y
	maxX, maxY := minX, minY
	for _, p := range q[1:] {
		minX, maxX = math.Min(minX, p.x), math.Max(maxX, p.x)
		minY, maxY = math.Min(minY, p.y), math.Max(maxY, p.y)
	}
	return image.Rect(int(math.Floor(minX)), int(math.Floor(minY)), int(math.Ceil(maxX)), int(math.Ceil(maxY)))
}

// inner is the largest axis-aligned rectangle inside q, short of its border:
// the area lettering can use without crossing a tilted edge.
func (q quad) inner() image.Rectangle {
	inset := borderWidth + 2
	return image.Rect(
		int(math.Ceil(math.Max(q[0].x, q[3].x)+inset)),
		int(math.Ceil(math.Max(q[0].y, q[1].y)+inset)),
		int(math.Floor(math.Min(q[1].x, q[2].x)-inset)),
		int(math.Floor(math.Min(q[2].y, q[3].y)-inset)),
	)
}

// distance is the signed distance from p to q's outline: negative inside. It
// is exact inside and near the edges, which is all the antialiasing needs.
func (q quad) distance(p vec) float64 {
	d := math.Inf(-1)
	for i := range q {
		a, b := q[i], q[(i+1)%4]
		edge := b.sub(a)
		d = math.Max(d, -edge.cross(p.sub(a))/edge.length())
	}
	return d
}

// Render lays art out as a page and letters each panel's dialogue onto it.
// art[i] is the image for page.Panels[i].
func Render(page Page, art []image.Image) (*image.RGBA, error) {
	n := len(page.Panels)
	if n == 0 || n > MaxPanels {
		return nil, fmt.Errorf("a page holds 1 to %d panels, got %d", MaxPanels, n)
	}
	if len(art) != n {
		return nil, fmt.Errorf("%d panels but %d images", n, len(art))
	}

	panels, size, cw := layout(n, art[0].Bounds())
	// One lettering size for the page, so a narrow panel's balloons do not
	// read smaller than a wide one's; letter shrinks it only where it must.
	fontSize := max(minFontSize, float64(cw)*fontRatio)
	dst := image.NewRGBA(image.Rectangle{Max: size})
	draw.Draw(dst, dst.Bounds(), image.NewUniform(paper), image.Point{}, draw.Src)

	for i, q := range panels {
		drawPanel(dst, q, art[i])
		if err := letter(dst, q.inner(), page.Panels[i].Dialogue, fontSize); err != nil {
			return nil, err
		}
	}
	return dst, nil
}

// drawPanel fills q with art cropped to fill it, and outlines it.
func drawPanel(dst *image.RGBA, q quad, art image.Image) {
	box := q.bounds().Intersect(dst.Bounds())
	scaled := image.NewRGBA(box)
	xdraw.CatmullRom.Scale(scaled, box, art, cropToFill(art.Bounds(), box.Size()), draw.Src, nil)

	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			d := q.distance(vec{float64(x) + 0.5, float64(y) + 0.5})
			outer := clamp01(0.5 - d)
			if outer == 0 {
				continue
			}
			c := mix(dst.RGBAAt(x, y), ink, outer)
			c = mix(c, scaled.RGBAAt(x, y), clamp01(0.5-(d+borderWidth)))
			dst.SetRGBA(x, y, c)
		}
	}
}

// cropToFill returns the part of src that fills a cell of the given size
// without distortion.
func cropToFill(src image.Rectangle, cell image.Point) image.Rectangle {
	sw, sh := src.Dx(), src.Dy()
	// Compare aspect ratios without dividing: is the source wider than the cell?
	if sw*cell.Y > sh*cell.X {
		w := sh * cell.X / cell.Y
		x := src.Min.X + (sw-w)/2
		return image.Rect(x, src.Min.Y, x+w, src.Max.Y)
	}
	h := sw * cell.Y / cell.X
	y := src.Min.Y + int(float64(sh-h)*cropTopBias)
	return image.Rect(src.Min.X, y, src.Max.X, y+h)
}
