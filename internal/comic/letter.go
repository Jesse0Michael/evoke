package comic

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	// fontRatio sizes lettering against the page's nominal panel width, so a
	// page reads the same whatever resolution the art came back at.
	fontRatio   = 1.0 / 28
	minFontSize = 14.0
	// letterArea is how much of a panel's height lettering may cover, from the
	// top. The rest is left to the art; lines that do not fit at the smallest
	// size are not lettered.
	letterArea = 0.45
	// speechWidth and captionWidth cap a balloon's width as a fraction of the
	// panel. Balloons hang in the top corners, and under half the width each
	// keeps the top middle clear, where a subject's face usually is. Captions
	// run wider because they sit against the panel edge.
	speechWidth  = 0.45
	captionWidth = 0.6
	// cornerRatio caps a balloon's corner radius against the font size. A
	// radius any larger rounds away the corners of a block of text.
	cornerRatio = 1.4
)

var captionPaper = color.RGBA{255, 244, 196, 255}

var parsedFont = sync.OnceValues(func() (*opentype.Font, error) {
	return opentype.Parse(gomedium.TTF)
})

// balloon is one placed piece of lettering, in page coordinates.
type balloon struct {
	kind Kind
	body image.Rectangle
	text []string
	// tail is where the pointer ends; unused for captions.
	tail image.Point
}

// letter draws lines onto the panel at cell, starting at size. It shrinks the
// lettering until every line fits in the panel's lettering area, and letters
// as many as fit once it reaches the smallest size.
func letter(dst *image.RGBA, cell image.Rectangle, lines []Line, size float64) error {
	if len(lines) == 0 {
		return nil
	}
	f, err := parsedFont()
	if err != nil {
		return fmt.Errorf("failed to parse font: %w", err)
	}

	for {
		face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			return fmt.Errorf("failed to create font face: %w", err)
		}
		balloons, fits := arrange(face, size, cell, lines)
		if fits || size-2 < minFontSize {
			for _, b := range balloons {
				drawBalloon(dst, b, size)
				drawText(dst, face, size, b)
			}
			return face.Close()
		}
		_ = face.Close()
		size -= 2
	}
}

// padding is the space between a balloon's edge and its text.
func padding(size float64) (x, y int) {
	return int(size * 0.9), int(size * 0.6)
}

// arrange hangs balloons from the panel's top corners, alternating left and
// right so a back-and-forth reads in order, each side stacking down from its
// own corner. Captions always take the left. It reports whether every line fit.
func arrange(face font.Face, size float64, cell image.Rectangle, lines []Line) ([]balloon, bool) {
	margin := cell.Dx() / 40
	limit := cell.Min.Y + int(float64(cell.Dy())*letterArea)
	lineH := face.Metrics().Height.Ceil()
	tailLen := int(float64(lineH) * 1.2)
	padX, padY := padding(size)

	var balloons []balloon
	// The right column starts a little lower, so a balloon there reads after
	// the one opposite it.
	cursor := [2]int{cell.Min.Y + margin, cell.Min.Y + margin + lineH/2}
	side := 0
	for _, line := range lines {
		width := speechWidth
		if line.Kind == Caption {
			width = captionWidth
		}
		text := wrap(face, line.Text, int(float64(cell.Dx())*width)-2*padX)
		if len(text) == 0 {
			continue
		}
		widest := 0
		for _, t := range text {
			widest = max(widest, font.MeasureString(face, t).Ceil())
		}
		w, h := widest+2*padX, len(text)*lineH+2*padY

		col := 0
		if line.Kind != Caption {
			col = side % 2
			side++
		}
		x := cell.Min.X + margin
		if col == 1 {
			x = cell.Max.X - margin - w
		}
		y := cursor[col]
		b := balloon{kind: line.Kind, body: image.Rect(x, y, x+w, y+h), text: text}
		bottom := b.body.Max.Y
		if line.Kind != Caption {
			// The tail leans toward the middle of the panel, where the subject
			// most likely is.
			cx := (b.body.Min.X + b.body.Max.X) / 2
			mid := (cell.Min.X + cell.Max.X) / 2
			b.tail = image.Pt(cx+(mid-cx)/3, bottom+tailLen)
			bottom = b.tail.Y
		}
		if bottom > limit {
			return balloons, false
		}
		balloons = append(balloons, b)
		cursor[col] = bottom + margin/2
	}
	return balloons, true
}

