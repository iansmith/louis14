package render

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"louis14/pkg/css"
)

// gradientStop holds a single color stop.
type gradientStop struct {
	r, g, b   float64 // 0-1
	a         float64 // 0-1
	pos       float64 // position along gradient line in pixels (after resolution)
	posIsSet  bool
	isPercent bool   // true if pos is a percentage (0-100) needing lineLen resolution
	calcExpr  string // raw calc()/min()/max()/clamp() expression; evaluated against lineLen at resolve time
}

// gradientDirection represents the direction of a linear gradient.
// Either an angle in degrees, or a corner keyword that requires box dimensions to resolve.
type gradientDirection struct {
	isCorner   bool    // true if this is a corner keyword; false if a fixed angle
	cornerType string  // "bottom-right", "bottom-left", "top-right", "top-left" when isCorner=true
	angleDeg   float64 // fixed angle in degrees when isCorner=false
}

// parseLinearGradient parses a linear-gradient(...) value.
// Returns a gradientDirection (either a fixed angle or a corner keyword),
// and the list of color stops.
func parseLinearGradient(val string, style *css.Style) (direction gradientDirection, stops []gradientStop, ok bool, repeating bool) {
	lower := strings.ToLower(strings.TrimSpace(val))
	var prefixLen int
	if strings.HasPrefix(lower, "repeating-linear-gradient(") {
		prefixLen = len("repeating-linear-gradient(")
		repeating = true
	} else if strings.HasPrefix(lower, "linear-gradient(") {
		prefixLen = len("linear-gradient(")
	} else {
		return gradientDirection{}, nil, false, false
	}

	args := gradientArguments(val, prefixLen)
	if len(args) == 0 {
		return gradientDirection{}, nil, false, false
	}

	// Default direction: to bottom (180 degrees).
	direction = gradientDirection{isCorner: false, angleDeg: 180.0}
	startIdx := 0

	first := strings.TrimSpace(args[0])
	firstLower := strings.ToLower(first)
	if strings.HasPrefix(firstLower, "to ") {
		directionStr := strings.TrimSpace(firstLower[3:])
		switch directionStr {
		case "bottom":
			direction.angleDeg = 180
		case "top":
			direction.angleDeg = 0
		case "right":
			direction.angleDeg = 90
		case "left":
			direction.angleDeg = 270
		case "bottom right", "right bottom":
			direction.isCorner = true
			direction.cornerType = "bottom-right"
		case "bottom left", "left bottom":
			direction.isCorner = true
			direction.cornerType = "bottom-left"
		case "top right", "right top":
			direction.isCorner = true
			direction.cornerType = "top-right"
		case "top left", "left top":
			direction.isCorner = true
			direction.cornerType = "top-left"
		}
		startIdx = 1
	} else if strings.HasSuffix(firstLower, "deg") {
		numStr := strings.TrimSuffix(firstLower, "deg")
		if f, err := strconv.ParseFloat(strings.TrimSpace(numStr), 64); err == nil {
			direction.angleDeg = f
			startIdx = 1
		}
	} else if strings.HasSuffix(firstLower, "turn") {
		numStr := strings.TrimSuffix(firstLower, "turn")
		if f, err := strconv.ParseFloat(strings.TrimSpace(numStr), 64); err == nil {
			direction.angleDeg = f * 360
			startIdx = 1
		}
	}

	stops = make([]gradientStop, 0, len(args)-startIdx)
	for _, arg := range args[startIdx:] {
		arg = strings.TrimSpace(arg)
		if arg == "" {
			continue
		}
		expanded := parseColorStops(arg, style)
		stops = append(stops, expanded...)
	}

	if len(stops) < 2 {
		return gradientDirection{}, nil, false, false
	}
	return direction, stops, true, repeating
}

// gradientArguments splits the arguments of a gradient function whose name and
// "(" are the first prefixLen bytes of val. Every CSS white space becomes a
// space, so that whatever splits or matches on " " reads a line break or a tab
// as the tokenizer does.
func gradientArguments(val string, prefixLen int) []string {
	inner := val[prefixLen:]
	if idx := strings.LastIndex(inner, ")"); idx >= 0 {
		inner = inner[:idx]
	}
	return css.SplitTopLevelCommas(cssWhitespaceToSpace.Replace(inner))
}

var cssWhitespaceToSpace = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ", "\f", " ")

// resolveStopColor resolves a color stop's <color> into a stop carrying that
// color (position unset). currentcolor — bare, or referenced inside a color
// function such as color-mix() — resolves against the element's
// visited-dependent computed color (louis14 applies :visited-matched color
// declarations straight into the element's style). Mirrors Blink's
// ResolveStopColor
// (core/css/css_gradient_value.cc:394-409 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which resolves the stop's
// StyleColor against style.VisitedDependentColor(color).
func resolveStopColor(colorStr string, style *css.Style) (gradientStop, bool) {
	c, ok := css.ParseColorWithCurrentColor(colorStr, style.VisitedDependentColor("color"))
	if !ok {
		return gradientStop{}, false
	}
	return gradientStop{
		r: float64(c.R) / 255.0,
		g: float64(c.G) / 255.0,
		b: float64(c.B) / 255.0,
		a: c.A,
	}, true
}

// parseColorStops parses a color stop token, returning one or two
// gradientStop entries. CSS Images 4 §3.4.2 allows a single color stop to
// carry two positions ("blue 0% 50%"), which is shorthand for two adjacent
// stops with the same color at the two positions.
//
// Blink reference: third_party/blink/renderer/core/css/css_gradient_value.cc
// (Chromium @ 4883d11fef) — `CSSGradientValue::AddStops` emits a second
// CSSGradientColorStop when the parser supplies a second position.
func parseColorStops(s string, style *css.Style) []gradientStop {
	colorStr, posStr := css.SplitGradientColorStop(s)

	base, colorOk := resolveStopColor(colorStr, style)
	if !colorOk {
		return nil
	}
	if posStr == "" {
		return []gradientStop{base}
	}

	// One position, or two making two stops; anything else leaves the stop
	// unpositioned.
	posTokens := splitStopPositionTokens(posStr)
	switch len(posTokens) {
	case 1:
		if stop, ok := singleStopFromToken(base, posTokens[0], style); ok {
			return []gradientStop{stop}
		}
	case 2:
		s1, ok1 := singleStopFromToken(base, posTokens[0], style)
		s2, ok2 := singleStopFromToken(base, posTokens[1], style)
		if ok1 && ok2 {
			return []gradientStop{s1, s2}
		}
	}
	return []gradientStop{base}
}

