package svg

import (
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
// over ParseInternal :358-403).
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
// Functions, and the arguments of one, are separated by whitespace, by one
// comma, or by nothing. A value that does not parse — unknown function,
// wrong arity, malformed number, a comma anywhere else — is the empty list,
// not the functions before the error: SetValueAsString clears the list on a
// parse error. So is an empty value.
func ParseSVGTransformList(value string) SVGTransformList {
	p := &svgTransformParser{src: value, i: 0}
	var list SVGTransformList
	// delimParsed is ParseInternal's delim_parsed: a comma after a function
	// has to be followed by another one.
	delimParsed := false
	for {
		p.skipWhitespace()
		if p.atEnd() {
			if delimParsed {
				return nil
			}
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
		p.skipWhitespace()
		delimParsed = p.consume(',')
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
// cursor-based, lenient on whitespace, strict on grammar (unknown
// function, wrong arity or a stray comma fails the parse).
type svgTransformParser struct {
	src string
	i   int
}

func (p *svgTransformParser) atEnd() bool { return p.i >= len(p.src) }

func (p *svgTransformParser) consume(b byte) bool {
	if p.atEnd() || p.src[p.i] != b {
		return false
	}
	p.i++
	return true
}

func (p *svgTransformParser) skipWhitespace() {
	for !p.atEnd() && isSVGSpace(p.src[p.i]) {
		p.i++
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
// been consumed): a sequence of numbers separated by whitespace and at
// most one comma, terminated by ')'. Returns false on unterminated input, a
// non-number where a number was expected, or a comma not followed by a
// number (ParseTransformArgumentsForType's trailing_delimiter,
// svg_transform_list.cc:116-157). Each number is narrowed to a float, as
// ParseNumber reads it (svg_parser_utilities.cc:183-187 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *svgTransformParser) readArgs() ([]float64, bool) {
	var args []float64
	trailingDelimiter := false
	for {
		p.skipWhitespace()
		if p.consume(')') {
			return args, !trailingDelimiter
		}
		v, rest, ok := parseNumberAllowLeadingWhitespace(p.src[p.i:])
		if !ok {
			return nil, false
		}
		p.i = len(p.src) - len(rest)
		args = append(args, float64(float32(v)))
		p.skipWhitespace()
		trailingDelimiter = p.consume(',')
	}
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
//
// The x and y of a <use> translate inside all of it (LayoutSVGTransformable
// Container::UpdateLocalTransform, core/layout/svg/
// layout_svg_transformable_container.cc:93-96 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func ElementTransform(n SVGNode, style *css.Style, viewport geometry.SizeF) geometry.AffineTransform {
	if c, ok := n.(*SVGContainer); ok {
		return c.translated(computeTransform(n, c.transform, style, viewport))
	}
	return computeTransform(n, n.LocalTransform(), style, viewport)
}

// computeTransform is ElementTransform without a <use>'s translation;
// attribute is n's `transform` attribute (TransformHelper::ComputeTransform).
func computeTransform(n SVGNode, attribute geometry.AffineTransform, style *css.Style, viewport geometry.SizeF) geometry.AffineTransform {
	if style == nil {
		return attribute
	}
	_, specified := style.Properties["transform"]
	if !specified && !style.HasTransform() {
		// At most the attribute: identity, or pivoting on a view-box
		// origin of (0, 0) unless an author origin moves it.
		_, authoredOrigin := style.Properties["transform-origin"]
		if attribute.IsIdentity() || (!authoredOrigin && style.UsedTransformBox(css.TransformBoxContextSvg) == css.TransformBoxViewBox) {
			return attribute
		}
	}
	referenceBox := ComputeReferenceBox(n, style, viewport)
	t := svgCSSTransform(style, css.ApplyTransformOperations(specified), referenceBox)
	if !specified {
		t = t.Compose(attribute)
	}
	return aroundSVGTransformOrigin(style, referenceBox, t)
}