// wrap breaks text into lines no wider than width. A single word wider than
// width gets a line of its own rather than being split.
func wrap(face font.Face, text string, width int) []string {
	var lines []string
	cur := ""
	for _, word := range strings.Fields(text) {
		next := word
		if cur != "" {
			next = cur + " " + word
		}
		if cur != "" && font.MeasureString(face, next).Ceil() > width {
			lines = append(lines, cur)
			cur = word
			continue
		}
		cur = next
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// drawText letters a balloon's lines, each centered.
func drawText(dst *image.RGBA, face font.Face, size float64, b balloon) {
	m := face.Metrics()
	lineH := m.Height.Ceil()
	_, padY := padding(size)
	d := font.Drawer{Dst: dst, Src: image.NewUniform(ink), Face: face}
	cx := (b.body.Min.X + b.body.Max.X) / 2
	for i, t := range b.text {
		w := font.MeasureString(face, t).Ceil()
		d.Dot = fixed.P(cx-w/2, b.body.Min.Y+padY+m.Ascent.Ceil()+i*lineH)
		d.DrawString(t)
	}
}

// drawBalloon fills and outlines a balloon. The shape is a signed distance
// field, so the body and its tail union into one outline with no seam between
// them, and edges come out antialiased.
func drawBalloon(dst *image.RGBA, b balloon, size float64) {
	stroke := max(2, size/10)
	fill := paper
	if b.kind == Caption {
		fill = captionPaper
	}
	dist := balloonShape(b, size*cornerRatio)

	bounds := b.body
	if b.kind != Caption {
		bounds = bounds.Union(image.Rectangle{Min: b.tail, Max: b.tail.Add(image.Pt(1, 1))})
	}
	bounds = bounds.Inset(-int(stroke) - 2).Intersect(dst.Bounds())

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			d := dist(vec{float64(x) + 0.5, float64(y) + 0.5})
			outer := clamp01(0.5 - d)
			if outer == 0 {
				continue
			}
			c := mix(dst.RGBAAt(x, y), ink, outer)
			c = mix(c, fill, clamp01(0.5-(d+stroke)))
			dst.SetRGBA(x, y, c)
		}
	}
}

// balloonShape returns the signed distance function for a balloon: negative
// inside, positive outside, in pixels.
func balloonShape(b balloon, maxRadius float64) func(vec) float64 {
	minX, minY := float64(b.body.Min.X), float64(b.body.Min.Y)
	maxX, maxY := float64(b.body.Max.X), float64(b.body.Max.Y)
	center := vec{(minX + maxX) / 2, (minY + maxY) / 2}
	half := vec{(maxX - minX) / 2, (maxY - minY) / 2}
	tip := vec{float64(b.tail.X), float64(b.tail.Y)}

	switch b.kind {
	case Caption:
		return func(p vec) float64 { return sdRoundRect(p, center, half, 3) }

	case Thought:
		radius := math.Min(maxRadius, math.Min(half.x, half.y))
		from := vec{center.x, maxY}
		puffs := []struct {
			at, r float64
		}{{0.4, radius * 0.45}, {0.9, radius * 0.28}}
		return func(p vec) float64 {
			d := sdRoundRect(p, center, half, radius)
			for _, puff := range puffs {
				c := from.add(tip.sub(from).scale(puff.at))
				d = math.Min(d, p.sub(c).length()-puff.r)
			}
			return d
		}

	default:
		radius := math.Min(maxRadius, math.Min(half.x, half.y))
		// The tail's base sits inside the flat stretch of the body's bottom
		// edge, so it joins the body rather than poking out of a rounded end.
		tw := radius * 0.6
		baseX := center.x + (tip.x-center.x)*0.5
		lo, hi := minX+radius+tw, maxX-radius-tw
		if lo > hi {
			baseX = center.x
		} else {
			baseX = math.Max(lo, math.Min(hi, baseX))
		}
		a := vec{baseX - tw, maxY - radius*0.5}
		c := vec{baseX + tw, maxY - radius*0.5}
		return func(p vec) float64 {
			return math.Min(sdRoundRect(p, center, half, radius), sdTriangle(p, a, tip, c))
		}
	}
}

type vec struct{ x, y float64 }

func (v vec) add(o vec) vec           { return vec{v.x + o.x, v.y + o.y} }
func (v vec) sub(o vec) vec           { return vec{v.x - o.x, v.y - o.y} }
func (v vec) scale(s float64) vec     { return vec{v.x * s, v.y * s} }
func (v vec) dot(o vec) float64       { return v.x*o.x + v.y*o.y }
func (v vec) cross(o vec) float64     { return v.x*o.y - v.y*o.x }
func (v vec) length() float64         { return math.Hypot(v.x, v.y) }
func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
func clamp01(v float64) float64       { return clamp(v, 0, 1) }

// sdRoundRect is the distance to a rectangle with rounded corners.
func sdRoundRect(p, center, half vec, r float64) float64 {
	q := vec{math.Abs(p.x-center.x) - half.x + r, math.Abs(p.y-center.y) - half.y + r}
	outside := vec{math.Max(q.x, 0), math.Max(q.y, 0)}.length()
	inside := math.Min(math.Max(q.x, q.y), 0)
	return outside + inside - r
}

// sdTriangle is the distance to the triangle abc.
func sdTriangle(p, a, b, c vec) float64 {
	edges := [3][2]vec{{a, b.sub(a)}, {b, c.sub(b)}, {c, a.sub(c)}}
	winding := math.Copysign(1, b.sub(a).cross(c.sub(a)))
	nearest := math.Inf(1)
	inside := true
	for _, e := range edges {
		v := p.sub(e[0])
		proj := e[1].scale(clamp01(v.dot(e[1]) / e[1].dot(e[1])))
		nearest = math.Min(nearest, v.sub(proj).length())
		if winding*e[1].cross(v) < 0 {
			inside = false
		}
	}
	if inside {
		return -nearest
	}
	return nearest
}

// mix blends from toward to by t.
func mix(from, to color.RGBA, t float64) color.RGBA {
	lerp := func(a, b uint8) uint8 { return uint8(math.Round(float64(a) + (float64(b)-float64(a))*t)) }
	return color.RGBA{lerp(from.R, to.R), lerp(from.G, to.G), lerp(from.B, to.B), 255}
}