// splitStopPositionTokens splits a stop position string on whitespace, but
// keeps a single math function call (calc/min/max/clamp) together as one
// token even if it contains spaces.
func splitStopPositionTokens(s string) []string {
	var out []string
	var cur strings.Builder
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '(' {
			depth++
			cur.WriteByte(c)
		} else if c == ')' {
			depth--
			cur.WriteByte(c)
		} else if (c == ' ' || c == '\t') && depth == 0 {
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		} else {
			cur.WriteByte(c)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// singleStopFromToken builds a gradientStop from a base color and a single
// position token. A length resolves here; a percentage or a math function
// (which may hold one) waits for the gradient line's length
// (resolveStopPositions). As CSSGradientValue::AddStops
// (core/css/css_gradient_value.cc:695-720 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func singleStopFromToken(base gradientStop, tok string, style *css.Style) (gradientStop, bool) {
	s := base
	s.posIsSet = true
	if css.IsMathFunction(tok) {
		s.calcExpr = tok
		return s, true
	}
	if pct, ok := css.ParsePercentage(tok); ok {
		s.pos, s.isPercent = pct, true
		return s, true
	}
	if px, ok := resolveGradientLength(tok, style); ok {
		s.pos = px
		return s, true
	}
	return gradientStop{}, false
}

// resolveGradientLength resolves a <length> of a gradient through the
// element's conversion data. GetLengthForVal also reads a <resolution>, for
// media queries, so ConsumeLength decides what is a length. css reads the
// container units as viewport units, which is right only outside a query
// container, and louis14 cannot tell here: they stay unresolved.
func resolveGradientLength(tok string, style *css.Style) (float64, bool) {
	if hasContainerUnit(tok) || css.ConsumeLength(css.NewCSSParserTokenStream(tok), css.ValueRangeAll) == nil {
		return 0, false
	}
	return style.GetLengthForVal(tok)
}

// hasContainerUnit reports whether a length or a math function uses a
// container unit: of what they can spell, only cqw, cqi and the like hold
// "cq".
func hasContainerUnit(tok string) bool {
	return strings.Contains(strings.ToLower(tok), "cq")
}

// resolveGradientLengthPercentage resolves a <length-percentage> of a
// gradient, percentages of percentBase.
func resolveGradientLengthPercentage(tok string, percentBase float64, style *css.Style) (float64, bool) {
	if css.IsMathFunction(tok) {
		return style.EvalMathWithBase(tok, percentBase)
	}
	if pct, ok := css.ParsePercentage(tok); ok {
		return pct / 100 * percentBase, true
	}
	return resolveGradientLength(tok, style)
}

// parseColorStop parses a single color stop like "green 25px", "red 50%",
// "#ff0000". Multi-position stops ("blue 0% 50%") are handled by the plural
// parseColorStops; this single-stop helper is retained for backwards
// compatibility with call sites that don't yet handle stop expansion.
func parseColorStop(s string, style *css.Style) (gradientStop, bool) {
	stops := parseColorStops(s, style)
	if len(stops) == 0 {
		return gradientStop{}, false
	}
	return stops[0], true
}

// resolveStopPositions resolves the stops of a gradient line of lineLen
// (CSS Images 3 §3.4): percentages and math functions, then the unspecified
// positions by interpolation, then the monotonic clamp. Stops outside
// [0, lineLen] are kept, for the painter to extrapolate. Math-function stops
// resolve through style's (non-nil) conversion data, as Blink resolves
// gradient lengths with the element's
// CSSToLengthConversionData (core/css/css_to_length_conversion_data.cc:
// 117-126 @ 5992657f556bcd9d207a4aca187488462f027cab).
func resolveStopPositions(stops []gradientStop, lineLen float64, style *css.Style) {
	n := len(stops)
	if n == 0 {
		return
	}
	// First resolve percentage and calc/min/max/clamp stops to pixel positions
	// (percent base is the gradient line length per CSS Images 3 §3.4).
	for i := range stops {
		if !stops[i].posIsSet {
			continue
		}
		if stops[i].calcExpr != "" {
			if v, ok := style.EvalMathWithBase(stops[i].calcExpr, lineLen); ok {
				stops[i].pos = v
			} else {
				stops[i].pos = 0
			}
			stops[i].calcExpr = ""
			stops[i].isPercent = false
		} else if stops[i].isPercent {
			stops[i].pos = stops[i].pos / 100.0 * lineLen
			stops[i].isPercent = false
		}
	}
	if !stops[0].posIsSet {
		stops[0].pos = 0
		stops[0].posIsSet = true
	}
	if !stops[n-1].posIsSet {
		stops[n-1].pos = lineLen
		stops[n-1].posIsSet = true
	}
	// Fill intermediate stops by interpolation.
	i := 1
	for i < n-1 {
		if stops[i].posIsSet {
			i++
			continue
		}
		// Find next set stop.
		j := i + 1
		for j < n && !stops[j].posIsSet {
			j++
		}
		// Interpolate between stops[i-1].pos and stops[j].pos.
		start := stops[i-1].pos
		end := stops[j].pos
		count := j - (i - 1)
		for k := i; k < j; k++ {
			stops[k].pos = start + (end-start)*float64(k-(i-1))/float64(count)
			stops[k].posIsSet = true
		}
		i = j
	}

	// CSS Images 3 §3.4: enforce monotonic non-decreasing positions. If a
	// stop's position is less than the largest position seen so far, clamp
	// it up to that position. This handles e.g.
	// `linear-gradient(yellow, blue 70%, green 0)` where the bare `0` must
	// be clamped to blue's 70%.
	//
	// Blink reference: third_party/blink/renderer/core/css/css_gradient_value.cc
	// `CSSGradientValue::AddStops` performs this same clamp after position
	// resolution (Chromium @ 4883d11fef).
	for k := 1; k < n; k++ {
		if stops[k].pos < stops[k-1].pos {
			stops[k].pos = stops[k-1].pos
		}
	}
}

// interpolateGradientColor returns the color (straight alpha) at a given
// pixel position along the gradient line; stops interpolate premultiplied.
func interpolateGradientColor(stops []gradientStop, pos float64) color.RGBA {
	if len(stops) == 0 {
		return color.RGBA{A: 255}
	}
	if pos < stops[0].pos {
		return stops[0].rgba()
	}
	last := &stops[len(stops)-1]
	if pos >= last.pos {
		return last.rgba()
	}
	for i := 1; i < len(stops); i++ {
		if pos <= stops[i].pos {
			// When pos equals a stop position exactly, advance past any later
			// stops at the same position per CSS Images §3.4.3: at a coincident
			// boundary the last color stop's color is used.
			if pos == stops[i].pos {
				for i+1 < len(stops) && stops[i+1].pos == pos {
					i++
				}
				return stops[i].rgba()
			}
			a := &stops[i-1]
			b := &stops[i]
			span := b.pos - a.pos
			if span <= 0 {
				return b.rgba()
			}
			// Interpolate in premultiplied alpha, returning the straight
			// color: CSS gradients are Gradient::PremultipliedAlpha::
			// kPremultiplied (core/css/css_gradient_value.cc:1456), drawn
			// with SkGradient::Interpolation::InPremul::kYes
			// (platform/graphics/gradient.cc:288-290 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); CSS Images 4
			// §3.4.3.
			t := (pos - a.pos) / span
			av := a.a + (b.a-a.a)*t
			if av <= 0 {
				return color.RGBA{}
			}
			inv := 1 / av
			unpremul := func(ac, bc float64) uint8 {
				return to8((ac*a.a + (bc*b.a-ac*a.a)*t) * inv)
			}
			return color.RGBA{R: unpremul(a.r, b.r), G: unpremul(a.g, b.g), B: unpremul(a.b, b.b), A: to8(av)}
		}
	}
	return last.rgba()
}

// rgba is the stop's color as 8-bit straight RGBA.
func (s *gradientStop) rgba() color.RGBA {
	return color.RGBA{R: to8(s.r), G: to8(s.g), B: to8(s.b), A: to8(s.a)}
}

// to8 quantizes a [0, 1] channel to 8 bits.
func to8(v float64) uint8 { return uint8(clamp01(v) * 255) }

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// computeCornerAngle computes the angle to a corner keyword based on box dimensions.
// Per CSS Images 3 § 3.2.3, the angle from the center of the box to a corner
// is atan2(width_or_height, height_or_width) depending on the corner.
// Angle is in degrees, where 0° = "to top", 90° = "to right", 180° = "to bottom", 270° = "to left".
func computeCornerAngle(cornerType string, w, h float64) float64 {
	// Safety check: avoid divide-by-zero and invalid angles.
	if w <= 0 || h <= 0 {
		// Fallback to the old hard-coded angle if box is degenerate.
		switch cornerType {
		case "bottom-right":
			return 135
		case "bottom-left":
			return 225
		case "top-right":
			return 45
		case "top-left":
			return 315
		default:
			return 0
		}
	}

	// Compute atan2 angle in radians, then convert to degrees.
	// CSS Images 3 defines corner keyword angles as atan2(height, width),
	// adjusted for each corner's position.
	// For a 200x100 box: atan2(100, 200) ≈ 26.565°
	// - "to right-top": 26.565°
	// - "to bottom-right": 180° - 26.565° = 153.435°
	// - "to bottom-left": 180° + 26.565° = 206.565°
	// - "to left-top": -26.565° (or 333.435°)
	//
	// Blink reference: third_party/blink/renderer/core/css/css_gradient_value.cc
	// CSSGradientValue::EndPointsFromAngle (Chromium @ 4883d11fef)
	cornerAngleRad := math.Atan2(h, w)
	cornerAngleDeg := cornerAngleRad * 180 / math.Pi

	switch cornerType {
	case "top-right":
		return cornerAngleDeg
	case "bottom-right":
		return 180 - cornerAngleDeg
	case "bottom-left":
		return 180 + cornerAngleDeg
	case "top-left":
		return -cornerAngleDeg
	default:
		return 0
	}
}

// drawLinearGradient renders a linear-gradient onto the target RGBA image
// within the box bounds [x, y, w, h].
func (r *Renderer) drawLinearGradient(gradVal string, x, y, w, h float64, style *css.Style) {
	direction, stops, ok, repeating := parseLinearGradient(gradVal, style)
	if !ok {
		return
	}

	// Resolve the angle in degrees: either from the fixed angle, or compute
	// the corner angle based on the box dimensions (CSS Images 3 § 3.2.3).
	var angleDeg float64
	if direction.isCorner {
		angleDeg = computeCornerAngle(direction.cornerType, w, h)
	} else {
		angleDeg = direction.angleDeg
	}

	// Compute gradient line length.
	angleRad := angleDeg * math.Pi / 180.0
	dx := math.Sin(angleRad)
	dy := -math.Cos(angleRad)

	var lineLen float64
	if math.Abs(dx) < 1e-6 {
		lineLen = h
	} else if math.Abs(dy) < 1e-6 {
		lineLen = w
	} else {
		lineLen = math.Abs(w*math.Sin(angleRad)) + math.Abs(h*math.Cos(angleRad))
	}
	if lineLen <= 0 {
		return
	}

	// For repeating gradients, the line length is determined by the stop
	// positions, not the box size. The pattern repeats to fill the box.
	// Per CSS Images 3 §3.4: the repeating gradient tiles the gradient line
	// between the first and last color stop positions.
	var repeatLen float64
	if repeating {
		// Resolve percentage stops against the full lineLen first.
		resolveStopPositions(stops, lineLen, style)
		repeatLen = stops[len(stops)-1].pos - stops[0].pos
		if repeatLen <= 0 {
			// Degenerate: all stops collapsed to a single position.
			// CSS Images 3 §3.4: when the gradient line has zero length,
			// the gradient renders as a solid color equal to the last
			// color stop's color (Blink css_gradient_value.cc handling
			// of degenerate repeating gradients @ 4883d11fef).
			last := stops[len(stops)-1]
			r.fillSolidGradient(last, x, y, w, h)
			return
		}
	}

	if !repeating {
		resolveStopPositions(stops, lineLen, style)
	}

	x0 := int(math.Round(x))
	y0 := int(math.Round(y))
	x1 := int(math.Round(x + w))
	y1 := int(math.Round(y + h))
	if x0 >= x1 || y0 >= y1 {
		return
	}

	// Clip drawing bounds to the active clip region (overflow:hidden, CSS clip).
	// Direct pixel writes bypass mazzy's rasterizer, so we read mazzy's clip
	// bounds via DrawContext.ClipBounds() and enforce them on the write loop.
	clipB := r.dc.ClipBounds()
	if x0 < clipB.Min.X {
		x0 = clipB.Min.X
	}
	if y0 < clipB.Min.Y {
		y0 = clipB.Min.Y
	}
	if x1 > clipB.Max.X {
		x1 = clipB.Max.X
	}
	if y1 > clipB.Max.Y {
		y1 = clipB.Max.Y
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}

	// Original (unclipped) gradient extent for position calculation.
	origX0 := int(math.Round(x))
	origY0 := int(math.Round(y))
	origX1 := int(math.Round(x + w))
	origY1 := int(math.Round(y + h))
	gradW := origX1 - origX0
	gradH := origY1 - origY0
	if gradW <= 0 || gradH <= 0 {
		return
	}

	// wrapPos wraps a gradient position for repeating gradients.
	// For repeating-linear-gradient, the pattern tiles between the first
	// and last stop positions.
	startPos := 0.0
	if repeating && len(stops) > 0 {
		startPos = stops[0].pos
	}
	wrapPos := func(pos float64) float64 {
		if !repeating {
			return pos
		}
		pos = pos - startPos
		pos = math.Mod(pos, repeatLen)
		if pos < 0 {
			pos += repeatLen
		}
		return pos + startPos
	}

	if math.Abs(dx) < 1e-6 {
		// Vertical gradient.
		for py := y0; py < y1; py++ {
			var pos float64
			if dy > 0 {
				pos = float64(py-origY0) / float64(gradH) * lineLen
			} else {
				pos = float64(origY1-1-py) / float64(gradH) * lineLen
			}
			c := interpolateGradientColor(stops, wrapPos(pos))
			if c.A == 0 {
				continue
			}
			for px := x0; px < x1; px++ {
				blendGradientPixel(r.target, px, py, c)
			}
		}
	} else if math.Abs(dy) < 1e-6 {
		// Horizontal gradient.
		for px := x0; px < x1; px++ {
			var pos float64
			if dx > 0 {
				pos = float64(px-origX0) / float64(gradW) * lineLen
			} else {
				pos = float64(origX1-1-px) / float64(gradW) * lineLen
			}
			c := interpolateGradientColor(stops, wrapPos(pos))
			if c.A == 0 {
				continue
			}
			for py := y0; py < y1; py++ {
				blendGradientPixel(r.target, px, py, c)
			}
		}
	} else {
		// Diagonal gradient: per-pixel projection.
		cx := x + w/2
		cy := y + h/2
		for py := y0; py < y1; py++ {
			for px := x0; px < x1; px++ {
				projX := float64(px) + 0.5 - cx
				projY := float64(py) + 0.5 - cy
				pos := projX*dx + projY*dy + lineLen/2
				c := interpolateGradientColor(stops, wrapPos(pos))
				if c.A == 0 {
					continue
				}
				blendGradientPixel(r.target, px, py, c)
			}
		}
	}
}

// blendGradientPixel composites a gradient color stop (which carries
// straight, non-premultiplied alpha as produced by interpolateGradientColor)
// onto an image.RGBA pixel using Porter-Duff source-over.
//
// interpolateGradientColor returns straight-alpha colors (interpolated
// premultiplied, then un-premultiplied), but image.RGBA stores premultiplied
// alpha — so a semi-transparent stop
// must be premultiplied and composited over whatever was painted behind
// the gradient layer (e.g. the element's background-color), not written
// raw. For a fully opaque stop (A == 255) this is exactly a replace, so
// opaque gradients are unaffected.
func blendGradientPixel(img *image.RGBA, px, py int, c color.RGBA) {
	if c.A == 255 {
		img.SetRGBA(px, py, c)
		return
	}
	sa := uint32(c.A)
	// Premultiply the source.
	sr := uint32(c.R) * sa / 255
	sg := uint32(c.G) * sa / 255
	sb := uint32(c.B) * sa / 255
	inv := uint32(255) - sa
	d := img.RGBAAt(px, py)
	img.SetRGBA(px, py, color.RGBA{
		R: uint8(sr + uint32(d.R)*inv/255),
		G: uint8(sg + uint32(d.G)*inv/255),
		B: uint8(sb + uint32(d.B)*inv/255),
		A: uint8(sa + uint32(d.A)*inv/255),
	})
}

// fillSolidGradient fills the box [x,y,w,h] with a single color derived from
// a gradient stop. Used for degenerate gradients (e.g. all stops at the same
// position) per CSS Images 3 §3.4. Respects active clip bounds and uses the
// same straight-alpha → premultiplied compositing path as the normal
// gradient painter.
func (r *Renderer) fillSolidGradient(s gradientStop, x, y, w, h float64) {
	x0 := int(math.Round(x))
	y0 := int(math.Round(y))
	x1 := int(math.Round(x + w))
	y1 := int(math.Round(y + h))
	if x0 >= x1 || y0 >= y1 {
		return
	}
	clipB := r.dc.ClipBounds()
	if x0 < clipB.Min.X {
		x0 = clipB.Min.X
	}
	if y0 < clipB.Min.Y {
		y0 = clipB.Min.Y
	}
	if x1 > clipB.Max.X {
		x1 = clipB.Max.X
	}
	if y1 > clipB.Max.Y {
		y1 = clipB.Max.Y
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}
	c := color.RGBA{
		R: uint8(clamp01(s.r) * 255),
		G: uint8(clamp01(s.g) * 255),
		B: uint8(clamp01(s.b) * 255),
		A: uint8(clamp01(s.a) * 255),
	}
	if c.A == 0 {
		return
	}
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			blendGradientPixel(r.target, px, py, c)
		}
	}
}

