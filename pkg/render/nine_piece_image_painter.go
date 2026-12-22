package render

import (
	"bytes"
	"encoding/xml"
	"image"
	"io"
	"math"
	"regexp"
	"sync"

	"golang.org/x/net/html/charset"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/html"
	"louis14/pkg/images"
	"louis14/pkg/layout"
	"louis14/pkg/layout/svg"
)

// calculateSpaceNeeded mirrors CalculateSpaceNeeded
// (core/paint/nine_piece_image_painter.cc:23-36 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the n whole tiles that fit are
// separated, and preceded and followed, by n+1 equal gaps.
func calculateSpaceNeeded(destination, source float64) (float64, bool) {
	repeatTilesCount := math.Floor(destination / source)
	if repeatTilesCount == 0 {
		return 0, false
	}
	space := destination - source*repeatTilesCount
	space /= repeatTilesCount + 1
	return space, true
}

// tileParameters mirrors TileParameters (nine_piece_image_painter.cc:38-43).
type tileParameters struct {
	scaleFactor float64
	phase       float64
	spacing     float64
}

// computeTileParameters mirrors ComputeTileParameters
// (nine_piece_image_painter.cc:45-73 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// ok is false when nothing should be painted (space with no whole tile).
func computeTileParameters(tileRule css.ENinePieceImageRule, dstExtent, srcExtent float64) (tileParameters, bool) {
	switch tileRule {
	case css.RoundImageRule:
		repetitions := math.Max(1, math.Round(dstExtent/srcExtent))
		return tileParameters{scaleFactor: dstExtent / (srcExtent * repetitions)}, true
	case css.RepeatImageRule:
		// Centre one tile: the pattern is symmetric about the extent's middle.
		return tileParameters{scaleFactor: 1, phase: (dstExtent - srcExtent) / 2}, true
	case css.SpaceImageRule:
		spacing, ok := calculateSpaceNeeded(dstExtent, srcExtent)
		if !ok {
			return tileParameters{}, false
		}
		return tileParameters{scaleFactor: 1, phase: spacing, spacing: spacing}, true
	}
	return tileParameters{scaleFactor: 1}, true
}

// shouldTile mirrors ShouldTile (nine_piece_image_painter.cc:75-85).
func shouldTile(d NinePieceDrawInfo) bool {
	if d.IsCornerPiece {
		return false
	}
	return !(d.TileRule.Horizontal == css.StretchImageRule && d.TileRule.Vertical == css.StretchImageRule)
}

// ninePieceImageSource is the Image a border-image paints
// (StyleImage::GetImage at the size StyleImage::ImageSize resolved).
type ninePieceImageSource struct {
	// img is nil or empty for a valid image with nothing to draw.
	img image.Image
	// unzoomedSize is that size, the units border-image-slice counts in
	// (louis14 has no zoom). img's pixels may be that size rounded or capped;
	// paintPieces' slice_scale carries the difference.
	unzoomedSize geometry.SizeF
}

// paintNinePieceImage paints layer's border-image into rect (the border box)
// and reports whether it did. Mirrors NinePieceImagePainter::Paint
// (core/paint/nine_piece_image_painter.cc:184-243 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), called from
// BoxPainterBase::PaintBorder (core/paint/box_painter_base.cc:1745-1775):
// border-image ignores border-radius and replaces the box border.
func (r *Renderer) paintNinePieceImage(layer *PaintLayer, rect layout.PhysicalRect) bool {
	box := layer.Box
	borderWidths := [4]float64{box.Border.Top, box.Border.Right, box.Border.Bottom, box.Border.Left}
	o := layer.BorderImage.ImageOutsets(borderWidths)
	// rect_with_outsets (:207-209): its unsnapped size is the default object
	// size (:220), its snapped rect is where the pieces go (:151).
	outsets := toLayoutStrut(css.BoxEdge{Top: o[0], Right: o[1], Bottom: o[2], Left: o[3]})
	withOutsets := backgroundPaintRect(rect).ExpandEdges(outsets.Top, outsets.Right, outsets.Bottom, outsets.Left)
	area := geometry.ToPixelSnappedRect(withOutsets)
	if area.Empty() {
		return true
	}

	src, ok := r.acquireNinePieceImageSource(layer, withOutsets.ToRectF().Size)
	if !ok {
		return false
	}
	if src.img != nil && !src.img.Bounds().Empty() {
		r.paintPieces(layer, area, src, [4]int{
			int(borderWidths[0]), int(borderWidths[1]), int(borderWidths[2]), int(borderWidths[3]),
		})
	}
	return true
}

