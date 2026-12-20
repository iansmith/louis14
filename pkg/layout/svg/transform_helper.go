package svg

import (
	"strconv"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// Every reference to svg_transform.h, svg_transform.cc or
// svg_transform_list.cc in this file is third_party/blink/renderer/core/svg/
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// SVGTransformType is blink::SVGTransformType (svg_transform.h:38-46); its
// values are SVGTransform's SVG_TRANSFORM_* constants (svg_transform.idl:
// 29-35).
type SVGTransformType uint16

const (
	SVGTransformUnknown SVGTransformType = iota
	SVGTransformMatrix
	SVGTransformTranslate
	SVGTransformScale
	SVGTransformRotate
	SVGTransformSkewX
	SVGTransformSkewY
)

// SVGTransform is blink::SVGTransform (svg_transform.h:48-118): one
// function of a transform list, with its type, its angle (rotate, skewX and
// skewY; 0 for the others) and its matrix.
type SVGTransform struct {
	Type   SVGTransformType
	Angle  float64
	Matrix geometry.AffineTransform
}

// SVGTransformList is blink::SVGTransformList (svg_transform_list.h): the
// functions of a `transform`, `gradientTransform` or `patternTransform`
// attribute in order.
type SVGTransformList []SVGTransform

// Concatenate is SVGTransformList::Concatenate (svg_transform_list.cc:
// 215-220): the product of the items' matrices in order, the leftmost
// outermost; the identity for an empty list.
func (l SVGTransformList) Concatenate() geometry.AffineTransform {
	result := geometry.Identity()
	for _, item := range l {
		result = result.Compose(item.Matrix)
	}
	return result
}

// ParseSVGTransformList parses the value of an SVG `transform` attribute
// as defined by SVG 1.1 §7.6 (preserved by SVG 2 §8.5 / §7.5), as
// SVGTransformList::SetValueAsString does (svg_transform_list.cc:426-440,
// over ParseInternal :358-403). The grammar admits a whitespace- or
// comma-separated list of transform functions.
//
// Supported function forms (every form taking optional values applies
// the spec-defined default for the omitted ones):
//
//	translate(tx[, ty])       — ty defaults to 0
//	scale(sx[, sy])           — sy defaults to sx
//	rotate(angle[, cx, cy])   — when (cx, cy) given:
//	                              translate(cx, cy) · rotate(angle) · translate(-cx, -cy)
//	skewX(angle)
//	skewY(angle)
//	matrix(a, b, c, d, e, f)
//
// Whitespace, commas, scientific notation, signs, and negative
// coordinates are all accepted (§7.6 grammar). A value that does not
// parse — unknown function, wrong arity, malformed number — is the empty
// list, not the functions before the error: SetValueAsString clears the
// list on a parse error. So is an empty value.
func ParseSVGTransformList(value string) SVGTransformList {
	p := &svgTransformParser{src: value, i: 0}
	var list SVGTransformList
	for {
		p.skipSeparatorsOrComma()
		if p.atEnd() {
			return list
		}
		name, ok := p.readFunctionName()
		if !ok {
			return nil
		}
		p.skipWhitespace()
		if !p.consume('(') {
			return nil
		}
		args, ok := p.readArgs()
		if !ok {
			return nil
		}
		t, ok := buildSVGTransformFunction(name, args)
		if !ok {
			return nil
		}
		list = append(list, t)
	}
}

// ParseSVGTransform returns the matrix of an SVG `transform` attribute
// value: its SVGTransformList concatenated, the functions composing
// left-to-right (the leftmost is the outermost — i.e. for
// `transform="translate(10,0) rotate(45)"` a point p is mapped as
// translate(rotate(p)), matching how nested <g> elements would stack the
// same transforms). Identity() for an empty or unparsable value.
func ParseSVGTransform(value string) geometry.AffineTransform {
	return ParseSVGTransformList(value).Concatenate()
}

// buildSVGTransformFunction builds the SVGTransform for a single parsed
// SVG transform function (already split into a name and an args list of
// float64), as TransformDataFromValues does (svg_transform_list.cc:
// 159-185). Returns false on bad arity / unknown name.
func buildSVGTransformFunction(name string, args []float64) (SVGTransform, bool) {
	t := SVGTransform{}
	switch {
	case name == "translate" && len(args) == 1:
		t.Type, t.Matrix = SVGTransformTranslate, geometry.Translate(args[0], 0)
	case name == "translate" && len(args) == 2:
		t.Type, t.Matrix = SVGTransformTranslate, geometry.Translate(args[0], args[1])
	case name == "scale" && len(args) == 1:
		t.Type, t.Matrix = SVGTransformScale, geometry.Scale(args[0], args[0])
	case name == "scale" && len(args) == 2:
		t.Type, t.Matrix = SVGTransformScale, geometry.Scale(args[0], args[1])
	case name == "rotate" && len(args) == 1:
		t.Type, t.Matrix = SVGTransformRotate, geometry.Rotate(args[0])
	case name == "rotate" && len(args) == 3:
		// rotate(angle, cx, cy) = translate(cx, cy) · rotate(angle) · translate(-cx, -cy)
		t.Type = SVGTransformRotate
		t.Matrix = geometry.Translate(args[1], args[2]).Compose(geometry.Rotate(args[0])).Compose(geometry.Translate(-args[1], -args[2]))
	case name == "skewX" && len(args) == 1:
		t.Type, t.Matrix = SVGTransformSkewX, geometry.SkewX(args[0])
	case name == "skewY" && len(args) == 1:
		t.Type, t.Matrix = SVGTransformSkewY, geometry.SkewY(args[0])
	case name == "matrix" && len(args) == 6:
		t.Type = SVGTransformMatrix
		t.Matrix = geometry.NewAffineTransform(args[0], args[1], args[2], args[3], args[4], args[5])
	default:
		return SVGTransform{}, false
	}
	switch t.Type {
	case SVGTransformRotate, SVGTransformSkewX, SVGTransformSkewY:
		t.Angle = args[0]
	}
	return t, true
}

// svgTransformParser is a tiny tokenizer over the SVG transform
// attribute string. Mirrors the structure of Blink's parsing in
// SVGTransformList::ParseInternal (svg_transform_list.cc:358-403):
// cursor-based, lenient on whitespace and
// commas, strict on grammar (unknown function or wrong arity fails
// the parse).
type svgTransformParser struct {
	src string
	i   int
}

func (p *svgTransformParser) atEnd() bool { return p.i >= len(p.src) }

func (p *svgTransformParser) peek() byte {
	if p.atEnd() {
		return 0
	}
	return p.src[p.i]
}

func (p *svgTransformParser) consume(b byte) bool {
	if p.atEnd() || p.src[p.i] != b {
		return false
	}
	p.i++
	return true
}

func (p *svgTransformParser) skipWhitespace() {
	for !p.atEnd() {
		switch p.src[p.i] {
		case ' ', '\t', '\n', '\r', '\f':
			p.i++
		default:
			return
		}
	}
}

// skipSeparatorsOrComma skips whitespace plus an optional single comma
// (§7.6 wsp*,?wsp* separator between functions). Multiple commas in a
// row are not allowed and would be caught by readFunctionName's empty
// check.
func (p *svgTransformParser) skipSeparatorsOrComma() {
	p.skipWhitespace()
	if !p.atEnd() && p.src[p.i] == ',' {
		p.i++
		p.skipWhitespace()
	}
}

func (p *svgTransformParser) readFunctionName() (string, bool) {
	start := p.i
	for !p.atEnd() {
		c := p.src[p.i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			p.i++
			continue
		}
		break
	}
	if p.i == start {
		return "", false
	}
	return p.src[start:p.i], true
}

// readArgs reads a parenthesized arglist (the opening '(' has already
// been consumed): a sequence of numbers separated by whitespace and/or
// commas, terminated by ')'. Returns false on unterminated input or a
// non-number where a number was expected.
func (p *svgTransformParser) readArgs() ([]float64, bool) {
	var args []float64
	for {
		p.skipSeparatorsOrComma()
		if p.atEnd() {
			return nil, false
		}
		if p.peek() == ')' {
			p.i++ // consume ')'
			return args, true
		}
		v, ok := p.readNumber()
		if !ok {
			return nil, false
		}
		args = append(args, v)
	}
}

// readNumber consumes an SVG number per §4.2: optional sign, digits,
// optional fractional part, optional exponent. Returns false if no
// number was found.
func (p *svgTransformParser) readNumber() (float64, bool) {
	start := p.i
	// Optional sign.
	if !p.atEnd() && (p.src[p.i] == '+' || p.src[p.i] == '-') {
		p.i++
	}
	// Integer part.
	digitsBefore := 0
	for !p.atEnd() && isDigit(p.src[p.i]) {
		p.i++
		digitsBefore++
	}
	// Fractional part.
	digitsAfter := 0
	if !p.atEnd() && p.src[p.i] == '.' {
		p.i++
		for !p.atEnd() && isDigit(p.src[p.i]) {
			p.i++
			digitsAfter++
		}
	}
	if digitsBefore == 0 && digitsAfter == 0 {
		p.i = start
		return 0, false
	}
	// Exponent.
	if !p.atEnd() && (p.src[p.i] == 'e' || p.src[p.i] == 'E') {
		save := p.i
		p.i++
		if !p.atEnd() && (p.src[p.i] == '+' || p.src[p.i] == '-') {
			p.i++
		}
		expDigits := 0
		for !p.atEnd() && isDigit(p.src[p.i]) {
			p.i++
			expDigits++
		}
		if expDigits == 0 {
			// Bare 'e' is not part of this number — roll back.
			p.i = save
		}
	}
	v, err := strconv.ParseFloat(p.src[start:p.i], 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// ParseCSSTransformForSVG returns the CSS transform (the translate, rotate
// and scale properties and the `transform` list) of an SVG element's
// computed style as an AffineTransform, applied
// through ComputedStyle::ApplyTransform and flattened with
// AffineTransform::FromTransform, as Blink's SVGElement::CalculateTransform
// does (core/svg/svg_element.cc; computed_style.cc:1434-1496 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Percentages and
// transform-origin resolve against n's reference box (ComputeReferenceBox,
// viewport the nearest SVG viewport's size). The UA stylesheet gives SVG
// elements transform-origin: 0 0, the reference box's origin.
func ParseCSSTransformForSVG(n SVGNode, style *css.Style, viewport geometry.SizeF) geometry.AffineTransform {
	if style == nil || !style.HasTransform() {
		return geometry.Identity()
	}
	referenceBox := ComputeReferenceBox(n, style, viewport)
	return aroundSVGTransformOrigin(style, referenceBox, svgCSSTransform(style, css.IncludeTransformOperations, referenceBox))
}

// ComputeReferenceBox returns the box n's CSS transform resolves
// percentages and transform-origin against, by its used transform-box: the
// object bounding box for fill-box, the stroke bounding box for stroke-box,
// and the nearest SVG viewport (viewport, SVGViewportResolver::
// ResolveViewport) at the origin for view-box. Mirrors
// TransformHelper::ComputeReferenceBox (core/layout/svg/
// transform_helper.cc:93-117 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b);
// louis14 has no zoom, so the reference box is never scaled.
func ComputeReferenceBox(n SVGNode, style *css.Style, viewport geometry.SizeF) geometry.RectF {
	if style != nil {
		switch style.UsedTransformBox(css.TransformBoxContextSvg) {
		case css.TransformBoxFillBox:
			return n.ObjectBoundingBox()
		case css.TransformBoxStrokeBox:
			return n.StrokeBoundingBox()
		}
	}
	return geometry.RectF{Size: viewport}
}

// svgCSSTransform evaluates style's CSS transform for an SVG element —
// ComputedStyle::ApplyTransform flattened by AffineTransform::FromTransform —
// with or without the `transform` list, its percentages against
// referenceBox and without transform-origin, which
// aroundSVGTransformOrigin applies around the whole transform (the one
// definition both ParseCSSTransformForSVG and ElementTransform use).
func svgCSSTransform(style *css.Style, operations css.ApplyTransformOperations, referenceBox geometry.RectF) geometry.AffineTransform {
	var m geometry.Transform
	style.ApplyTransform(&m, referenceBox, operations, css.ExcludeTransformOrigin, css.IncludeIndependentTransformProperties)
	return geometry.AffineTransformFromTransform(m)
}

// aroundSVGTransformOrigin returns T(origin)·t·T(-origin) for the author's
// transform-origin resolved against referenceBox
// (TransformHelper::ComputeTransformOrigin, transform_helper.cc:173-184);
// with none set, the origin is the SVG UA default 0 0: the reference box
// origin, where t is returned as is when that is (0, 0).
func aroundSVGTransformOrigin(style *css.Style, referenceBox geometry.RectF, t geometry.AffineTransform) geometry.AffineTransform {
	ox, oy := referenceBox.X(), referenceBox.Y()
	if _, authored := style.Properties["transform-origin"]; authored {
		o := style.GetTransformOrigin()
		ox += o.X.ValueForLength(referenceBox.Width())
		oy += o.Y.ValueForLength(referenceBox.Height())
	} else if ox == 0 && oy == 0 {
		return t
	}
	return geometry.Translate(ox, oy).Compose(t).Compose(geometry.Translate(-ox, -oy))
}

// ElementTransform returns the transform an SVG node paints its content
// with, the louis14 counterpart of Blink's LocalSVGTransform. The
// `transform` attribute is a presentation attribute for the CSS
// `transform` property (SVGElement::CollectStyleForPresentationAttribute
// maps it to CSSPropertyID::kTransform, core/svg/svg_element.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a specified CSS `transform`
// replaces it; otherwise the attribute stands in for the transform list,
// after the translate, rotate and scale properties
// (ComputedStyle::ApplyTransform's order). transform-origin wraps the
// whole, attribute included. louis14 keeps the attribute on the node
// rather than in the cascade (LOU-648). Percentages and the origin resolve
// against n's reference box (ComputeReferenceBox, viewport the nearest SVG
// viewport's size), computed only when the result depends on it, as
// Blink's transform_uses_reference_box_ (TransformHelper::
// DependsOnReferenceBox) skips it.
func ElementTransform(n SVGNode, style *css.Style, viewport geometry.SizeF) geometry.AffineTransform {
	if style == nil {
		return n.LocalTransform()
	}
	_, specified := style.Properties["transform"]
	if !specified && !style.HasTransform() {
		// At most the attribute: identity, or pivoting on a view-box
		// origin of (0, 0) unless an author origin moves it.
		local := n.LocalTransform()
		_, authoredOrigin := style.Properties["transform-origin"]
		if local.IsIdentity() || (!authoredOrigin && style.UsedTransformBox(css.TransformBoxContextSvg) == css.TransformBoxViewBox) {
			return local
		}
	}
	referenceBox := ComputeReferenceBox(n, style, viewport)
	t := svgCSSTransform(style, css.ApplyTransformOperations(specified), referenceBox)
	if !specified {
		t = t.Compose(n.LocalTransform())
	}
	return aroundSVGTransformOrigin(style, referenceBox, t)
}