// resolveLhRlhInGradient substitutes `<n>lh` and `<n>rlh` dimension tokens in
// the gradient value string with their resolved px equivalents based on the
// supplied element style. Other `lh`/`rlh` occurrences (e.g. within identifier
// names) are not touched — we only substitute when the suffix is preceded by
// a number, matching CSS dimension-token syntax.
//
// Blink reference: third_party/blink/renderer/core/css/css_to_length_conversion_data.cc
// (Chromium @ 4883d11fef) — `LineHeightSize::Lh()` / `LineHeightSize::Rlh()`
// resolve `lh`/`rlh` against the element's font + line-height; in louis14 we
// resolve at parse time by textual substitution.
func resolveLhRlhInGradient(val string, style *css.Style) string {
	if style == nil {
		return val
	}
	if !strings.Contains(val, "lh") {
		return val
	}
	lh := style.GetLineHeight()
	// For rlh we want the root element's line-height. In louis14 we don't
	// currently have a cheap root-style accessor at the renderer; fall back
	// to the same line-height (which matches the spec for the root element
	// itself, and is the common case in our line-height tests).
	rlh := lh
	var out strings.Builder
	i := 0
	for i < len(val) {
		// Find the start of a numeric token.
		c := val[i]
		isNumStart := (c >= '0' && c <= '9') || c == '.' || c == '+' || c == '-'
		if !isNumStart {
			out.WriteByte(c)
			i++
			continue
		}
		// Scan numeric prefix.
		end := numericPrefixEnd(val[i:])
		if end == 0 {
			out.WriteByte(c)
			i++
			continue
		}
		numStr := val[i : i+end]
		num, err := strconv.ParseFloat(numStr, 64)
		if err != nil {
			out.WriteString(numStr)
			i += end
			continue
		}
		// Check unit suffix: rlh has priority over lh because it includes lh
		// as a substring.
		rest := val[i+end:]
		switch {
		case strings.HasPrefix(rest, "rlh") && !isUnitContinuation(rest, 3):
			out.WriteString(strconv.FormatFloat(num*rlh, 'f', -1, 64))
			out.WriteString("px")
			i += end + 3
		case strings.HasPrefix(rest, "lh") && !isUnitContinuation(rest, 2):
			out.WriteString(strconv.FormatFloat(num*lh, 'f', -1, 64))
			out.WriteString("px")
			i += end + 2
		default:
			out.WriteString(numStr)
			i += end
		}
	}
	return out.String()
}