// acquireNinePieceImageSource resolves the StyleImage against the default
// object size (ImageSize, then GetImage at that size,
// nine_piece_image_painter.cc:220-228 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). ok is false when there is no
// image that can render, and the box border paints instead (:204-205).
func (r *Renderer) acquireNinePieceImageSource(layer *PaintLayer, defaultObjectSize geometry.SizeF) (ninePieceImageSource, bool) {
	if layer.BorderImageGenerated != "" {
		// A generated image takes the default object size
		// (StyleGeneratedImage::ImageSize,
		// core/style/style_generated_image.cc:83-87 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), its pixels that size
		// rounded (GeneratedImage::SizeWithConfig,
		// platform/graphics/generated_image.h:42-44 @ a9f50e52).
		img := r.renderGeneratedImage(layer.BorderImageGenerated,
			int(math.Round(defaultObjectSize.Width)), int(math.Round(defaultObjectSize.Height)), layer.Box.Style)
		return ninePieceImageSource{img: img, unzoomedSize: defaultObjectSize}, true
	}
	if layer.BorderImageSource == nil {
		return ninePieceImageSource{}, false
	}
	// The url() resolves as a fill layer's does (loadFillLayerImage reads only
	// the Image). The nine-piece painter takes the respect-orientation from
	// the style (nine_piece_image_painter.cc:218-219 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	loaded := r.loadFillLayerImage(&css.FillLayer{Image: layer.BorderImageSource}, layer.ImageOrientation)
	// An SVG image is sized against the default object size and drawn for a
	// container of that size (StyleFetchedImage::ImageSize and GetImage,
	// core/style/style_fetched_image.cc @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). One with a zero size is
	// still a valid image, so it replaces the border too; one that is a
	// decode error cannot render (StyleFetchedImage::CanRender, :107-109).
	img := loaded.raster
	if svgImg := loaded.svg; svgImg != nil {
		doc := svgDocumentFor(svgImg)
		if !doc.rooted {
			return ninePieceImageSource{}, false
		}
		if doc.drawable {
			size := layout.ConcreteObjectSizeF(naturalSizingInfoForSVG(doc.sizing), defaultObjectSize)
			w := min(int(math.Round(size.Width)), maxEffectBufferDimension)
			h := min(int(math.Round(size.Height)), maxEffectBufferDimension)
			return ninePieceImageSource{img: r.svgImageForContainer(svgImg, size, w, h), unzoomedSize: size}, true
		}
		// Keep the raster loader's drawing of a document the SVG image path
		// would paint blank.
		img, _ = r.loadImageForPaint(layer.BorderImageSource.Data.Absolute, layer.ImageOrientation)
	}
	// A raster image is sliced at its oriented size
	// (image.SizeAsFloat(respect_orientation), :101).
	if img == nil || img.Bounds().Empty() {
		return ninePieceImageSource{}, false
	}
	b := img.Bounds()
	return ninePieceImageSource{img: img, unzoomedSize: geometry.SizeF{Width: float64(b.Dx()), Height: float64(b.Dy())}}, true
}

// svgDocument is what acquireNinePieceImageSource asks of an SVG image's
// document.
type svgDocument struct {
	// rooted: an <svg> element of the SVG namespace is at its root
	// (SVGImage::RootElement,
	// core/svg/graphics/isolated_svg_document_host.cc:208-210 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). SVGImage::DataChanged reports
	// a decode error without one (core/svg/graphics/svg_image.cc:920-923 @
	// a9f50e52). A malformed document has none: its element is the <html> of
	// the error page (core/xml/parser/xml_errors.cc:150-167 @ a9f50e52).
	rooted bool
	// drawable: louis14's SVG image path draws it. pkg/html keeps a name's
	// prefix, so a prefixed <svg:svg> draws nothing there.
	drawable bool
	// sizing is the image's, completed with a viewBox
	// images.GetSVGSizingInfo misses (one written with commas or negative
	// numbers).
	sizing images.SVGSizingInfo
}

// svgDocuments keeps svgDocumentFor's answer for each SVG image; the loader
// shares one *SVGImage per resource body for the life of the process.
var svgDocuments sync.Map // *images.SVGImage → svgDocument