// isUnitContinuation reports whether the character after a unit suffix at
// position `unitLen` is itself an identifier character, which would mean
// the suffix is part of a longer identifier (and not a real unit token).
func isUnitContinuation(s string, unitLen int) bool {
	if unitLen >= len(s) {
		return false
	}
	c := s[unitLen]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') || c == '_' || c == '-'
}

// numericPrefixEnd returns the index of the first character in s that is
// not part of a CSS numeric token (optional sign, digits, decimal point,
// optional scientific exponent). Mirrors css.numericPrefixEnd; duplicated
// here to keep gradient.go self-contained at the render layer.
func numericPrefixEnd(s string) int {
	end := 0
	if end < len(s) && (s[end] == '+' || s[end] == '-') {
		end++
	}
	sawDigit := false
	for end < len(s) {
		c := s[end]
		if c >= '0' && c <= '9' {
			sawDigit = true
			end++
		} else if c == '.' {
			end++
		} else {
			break
		}
	}
	if end < len(s) && (s[end] == 'e' || s[end] == 'E') {
		expStart := end
		end++
		if end < len(s) && (s[end] == '+' || s[end] == '-') {
			end++
		}
		expDigits := false
		for end < len(s) && s[end] >= '0' && s[end] <= '9' {
			expDigits = true
			end++
		}
		if !expDigits {
			end = expStart
		}
	}
	if !sawDigit {
		return 0
	}
	return end
}

// drawGradient dispatches to the appropriate per-type gradient renderer
// based on the value's function prefix.
//
// Blink reference: third_party/blink/renderer/platform/graphics/gradient_generated_image.cc
// (Chromium @ 4883d11fef) — `GradientGeneratedImage::Draw` dispatches on
// `GetType()` internally. In louis14 we keep separate per-type renderers
// because each type's geometry (line, radii, angle) doesn't share enough
// structure to warrant a single Draw().
func (r *Renderer) drawGradient(gradVal string, x, y, w, h float64, style *css.Style) {
	if style == nil {
		style = css.NewStyle() // no element: the initial style
	}
	resolved := resolveLhRlhInGradient(gradVal, style)
	lower := strings.ToLower(strings.TrimSpace(resolved))
	switch {
	case strings.HasPrefix(lower, "linear-gradient(") || strings.HasPrefix(lower, "repeating-linear-gradient("):
		r.drawLinearGradient(resolved, x, y, w, h, style)
	case strings.HasPrefix(lower, "radial-gradient(") || strings.HasPrefix(lower, "repeating-radial-gradient("):
		r.drawRadialGradient(resolved, x, y, w, h, style)
	case strings.HasPrefix(lower, "conic-gradient(") || strings.HasPrefix(lower, "repeating-conic-gradient("):
		r.drawConicGradient(resolved, x, y, w, h, style)
	}
}

// parseRadialGradient parses radial-gradient(...) / repeating-radial-gradient(...).
// Returns center (cx, cy), radii (rx, ry), the stop list (raw, pre-normalization),
// the repeating flag, and ok.
//
// Blink reference: third_party/blink/renderer/core/css/css_gradient_value.cc
// (Chromium @ 4883d11fef) — `CSSGradientValue` for radial parses shape, size,
// position keyword, and stop list separately; we mirror that split.
func parseRadialGradient(val string, boxW, boxH float64, style *css.Style) (cx, cy, rx, ry float64, stops []gradientStop, ok bool, repeating bool) {
	lower := strings.ToLower(strings.TrimSpace(val))
	var prefixLen int
	if strings.HasPrefix(lower, "repeating-radial-gradient(") {
		prefixLen = len("repeating-radial-gradient(")
		repeating = true
	} else if strings.HasPrefix(lower, "radial-gradient(") {
		prefixLen = len("radial-gradient(")
	} else {
		return 0, 0, 0, 0, nil, false, false
	}
	args := gradientArguments(val, prefixLen)
	if len(args) < 2 {
		return 0, 0, 0, 0, nil, false, false
	}

	first := strings.TrimSpace(args[0])
	stopsStart := 0
	// The first arg may contain shape/size/position info, or it may be a
	// color stop. Try to detect by looking for shape/size keywords or
	// length-only tokens and "at <position>".
	configPart, posPart := splitOnAtKeyword(first)
	cx, cy = parseRadialPositionPart(posPart, boxW, boxH, style)
	rx, ry, parsedConfig := parseRadialConfigPart(configPart, cx, cy, boxW, boxH, style)
	if parsedConfig || posPart != "" {
		stopsStart = 1
	}

	// Parse color stops.
	stops = make([]gradientStop, 0, len(args)-stopsStart)
	for _, a := range args[stopsStart:] {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		expanded := parseColorStops(a, style)
		stops = append(stops, expanded...)
	}
	if len(stops) < 2 {
		return 0, 0, 0, 0, nil, false, false
	}

	return cx, cy, rx, ry, stops, true, repeating
}

// splitOnAtKeyword splits a string on the first " at " keyword. The "at"
// keyword separates shape/size config from the position in
// radial-gradient/conic-gradient first-argument syntax.
func splitOnAtKeyword(s string) (config, pos string) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "at ") {
		return "", strings.TrimSpace(s[3:])
	}
	if idx := strings.Index(s, " at "); idx >= 0 {
		return strings.TrimSpace(s[:idx]), strings.TrimSpace(s[idx+4:])
	}
	return s, ""
}