// svgPrefixedTagRE matches the start tag of an svg element with a prefix.
var svgPrefixedTagRE = regexp.MustCompile(`<[\p{L}_][\p{L}\p{N}_.\-]*:svg[\s/>]`)

func svgDocumentFor(img *images.SVGImage) svgDocument {
	if v, ok := svgDocuments.Load(img); ok {
		return v.(svgDocument)
	}
	root, rooted := svgRootElement(img.Data())
	doc := svgDocument{
		rooted:   rooted,
		drawable: rooted && !svgPrefixedTagRE.Match(img.Data()),
		sizing:   img.Sizing,
	}
	for _, a := range root.Attr {
		if doc.sizing.HasViewBox || a.Name.Space != "" || a.Name.Local != "viewBox" {
			continue
		}
		if _, _, w, h, ok := svg.ParseViewBox(a.Value); ok {
			doc.sizing.HasViewBox, doc.sizing.ViewBoxWidth, doc.sizing.ViewBoxHeight = true, w, h
		}
	}
	svgDocuments.Store(img, doc)
	return doc
}

// svgEntityDeclRE matches an internal general entity's declaration.
var svgEntityDeclRE = regexp.MustCompile(`<!ENTITY\s+([^\s%"'>]+)\s+(?:"([^"]*)"|'([^']*)')`)

// svgRootElement returns the document's root element, and whether that is an
// <svg> of the SVG namespace in a well-formed document. louis14 has no XML
// tree builder, so it reads for this alone. Go's decoder is not libxml2: it
// rejects XML 1.1, and accepts duplicate attributes and undeclared prefixes.
func svgRootElement(data []byte) (root xml.StartElement, ok bool) {
	d := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
	d.CharsetReader = charset.NewReaderLabel
	d.Entity = map[string]string{}
	seenRoot := false
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return root, seenRoot
		}
		if err != nil {
			return root, false
		}
		switch t := tok.(type) {
		case xml.Directive:
			for _, m := range svgEntityDeclRE.FindAllSubmatch(t, -1) {
				d.Entity[string(m[1])] = string(m[2]) + string(m[3])
			}
		case xml.StartElement:
			if seenRoot || t.Name.Space != html.SVGNamespaceURI || t.Name.Local != "svg" {
				return root, false
			}
			seenRoot = true
			root = t.Copy()
			if d.Skip() != nil { // the root's subtree; the rest is top level
				return root, false
			}
		case xml.CharData:
			if len(bytes.TrimSpace(t)) > 0 {
				return root, false
			}
		}
	}
}

// renderGeneratedImage rasterises a gradient (StyleGeneratedImage →
// GradientGeneratedImage) into a w×h offscreen image. Shared by border-image
// and background tiling (paintFillLayerImage sizes it to the geometry's
// tile, box_painter_base.cc:1420-1440 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *Renderer) renderGeneratedImage(gradVal string, w, h int, style *css.Style) *image.RGBA {
	buf := image.NewRGBA(image.Rect(0, 0, w, h))
	origDC, origTarget := r.dc, r.target
	r.dc = origDC.NewChildContext(buf)
	r.target = buf
	defer func() { r.dc, r.target = origDC, origTarget }()
	r.drawGradient(gradVal, 0, 0, float64(w), float64(h), style)
	return buf
}

// paintPieces mirrors PaintPieces (nine_piece_image_painter.cc:87-176 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *Renderer) paintPieces(layer *PaintLayer, area image.Rectangle, src ninePieceImageSource, borderWidths [4]int) {
	b := src.img.Bounds()
	imageSize := geometry.SizeF{Width: float64(b.Dx()), Height: float64(b.Dy())}
	sliceScale := geometry.PointF{
		X: imageSize.Width / src.unzoomedSize.Width,
		Y: imageSize.Height / src.unzoomedSize.Height,
	}
	grid := NewNinePieceImageGrid(layer.BorderImage, imageSize, sliceScale, 1, area, borderWidths)
	for piece := TopLeftPiece; piece < maxPiece; piece++ {
		d := grid.GetNinePieceDrawInfo(piece)
		if !d.IsDrawable {
			continue
		}
		if !shouldTile(d) {
			r.drawImageRect(src.img, d.Source, d.Destination, layer.ImageRendering)
			continue
		}
		hTile, hOK := computeTileParameters(d.TileRule.Horizontal, d.Destination.Width(), d.Source.Width()*d.TileScale.X)
		vTile, vOK := computeTileParameters(d.TileRule.Vertical, d.Destination.Height(), d.Source.Height()*d.TileScale.Y)
		if !hOK || !vOK {
			continue
		}
		r.drawImageTiled(src.img, d.Source, d.Destination,
			geometry.PointF{X: d.TileScale.X * hTile.scaleFactor, Y: d.TileScale.Y * vTile.scaleFactor},
			geometry.PointF{X: hTile.phase, Y: vTile.phase},
			geometry.PointF{X: hTile.spacing, Y: vTile.spacing},
			layer.ImageRendering)
	}
}

// subImageF crops img to the source rect (image-local, rounded to pixels).
func subImageF(img image.Image, s geometry.RectF) image.Image {
	b := img.Bounds()
	rr := image.Rect(b.Min.X+int(math.Round(s.X())), b.Min.Y+int(math.Round(s.Y())),
		b.Min.X+int(math.Round(s.Right())), b.Min.Y+int(math.Round(s.Bottom()))).Intersect(b)
	if rr.Empty() {
		return nil
	}
	return img.(interface {
		SubImage(image.Rectangle) image.Image
	}).SubImage(rr)
}

// snapRectF rounds a float rect's edges to device pixels.
func snapRectF(d geometry.RectF) image.Rectangle {
	return image.Rect(int(math.Round(d.X())), int(math.Round(d.Y())),
		int(math.Round(d.Right())), int(math.Round(d.Bottom())))
}

// drawImageRect draws the src rect of img scaled into dst
// (GraphicsContext::DrawImage with a src rect).
func (r *Renderer) drawImageRect(img image.Image, src, dst geometry.RectF, imageRendering string) {
	piece := subImageF(img, src)
	d := snapRectF(dst)
	if piece == nil || d.Empty() {
		return
	}
	pb := piece.Bounds()
	r.dc.DrawImage(scaleImage(piece, pb.Dx(), pb.Dy(), d.Dx(), d.Dy(), imageRendering), d.Min.X, d.Min.Y)
}

// drawImageTiled tiles the src rect of img over dst (GraphicsContext::
// DrawImageTiled with an ImageTilingInfo): each tile is src scaled by scale;
// the first tile's origin sits at dst.origin + phase, tiles step by the
// tile size plus spacing in both directions, and everything is clipped to dst.
func (r *Renderer) drawImageTiled(img image.Image, src, dst geometry.RectF, scale, phase, spacing geometry.PointF, imageRendering string) {
	piece := subImageF(img, src)
	clip := snapRectF(dst)
	if piece == nil || clip.Empty() {
		return
	}
	tileW, tileH := src.Width()*scale.X, src.Height()*scale.Y
	if tileW <= 0 || tileH <= 0 {
		return
	}
	stepX, stepY := tileW+spacing.X, tileH+spacing.Y
	x0 := dst.X() + phase.X
	x0 -= math.Ceil((x0-dst.X())/stepX) * stepX
	y0 := dst.Y() + phase.Y
	y0 -= math.Ceil((y0-dst.Y())/stepY) * stepY

	pb := piece.Bounds()
	cache := map[image.Point]image.Image{}
	for ty := y0; ty < dst.Bottom(); ty += stepY {
		for tx := x0; tx < dst.Right(); tx += stepX {
			t := image.Rect(int(math.Round(tx)), int(math.Round(ty)),
				int(math.Round(tx+tileW)), int(math.Round(ty+tileH)))
			vis := t.Intersect(clip)
			if vis.Empty() {
				continue
			}
			sz := t.Size()
			scaled, ok := cache[sz]
			if !ok {
				scaled = scaleImage(piece, pb.Dx(), pb.Dy(), sz.X, sz.Y, imageRendering)
				cache[sz] = scaled
			}
			sb := scaled.Bounds()
			off := vis.Min.Sub(t.Min)
			sub := scaled.(interface {
				SubImage(image.Rectangle) image.Image
			}).SubImage(image.Rect(sb.Min.X+off.X, sb.Min.Y+off.Y, sb.Min.X+off.X+vis.Dx(), sb.Min.Y+off.Y+vis.Dy()))
			r.dc.DrawImage(sub, vis.Min.X, vis.Min.Y)
		}
	}
}