// parseRadialConfigPart parses the shape/size/explicit-radii portion of a
// radial-gradient first argument (i.e. the part before " at ") into the radii
// of the ending shape centred at (cx, cy) in the boxW x boxH box. With
// nothing to read, those are the default ellipse to the farthest corner.
// matched reports that a shape, size or length was consumed.
func parseRadialConfigPart(config string, cx, cy, boxW, boxH float64, style *css.Style) (rx, ry float64, matched bool) {
	shape, size := "ellipse", "farthest-corner"
	var lengthTokens []string
	// A dimension of a unit that does not resolve is counted, so that a
	// size keyword applies rather than a misreading of the syntax.
	unknownLengths := 0
tokens:
	for _, tok := range splitStopPositionTokens(config) {
		switch {
		case tok == "circle" || tok == "ellipse":
			shape = tok
			matched = true
		case tok == "closest-side" || tok == "farthest-side" ||
			tok == "closest-corner" || tok == "farthest-corner":
			size = tok
			matched = true
		case isRadiusToken(tok, style):
			lengthTokens = append(lengthTokens, tok)
			matched = true
		case isDimensionLikeToken(tok) || css.IsMathFunction(tok):
			unknownLengths++
			matched = true
		case !matched:
			break tokens // not a shape or size: a color stop
		}
	}
	switch len(lengthTokens) {
	case 1:
		// Beside an unresolved second length, the shape stays and the
		// resolved one serves both axes.
		if unknownLengths == 0 {
			shape = "circle"
		}
		size = ""
		// A single radius is a <length>: a percentage leaves the default size.
		if _, isPercent := css.ParsePercentage(lengthTokens[0]); !isPercent {
			if r, ok := resolveRadialRadius(lengthTokens[0], boxW, style); ok {
				return r, r, matched
			}
		}
	case 2:
		shape, size = "ellipse", ""
		x, okX := resolveRadialRadius(lengthTokens[0], boxW, style)
		y, okY := resolveRadialRadius(lengthTokens[1], boxH, style)
		if okX && okY {
			return x, y, matched
		}
	}
	rx, ry = computeRadialRadii(shape, size, cx, cy, boxW, boxH)
	return rx, ry, matched
}

// isRadiusToken reports whether tok is written as a radius: a
// <length-percentage>, or the bare number louis14 takes as px.
func isRadiusToken(tok string, style *css.Style) bool {
	// A math function is a radius even if it does not evaluate. A radius
	// with a container unit is unreadable; stops and positions evaluate a
	// math function holding one against the viewport.
	if css.IsMathFunction(tok) {
		return !hasContainerUnit(tok)
	}
	if _, ok := resolveGradientLengthPercentage(tok, 0, style); ok {
		return true
	}
	_, err := strconv.ParseFloat(tok, 64)
	return err == nil
}

// resolveRadialRadius resolves one explicit radius: a percentage of
// widthOrHeight, else a length, a math result clamped to be non-negative
// (ResolveRadius, core/css/css_gradient_value.cc:1826-1842). A negative
// literal does not parse (ConsumeRadialGradient,
// core/css/properties/css_parsing_utils.cc:3205-3225), both
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b. Blink rejects only math mixing
// lengths and percentages; louis14 rejects any math holding a percentage.
func resolveRadialRadius(tok string, widthOrHeight float64, style *css.Style) (float64, bool) {
	if v, err := strconv.ParseFloat(tok, 64); err == nil {
		return v, v >= 0
	}
	if css.IsMathFunctionWithPercent(tok) {
		return 0, false
	}
	v, ok := resolveGradientLengthPercentage(tok, widthOrHeight, style)
	if css.IsMathFunction(tok) {
		v = math.Max(v, 0)
	}
	return v, ok && v >= 0
}

// isDimensionLikeToken returns true if s syntactically looks like a CSS
// numeric dimension token (number followed by a letter-only unit).
// Examples: "50cqi" → true, "1lh" → true, "circle" → false. Used by the
// radial-gradient config parser to recognize and skip unresolvable
// length units rather than treating them as unrecognized non-length
// tokens.
func isDimensionLikeToken(s string) bool {
	end := numericPrefixEnd(s)
	if end == 0 || end == len(s) {
		return false
	}
	for i := end; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return false
		}
	}
	return true
}

// parseRadialPositionPart resolves the <position> after "at" to a point in
// the boxW x boxH box, as PositionFromValue
// (core/css/css_gradient_value.cc:839-902 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An axis it cannot read stays
// centred.
func parseRadialPositionPart(pos string, boxW, boxH float64, style *css.Style) (x, y float64) {
	x, y = boxW/2, boxH/2
	// splitStopPositionTokens keeps a paren-balanced math call together as
	// one token so `calc(50px + 50%) calc(100% - 30px)` parses as two
	// tokens, not five.
	tokens := splitStopPositionTokens(pos)
	// A side keyword names its own axis; any other token is of the axis it
	// is given for. "center" reads as neither, and both axes start centred.
	set := func(tok string, edgeDistance float64, axis *float64) {
		switch tok {
		case "left":
			x = 0
		case "right":
			x = boxW
		case "top":
			y = 0
		case "bottom":
			y = boxH
		default:
			if v, ok := resolveGradientLengthPercentage(tok, edgeDistance, style); ok {
				*axis = v
			}
		}
	}
	if len(tokens) > 0 {
		set(tokens[0], boxW, &x)
	}
	if len(tokens) > 1 {
		set(tokens[1], boxH, &y)
	}
	return x, y
}

// computeRadialRadii returns rx, ry for the given size keyword. Cx/cy are
// the resolved center in box-local px coordinates; boxW/boxH are the
// rendering area dimensions.
//
// Blink reference: third_party/blink/renderer/core/css/css_gradient_value.cc
// (Chromium @ 4883d11fef) — `CSSGradientValue::ResolveRadius` (radial branch)
// computes the corner-shape radii via the EllipseRadius helper, which keeps
// the ellipse's aspect ratio equal to that of the corresponding
// closest-side/farthest-side rectangle and passes through the chosen corner:
//
//	a² = x² + y²·aspect²
//	rx = a, ry = a / aspect
//
// where (x, y) is the offset from center to the chosen corner and
// `aspect = sideX / sideY` (using the closest-side rectangle for
// closest-corner, farthest-side rectangle for farthest-corner). The distance
// to a side is absolute, for a centre outside the box (RadiusToSide,
// css_gradient_value.cc:1846-1864 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func computeRadialRadii(shape, size string, cx, cy, boxW, boxH float64) (rx, ry float64) {
	dLeft := math.Abs(cx)
	dRight := math.Abs(boxW - cx)
	dTop := math.Abs(cy)
	dBottom := math.Abs(boxH - cy)
	switch size {
	case "closest-side":
		if shape == "circle" {
			r := math.Min(math.Min(dLeft, dRight), math.Min(dTop, dBottom))
			return r, r
		}
		return math.Min(dLeft, dRight), math.Min(dTop, dBottom)
	case "farthest-side":
		if shape == "circle" {
			r := math.Max(math.Max(dLeft, dRight), math.Max(dTop, dBottom))
			return r, r
		}
		return math.Max(dLeft, dRight), math.Max(dTop, dBottom)
	case "closest-corner":
		nearX := math.Min(dLeft, dRight)
		nearY := math.Min(dTop, dBottom)
		if shape == "circle" {
			r := math.Hypot(nearX, nearY)
			return r, r
		}
		// Ellipse with closest-side rectangle's aspect ratio.
		sideX := math.Min(dLeft, dRight)
		sideY := math.Min(dTop, dBottom)
		return ellipseRadius(nearX, nearY, sideX, sideY)
	default: // farthest-corner
		farX := math.Max(dLeft, dRight)
		farY := math.Max(dTop, dBottom)
		if shape == "circle" {
			r := math.Hypot(farX, farY)
			return r, r
		}
		// Ellipse with farthest-side rectangle's aspect ratio.
		sideX := math.Max(dLeft, dRight)
		sideY := math.Max(dTop, dBottom)
		return ellipseRadius(farX, farY, sideX, sideY)
	}
}

// ellipseRadius computes (rx, ry) for an ellipse that passes through
// offset (x, y) from center and whose aspect ratio matches sideX/sideY.
// Formula: a² = x² + y²·(sideX/sideY)², rx = a, ry = a · (sideY/sideX).
// Mirrors Blink's `EllipseRadius` in core/css/css_gradient_value.cc @
// 4883d11fef.
func ellipseRadius(x, y, sideX, sideY float64) (rx, ry float64) {
	if sideY <= 1e-9 {
		return 0, 0
	}
	aspect := sideX / sideY
	rx = math.Sqrt(x*x + y*y*aspect*aspect)
	if aspect <= 1e-9 {
		return rx, 0
	}
	ry = rx / aspect
	return rx, ry
}

// drawRadialGradient renders a radial-gradient (or repeating-radial-gradient)
// at the box (x, y, w, h). Stop positions resolve against the gradient line
// length, which is the principal radius rx (Blink's choice for ellipse
// gradients @ 4883d11fef).
func (r *Renderer) drawRadialGradient(gradVal string, x, y, w, h float64, style *css.Style) {
	cx, cy, rx, ry, stops, ok, repeating := parseRadialGradient(gradVal, w, h, style)
	if !ok {
		return
	}
	// Translate center into screen coords.
	cx += x
	cy += y

	// Resolve stops against rx (the principal radius). For repeating,
	// percentages still resolve against rx, then the pattern cycles.
	resolveStopPositions(stops, rx, style)

	var repeatLen float64
	if repeating {
		repeatLen = stops[len(stops)-1].pos - stops[0].pos
		if repeatLen <= 1e-9 {
			// All stops collapsed: solid color = last stop.
			r.fillSolidGradient(stops[len(stops)-1], x, y, w, h)
			return
		}
	}

	x0 := int(math.Round(x))
	y0 := int(math.Round(y))
	x1 := int(math.Round(x + w))
	y1 := int(math.Round(y + h))
	if x0 >= x1 || y0 >= y1 {
		return
	}
	clipB := r.dc.ClipBounds()
	if x0 < clipB.Min.X {
		x0 = clipB.Min.X
	}
	if y0 < clipB.Min.Y {
		y0 = clipB.Min.Y
	}
	if x1 > clipB.Max.X {
		x1 = clipB.Max.X
	}
	if y1 > clipB.Max.Y {
		y1 = clipB.Max.Y
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}

	// rxRy ratio: the gradient is iso-distance ellipses (rx, ry) scaled with
	// the principal rx. For a point (px, py), the gradient parameter is
	// sqrt((dx/(rx/rx))^2 + (dy/(ry/rx*rx))^2) * rx
	// Equivalently: normalize (dx, dy) by (rx, ry), then the gradient
	// parameter is the magnitude scaled back by rx.
	if rx <= 1e-9 || ry <= 1e-9 {
		// Degenerate radii — paint as solid last stop.
		r.fillSolidGradient(stops[len(stops)-1], x, y, w, h)
		return
	}
	rxRy := rx / ry

	startPos := 0.0
	if repeating {
		startPos = stops[0].pos
	}
	wrapPos := func(pos float64) float64 {
		if !repeating {
			return pos
		}
		pos = pos - startPos
		pos = math.Mod(pos, repeatLen)
		if pos < 0 {
			pos += repeatLen
		}
		return pos + startPos
	}

	for py := y0; py < y1; py++ {
		dy := float64(py) + 0.5 - cy
		for px := x0; px < x1; px++ {
			dx := float64(px) + 0.5 - cx
			// Iso-distance ellipse: scale dy by rxRy so distance is in
			// units of rx along both axes.
			ed := math.Hypot(dx, dy*rxRy)
			c := interpolateGradientColor(stops, wrapPos(ed))
			if c.A == 0 {
				continue
			}
			blendGradientPixel(r.target, px, py, c)
		}
	}
}

// parseConicGradient parses conic-gradient(...) / repeating-conic-gradient(...).
// Returns center (cx, cy) in box-local px, from-angle in degrees, the stop
// list (with positions stored as fractions of one full turn), repeating
// flag, and ok.
//
// Blink reference: third_party/blink/renderer/core/css/css_gradient_value.cc
// (Chromium @ 4883d11fef) — `CSSGradientValue` conic parsing handles
// "[from <angle>]? [at <position>]?, <color-stop-list>".
func parseConicGradient(val string, boxW, boxH float64, style *css.Style) (cx, cy, fromDeg float64, stops []gradientStop, ok bool, repeating bool) {
	lower := strings.ToLower(strings.TrimSpace(val))
	var prefixLen int
	if strings.HasPrefix(lower, "repeating-conic-gradient(") {
		prefixLen = len("repeating-conic-gradient(")
		repeating = true
	} else if strings.HasPrefix(lower, "conic-gradient(") {
		prefixLen = len("conic-gradient(")
	} else {
		return 0, 0, 0, nil, false, false
	}
	// A single color stop with two positions ("green 0 0") already yields
	// the two stops the grammar requires, so the stop count is checked after
	// expansion below, not on the raw argument count.
	args := gradientArguments(val, prefixLen)
	if len(args) == 0 {
		return 0, 0, 0, nil, false, false
	}

	cx, cy = boxW/2, boxH/2
	fromDeg = 0

	first := strings.TrimSpace(args[0])
	stopsStart := 0

	if strings.HasPrefix(first, "from ") || strings.Contains(first, " at ") || strings.HasPrefix(first, "at ") {
		remaining := first
		if strings.HasPrefix(remaining, "from ") {
			remaining = strings.TrimSpace(remaining[5:])
			if atIdx := strings.Index(remaining, " at "); atIdx >= 0 {
				angleStr := strings.TrimSpace(remaining[:atIdx])
				if deg, ok2 := parseAngleDegRender(angleStr); ok2 {
					fromDeg = deg
				}
				remaining = strings.TrimSpace(remaining[atIdx+4:])
			} else {
				if deg, ok2 := parseAngleDegRender(strings.TrimSpace(remaining)); ok2 {
					fromDeg = deg
				}
				remaining = ""
			}
		}
		cx, cy = parseRadialPositionPart(strings.TrimPrefix(remaining, "at "), boxW, boxH, style)
		stopsStart = 1
	}

	// Parse color stops with angle/percent positions. We re-use
	// parseConicColorStops which interprets "%" as fraction-of-turn and
	// angles in deg/grad/rad/turn.
	stops = make([]gradientStop, 0, len(args)-stopsStart)
	for _, a := range args[stopsStart:] {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		expanded := parseConicColorStops(a, style)
		stops = append(stops, expanded...)
	}
	if len(stops) < 2 {
		return 0, 0, 0, nil, false, false
	}

	return cx, cy, fromDeg, stops, true, repeating
}

// parseConicColorStops parses a single conic color-stop token, allowing one
// or two positions per stop (e.g. "black 0 25%" → two stops). Positions
// may be percentages (treated as fraction-of-turn) or angles in
// deg/grad/rad/turn. The returned stops carry their position in
// fraction-of-turn (0..1 nominal, can go outside for extrapolation), with
// isPercent=false because we've already converted to a uniform unit.
func parseConicColorStops(s string, style *css.Style) []gradientStop {
	colorStr, posStr := css.SplitGradientColorStop(s)
	base, colorOk := resolveStopColor(colorStr, style)
	if !colorOk {
		return nil
	}
	if posStr == "" {
		return []gradientStop{base}
	}
	tokens := strings.Fields(posStr)
	parsePos := func(tok string) (float64, bool) {
		// Bare "0" = 0% per CSS Images: a zero with no unit is permitted in
		// stop-position context.
		if tok == "0" {
			return 0, true
		}
		if strings.HasSuffix(tok, "%") {
			v, err := strconv.ParseFloat(strings.TrimSuffix(tok, "%"), 64)
			if err == nil {
				return v / 100.0, true
			}
			return 0, false
		}
		if deg, ok := parseAngleDegRender(tok); ok {
			return deg / 360.0, true
		}
		return 0, false
	}
	if len(tokens) == 2 {
		p1, ok1 := parsePos(tokens[0])
		p2, ok2 := parsePos(tokens[1])
		if ok1 && ok2 {
			s1 := base
			s1.pos = p1
			s1.posIsSet = true
			s2 := base
			s2.pos = p2
			s2.posIsSet = true
			return []gradientStop{s1, s2}
		}
	}
	if pos, ok := parsePos(posStr); ok {
		base.pos = pos
		base.posIsSet = true
	}
	return []gradientStop{base}
}

// parseAngleDegRender parses a CSS <angle> token returning degrees.
// Accepts deg, grad, rad, turn (CSS Values 3 §6.2).
func parseAngleDegRender(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	end := numericPrefixEnd(s)
	if end == 0 || end == len(s) {
		// Bare 0 isn't an angle, but accepted as zero in some contexts.
		if num, err := strconv.ParseFloat(s, 64); err == nil && num == 0 {
			return 0, true
		}
		return 0, false
	}
	num, err := strconv.ParseFloat(s[:end], 64)
	if err != nil {
		return 0, false
	}
	switch strings.ToLower(s[end:]) {
	case "deg":
		return num, true
	case "grad":
		return num * 360 / 400, true
	case "rad":
		return num * 180 / math.Pi, true
	case "turn":
		return num * 360, true
	}
	return 0, false
}

// drawConicGradient renders a conic-gradient (or repeating-conic-gradient).
// Stop positions are in fraction-of-turn (0..1). For each pixel, the angle
// from center (clockwise from the from-angle, mod 1.0 for repeating) is
// computed and the color interpolated.
//
// Blink reference: third_party/blink/renderer/platform/graphics/gradient_generated_image.cc
// (Chromium @ 4883d11fef) — `GradientGeneratedImage::Draw` dispatches the
// conic-case inside the base class; the painter walks each pixel computing
// atan2 and interpolating.
func (r *Renderer) drawConicGradient(gradVal string, x, y, w, h float64, style *css.Style) {
	cx, cy, fromDeg, stops, ok, repeating := parseConicGradient(gradVal, w, h, style)
	if !ok {
		return
	}
	cx += x
	cy += y

	// Stop positions are already in fraction-of-turn units; "lineLen" = 1.
	resolveStopPositions(stops, 1.0, style)

	var repeatLen float64
	if repeating {
		repeatLen = stops[len(stops)-1].pos - stops[0].pos
		if repeatLen <= 1e-9 {
			r.fillSolidGradient(stops[len(stops)-1], x, y, w, h)
			return
		}
	}

	x0 := int(math.Round(x))
	y0 := int(math.Round(y))
	x1 := int(math.Round(x + w))
	y1 := int(math.Round(y + h))
	if x0 >= x1 || y0 >= y1 {
		return
	}
	clipB := r.dc.ClipBounds()
	if x0 < clipB.Min.X {
		x0 = clipB.Min.X
	}
	if y0 < clipB.Min.Y {
		y0 = clipB.Min.Y
	}
	if x1 > clipB.Max.X {
		x1 = clipB.Max.X
	}
	if y1 > clipB.Max.Y {
		y1 = clipB.Max.Y
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}

	startPos := 0.0
	if repeating {
		startPos = stops[0].pos
	}
	wrapPos := func(pos float64) float64 {
		if !repeating {
			return pos
		}
		pos = pos - startPos
		pos = math.Mod(pos, repeatLen)
		if pos < 0 {
			pos += repeatLen
		}
		return pos + startPos
	}

	// from-angle in radians, measuring CCW from positive-x in math terms but
	// we want CW-from-top in CSS terms. The CSS-zero is "from <angle>"
	// pointing in the from direction; default from=0deg = up (12 o'clock).
	// For a point (px,py), the CSS angle is atan2(dx, -dy) - fromRad,
	// measured CW from the from direction, normalized to [0, 1) by
	// dividing by 2π. Then for non-repeating, positions outside [0,1) are
	// clamped via interpolateGradientColor's end-stop behavior; for
	// repeating, we cycle via wrapPos.
	fromRad := fromDeg * math.Pi / 180.0
	for py := y0; py < y1; py++ {
		dy := float64(py) + 0.5 - cy
		for px := x0; px < x1; px++ {
			dx := float64(px) + 0.5 - cx
			// CSS conic: 0 is at the top (-y), positive is clockwise.
			// In screen coords (y grows down), this is atan2(dx, -dy).
			ang := math.Atan2(dx, -dy) - fromRad
			// Normalize to [0, 2π).
			for ang < 0 {
				ang += 2 * math.Pi
			}
			for ang >= 2*math.Pi {
				ang -= 2 * math.Pi
			}
			pos := ang / (2 * math.Pi)
			c := interpolateGradientColor(stops, wrapPos(pos))
			if c.A == 0 {
				continue
			}
			blendGradientPixel(r.target, px, py, c)
		}
	}
}
