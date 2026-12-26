package images

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/graphics"
	"louis14/pkg/network/cors"
	stdnet "louis14/std/net"
)

// cachedImage is a decoded image with the orientation its decoder reported
// (ImageDecoder::Orientation), the type of the response it came in and, once
// asked for, the oriented bitmap.
type cachedImage struct {
	img          image.Image
	orientation  graphics.ImageOrientation
	responseType cors.FetchResponseType
	oriented     image.Image
}

// forceOrientationIfNecessary returns the orientation behavior the image is
// used with where the style asks for defaultOrientation: an image its
// document may not read is always oriented, or image-orientation would tell
// the page about its metadata. Mirrors ImageResourceContent::
// ForceOrientationIfNecessary (core/loader/resource/
// image_resource_content.cc:348 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :347 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which
// StyleImage::ForceOrientationIfNecessary (core/style/style_image.cc:11 @
// both) repeats for a CSS image. Blink forces a bitmap only; here an SVG
// image has the default orientation, so there is nothing to force.
func (e *cachedImage) forceOrientationIfNecessary(defaultOrientation graphics.RespectImageOrientationEnum) graphics.RespectImageOrientationEnum {
	if !cors.IsCorsSameOriginResponseType(e.responseType) {
		return graphics.RespectImageOrientation
	}
	return defaultOrientation
}

// ImageCache caches decoded images by the request they answered: a request
// for the same URL from another origin or in another mode does not share the
// response (Resource::CanReuse, platform/loader/fetch/resource.cc:891 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :829 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ImageCache struct {
	cache map[ImageRequest]*cachedImage
	mu    sync.RWMutex
}

// Global image cache
var globalCache = &ImageCache{
	cache: make(map[ImageRequest]*cachedImage),
}

// cached returns the cache entry for request, or nil.
func (c *ImageCache) cached(request ImageRequest) *cachedImage {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cache[request]
}

// decodeAndCache decodes response, the answer to request, and caches the
// image with its EXIF orientation (readExifOrientation).
func decodeAndCache(request ImageRequest, response ImageResponse) (*cachedImage, error) {
	img, err := DecodeImageBytes(response.Data)
	if err != nil {
		return nil, err
	}
	e := &cachedImage{img: img, orientation: readExifOrientation(response.Data), responseType: response.Type}
	globalCache.mu.Lock()
	globalCache.cache[request] = e
	globalCache.mu.Unlock()
	return e, nil
}

// RemoveFragmentIdentifierIfNeeded returns url, a completed URL, as the
// memory cache keys the resource at it: an HTTP URL without its fragment,
// any other URL as it is (a data: URL must stay unmodified, and resources of
// file: and custom schemes may differ by fragment alone). Mirrors
// MemoryCache::RemoveFragmentIdentifierIfNeeded (platform/loader/fetch/
// memory_cache.cc:217 @ feb46ee808abee961e9321277b70b55697d3f8ad, :238 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func RemoveFragmentIdentifierIfNeeded(url string) string {
	if !isNetworkURI(url) {
		return url
	}
	url, _, _ = strings.Cut(url, "#")
	return url
}

// load returns the image at path: from the cache, from disk for an absolute
// path that is there, else through fetcher, which serves every URI, data:
// URLs included (stdnet.RequestResource). Without a fetcher every path is on
// disk and a data: URL decodes inline.
func load(path string, fetcher ImageFetcher) (*cachedImage, error) {
	if fetcher == nil {
		fetcher = BytesFetcher(stdnet.RequestResource(os.ReadFile))
	}
	request := fetcher.CreateRequest(path)
	if e := globalCache.cached(request); e != nil {
		return e, nil
	}
	if filepath.IsAbs(path) {
		if data, err := os.ReadFile(path); err == nil {
			if e, err := decodeAndCache(request, ImageResponse{Data: data}); err == nil {
				return e, nil
			}
		}
	}
	response, err := fetcher.Fetch(request)
	if err != nil {
		return nil, fmt.Errorf("fetching image %s: %w", stdnet.DataURLForDisplay(path), err)
	}
	return decodeAndCache(request, response)
}

// orientedImage returns the image as drawn under its orientation: the bitmap
// BitmapImage::Draw produces with kRespectImageOrientation by concatenating
// ImageOrientation::TransformFromDefault (platform/graphics/
// bitmap_image.cc:343-363 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// louis14 paints through image.Image rather than a transformable canvas, so
// the oriented frame is resampled once — an exact pixel permutation — and
// cached with the image.
func (e *cachedImage) orientedImage() image.Image {
	if e.orientation.Orientation() == graphics.ImageOrientationDefault {
		return e.img
	}
	globalCache.mu.Lock()
	defer globalCache.mu.Unlock()
	if e.oriented == nil {
		e.oriented = orientImage(e.img, e.orientation)
	}
	return e.oriented
}

// ImageOrientationWithFetcher returns the orientation of the image at path,
// loading it first. Mirrors BitmapImage::Orientation
// (platform/graphics/bitmap_image.cc:630 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which reports the decoder's
// orientation; an image that fails to load has the default orientation.
func ImageOrientationWithFetcher(path string, fetcher ImageFetcher) graphics.ImageOrientation {
	e, err := load(path, fetcher)
	if err != nil {
		return graphics.ImageOrientation{}
	}
	return e.orientation
}

// OrientedImageWithFetcher returns the image at path as drawn under its
// orientation (orientedImage).
func OrientedImageWithFetcher(path string, fetcher ImageFetcher) (image.Image, error) {
	e, err := load(path, fetcher)
	if err != nil {
		return nil, err
	}
	return e.orientedImage(), nil
}

// LoadImageForOrientation loads the image at path as respectOrientation
// draws it: oriented when the orientation is respected or forced
// (forceOrientationIfNecessary), else as stored.
func LoadImageForOrientation(path string, fetcher ImageFetcher, respectOrientation graphics.RespectImageOrientationEnum) (image.Image, error) {
	e, err := load(path, fetcher)
	if err != nil {
		return nil, err
	}
	if e.forceOrientationIfNecessary(respectOrientation) == graphics.RespectImageOrientation {
		return e.orientedImage(), nil
	}
	return e.img, nil
}

// IntrinsicSizeWithFetcher returns the size of the image at path as
// respectOrientation draws it (LoadImageForOrientation). Mirrors
// ImageResourceContent::IntrinsicSize (core/loader/resource/
// image_resource_content.cc:339 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :338 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); BitmapImage::
// SizeWithConfig transposes for orientations 5-8 (platform/graphics/
// bitmap_image.cc:193-201 @ a9f50e52).
func IntrinsicSizeWithFetcher(path string, fetcher ImageFetcher, respectOrientation graphics.RespectImageOrientationEnum) (width, height int, err error) {
	e, err := load(path, fetcher)
	if err != nil {
		return 0, 0, err
	}
	bounds := e.img.Bounds()
	if e.forceOrientationIfNecessary(respectOrientation) == graphics.RespectImageOrientation && e.orientation.UsesWidthAsHeight() {
		return bounds.Dy(), bounds.Dx(), nil
	}
	return bounds.Dx(), bounds.Dy(), nil
}

// orientImage resamples img under orientation o: each pixel of the oriented
// box takes the source pixel TransformFromDefault maps onto it.
func orientImage(img image.Image, o graphics.ImageOrientation) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if o.UsesWidthAsHeight() {
		w, h = h, w
	}
	inv, ok := o.TransformFromDefault(float64(w), float64(h)).Invert()
	if !ok {
		return img
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p := inv.MapPoint(geometry.PointF{X: float64(x) + 0.5, Y: float64(y) + 0.5})
			out.Set(x, y, img.At(b.Min.X+int(math.Floor(p.X)), b.Min.Y+int(math.Floor(p.Y))))
		}
	}
	return out
}

// LoadImageFromDataURI decodes a data URI and returns the embedded image.
// Format: data:[<mediatype>][;base64],<data>
func LoadImageFromDataURI(uri string) (image.Image, error) {
	data, _, err := stdnet.DecodeDataURL(uri)
	if err != nil {
		return nil, err
	}
	return DecodeImageBytes(data)
}

// LoadImage loads an image from the filesystem or a data URI.
func LoadImage(path string) (image.Image, error) {
	return LoadImageWithFetcher(path, nil)
}

// GetImageDimensions returns the width and height of an image
func GetImageDimensions(path string) (width, height int, err error) {
	return GetImageDimensionsWithFetcher(path, nil)
}

// DecodeImageBytes decodes an image from raw bytes. A PNG or JPEG with an
// embedded color profile is converted to sRGB (convertEmbeddedColorProfile).
func DecodeImageBytes(data []byte) (image.Image, error) {
	// Check for SVG content
	if isSVGData(data) {
		return rasterizeSVG(data)
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("image decode error: %w", err)
	}
	if img, err = convertEmbeddedColorProfile(img, format, data); err != nil {
		return nil, fmt.Errorf("image decode error: %w", err)
	}
	return img, nil
}

// isSVGData checks if the data looks like SVG content.
func isSVGData(data []byte) bool {
	n := len(data)
	if n > 256 {
		n = 256
	}
	s := strings.TrimSpace(string(data[:n]))
	return strings.HasPrefix(s, "<svg") || strings.HasPrefix(s, "<?xml") ||
		strings.Contains(s, "<svg")
}

// svgOpenTagRE matches the opening <svg ...> tag to extract root dimensions.
var svgOpenTagRE = regexp.MustCompile(`(?s)<svg\b([^>]*)>`)

// svgAttrRE matches one attribute of a start tag, its value quoted either way.
var svgAttrRE = regexp.MustCompile(`([^\s=/<>"']+)\s*=\s*(?:"([^"]*)"|'([^']*)')`)

// svgTagAttrs returns the attributes of a start tag (tagAttrs is the text
// between its name and ">") by their exact names.
func svgTagAttrs(tagAttrs string) map[string]string {
	attrs := map[string]string{}
	for _, m := range svgAttrRE.FindAllStringSubmatch(tagAttrs, -1) {
		attrs[m[1]] = m[2] + m[3]
	}
	return attrs
}

// svgNumber is an unsigned number as SVG attributes write one.
const svgNumber = `(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?`

// svgRootLengthRE splits a root width or height into its number and unit.
var svgRootLengthRE = regexp.MustCompile(`(?i)^\s*([+-]?` + svgNumber + `)(px|pt|pc|in|cm|mm|q)?\s*$`)

// svgLengthPx resolves a root width or height in user units or an absolute
// unit to CSS px, negative values to 0 (SVGSVGElement::IntrinsicWidth and
// IntrinsicHeight, core/svg/svg_svg_element.cc:629-649, through
// SVGLengthContext::ConvertValueToUserUnitsUnclamped,
// core/svg/svg_length_context.cc:163-192 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). ok is false for a percentage,
// which is not a natural size, and for any other value: Blink also resolves
// font- and viewport-relative units and calc(), which need the root's style.
func svgLengthPx(value string) (float64, bool) {
	m := svgRootLengthRE.FindStringSubmatch(value)
	if m == nil {
		return 0, false
	}
	unit := m[2]
	if unit == "" {
		unit = "px"
	}
	px, ok := css.ParseLength(m[1] + unit)
	// A unit factor can overflow a finite number.
	if !ok || math.IsInf(px, 0) {
		return 0, false
	}
	return max(0, px), true
}

// svgListSep separates the numbers of a viewBox: spaces or one comma.
const svgListSep = `(?:\s*,\s*|\s+)`

// svgViewBoxRE matches a viewBox value and captures its size, which is not
// negative.
var svgViewBoxRE = regexp.MustCompile(`^\s*[+-]?` + svgNumber + svgListSep + `[+-]?` + svgNumber + svgListSep +
	`\+?(` + svgNumber + `)` + svgListSep + `\+?(` + svgNumber + `)\s*$`)

// svgViewBoxSize returns the size of the viewBox in attrs. ok is false
// without a valid one.
func svgViewBoxSize(attrs map[string]string) (w, h float64, ok bool) {
	m := svgViewBoxRE.FindStringSubmatch(attrs["viewBox"])
	if m == nil {
		return 0, 0, false
	}
	w, errW := strconv.ParseFloat(m[1], 64)
	h, errH := strconv.ParseFloat(m[2], 64)
	if errW != nil || errH != nil {
		return 0, 0, false
	}
	return w, h, true
}

// svgPctAttrRE matches width/height percentage attributes on any element (single or double quotes).
var svgPctAttrRE = regexp.MustCompile(`\b(width|height)=["'](\d+(?:\.\d+)?)%["']`)

// preprocessSVGPercentages resolves percentage width/height attributes in SVG data.
// oksvg doesn't handle width="100%" on shapes like <rect>. This replaces them
// with absolute values in SVG coordinate space.
func preprocessSVGPercentages(data []byte) []byte {
	s := string(data)

	root := svgOpenTagRE.FindStringIndex(s)
	if root == nil {
		return data
	}

	// SVG child element percentages are relative to the viewBox coordinate
	// system, not to the CSS pixel dimensions; the root's width/height stand
	// in when there is no viewBox.
	info := GetSVGSizingInfo(data)
	baseW, baseH := info.ViewBoxWidth, info.ViewBoxHeight
	if baseW <= 0 {
		baseW = info.ExplicitWidth
	}
	if baseH <= 0 {
		baseH = info.ExplicitHeight
	}

	// CSS 2.1 §10.3.2 default replaced-element size when intrinsic dimensions
	// are missing: 300×150. Use those defaults so single-dimension SVGs (e.g.
	// `<svg width="100">`) can still resolve percentage attributes on children.
	if baseW <= 0 {
		baseW = 300
	}
	if baseH <= 0 {
		baseH = 150
	}

	// Replace percentage width/height with resolved coordinate-space values.
	// Only replace occurrences outside the root <svg> tag.
	prefix := s[:root[1]]
	body := s[root[1]:]

	body = svgPctAttrRE.ReplaceAllStringFunc(body, func(match string) string {
		m := svgPctAttrRE.FindStringSubmatch(match)
		if m == nil {
			return match
		}
		pct, _ := strconv.ParseFloat(m[2], 64)
		if m[1] == "width" {
			return fmt.Sprintf(`width="%.4g"`, pct/100.0*baseW)
		}
		return fmt.Sprintf(`height="%.4g"`, pct/100.0*baseH)
	})
	return []byte(prefix + body)
}

// svgBackgroundDeclRE matches a `background` or `background-color` declaration
// in a style attribute, capturing the color value (everything up to ; or end).
var svgBackgroundDeclRE = regexp.MustCompile(`(?:^|;)\s*background(?:-color)?\s*:\s*([^;]+)`)

// preprocessSVGBackground inserts a full-bleed <rect> at the start of the SVG
// body when the root <svg> has a CSS `background`/`background-color`
// declaration in its style attribute. oksvg honors fill on <rect>, but ignores
// CSS background on the root, which leaves WPT fixtures like
//
//	<svg style="background: green" width="100" height="100">…</svg>
//
// rasterizing as transparent. Inserting a coloured rect inside the SVG matches
// the visual effect browsers produce for the same markup.
func preprocessSVGBackground(data []byte) []byte {
	s := string(data)

	root := svgOpenTagRE.FindStringSubmatchIndex(s)
	if root == nil {
		return data
	}
	bgMatch := svgBackgroundDeclRE.FindStringSubmatch(svgTagAttrs(s[root[2]:root[3]])["style"])
	if bgMatch == nil {
		return data
	}
	color := strings.TrimSpace(bgMatch[1])
	if color == "" || color == "none" || color == "transparent" {
		return data
	}
	// Either character would break the XML of the fill="..." attribute below.
	if strings.ContainsAny(color, `"<`) {
		return data
	}

	rect := `<rect x="0" y="0" width="100%" height="100%" fill="` + color + `"/>`
	return []byte(s[:root[1]] + rect + s[root[1]:])
}

// preprocessSVGViewBox synthesizes viewBox="0 0 w h" on the root <svg> when
// one is absent. oksvg needs a non-zero viewBox to render geometry — without
// it, `<svg width="100" height="100">` rasterizes empty even with explicit
// shapes. w×h is the SVG viewport, so user units stay CSS pixels.
func preprocessSVGViewBox(data []byte, w, h float64) []byte {
	s := string(data)
	root := svgOpenTagRE.FindStringSubmatchIndex(s)
	if root == nil {
		return data
	}
	if _, ok := svgTagAttrs(s[root[2]:root[3]])["viewBox"]; ok {
		return data
	}
	return []byte(s[:root[3]] + fmt.Sprintf(` viewBox="0 0 %g %g"`, w, h) + s[root[3]:])
}

// removeSVGRootSize drops the root's width and height. oksvg needs only the
// viewBox, which preprocessSVGViewBox has supplied, and fails on a root size
// in most units.
func removeSVGRootSize(data []byte) []byte {
	loc := svgOpenTagRE.FindSubmatchIndex(data)
	if loc == nil {
		return data
	}
	attrs := svgAttrRE.ReplaceAllFunc(data[loc[2]:loc[3]], func(attr []byte) []byte {
		switch string(svgAttrRE.FindSubmatch(attr)[1]) {
		case "width", "height":
			return nil
		}
		return attr
	})
	return slices.Concat(data[:loc[2]], attrs, data[loc[3]:])
}

// parseSVGIcon preprocesses SVG data for oksvg and parses it. vw×vh is the
// viewport a viewBox-less SVG is laid out in.
func parseSVGIcon(data []byte, vw, vh float64) (*oksvg.SvgIcon, error) {
	// oksvg doesn't paint the root <svg> element's CSS `background` declaration
	// (e.g. <svg style="background: green">). Per SVG 1.1 §2.5, the SVG
	// background acts like the canvas color. To honor it, inject a full-bleed
	// <rect> filling the SVG with the background color as the first child.
	// Inject BEFORE percentage resolution so the rect's width="100%"/height="100%"
	// get resolved alongside any other percentage shape attributes.
	data = preprocessSVGBackground(data)

	// Without a viewBox, oksvg's coordinate space is undefined and rendered
	// shapes vanish. Synthesize one from the viewport so percentage-based and
	// absolute shapes both rasterize.
	data = preprocessSVGViewBox(data, vw, vh)

	// oksvg doesn't handle percentage width/height on shapes (e.g. width="100%").
	// Resolve them to absolute values before parsing.
	data = preprocessSVGPercentages(data)

	data = removeSVGRootSize(data)

	icon, err := oksvg.ReadIconStream(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("SVG parse error: %w", err)
	}
	return icon, nil
}

// drawSVGIcon rasterizes icon with its viewBox mapped onto a w×h buffer.
func drawSVGIcon(icon *oksvg.SvgIcon, w, h int) *image.RGBA {
	icon.SetTarget(0, 0, float64(w), float64(h))
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	scanner := rasterx.NewScannerGV(w, h, rgba, rgba.Bounds())
	raster := rasterx.NewDasher(w, h, scanner)
	icon.Draw(raster, 1.0)
	return rgba
}

// maxSVGRasterDimension bounds each side of the raster an SVG decodes to,
// since a document may name any size. No Blink analog: Blink draws SVG as
// vectors.
const maxSVGRasterDimension = 8192

// rasterizeSVG renders SVG data at its natural size using oksvg: the root's
// explicit width/height when present (the missing one derived from the
// viewBox ratio, or CSS 2.1 §10.3.2's 300×150 default), else the viewBox
// dimensions. A size past maxSVGRasterDimension is scaled down to it.
func rasterizeSVG(data []byte) (image.Image, error) {
	info := GetSVGSizingInfo(data)
	explW, explH := info.ExplicitWidth, info.ExplicitHeight
	// A viewBox-less SVG is laid out in its explicit size, or the CSS
	// defaults 300×150.
	vw, vh := explW, explH
	if vw <= 0 {
		vw = 300
	}
	if vh <= 0 {
		vh = 150
	}
	icon, err := parseSVGIcon(data, vw, vh)
	if err != nil {
		return nil, err
	}

	// Prefer explicit pixel width/height from the root <svg> element over the
	// viewBox coordinate dimensions. E.g. <svg viewBox="0 0 200 400"
	// width="50px"> has intrinsic size 50×100, not 200×400. The viewBox only
	// defines the coordinate space. The size stays a float until it is bounded:
	// a document may name one past the range of an int.
	var w, h float64
	switch {
	case explW > 0 && explH <= 0 && icon.ViewBox.W > 0 && icon.ViewBox.H > 0:
		w, h = explW, explW*icon.ViewBox.H/icon.ViewBox.W
	case explH > 0 && explW <= 0 && icon.ViewBox.W > 0 && icon.ViewBox.H > 0:
		w, h = explH*icon.ViewBox.W/icon.ViewBox.H, explH
	case explW > 0 || explH > 0:
		// Both explicit, or one with no viewBox ratio: the missing side
		// takes CSS 2.1 §10.3.2's default (matching the layout engine).
		w, h = vw, vh
	}
	// The size rounds as SVGImage::SizeWithConfig does
	// (core/svg/graphics/svg_image.cc:188-190 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	w, h = math.Round(w), math.Round(h)
	if w <= 0 {
		w = math.Trunc(icon.ViewBox.W)
	}
	if h <= 0 {
		h = math.Trunc(icon.ViewBox.H)
	}
	if w <= 0 {
		w = 32
	}
	if h <= 0 {
		h = 32
	}
	scale := min(1, maxSVGRasterDimension/max(w, h))
	return drawSVGIcon(icon, max(1, int(math.Round(w*scale))), max(1, int(math.Round(h*scale)))), nil
}

// SVGImage is an SVG document used as an image: it keeps its source so it
// can be laid out and drawn at any container size. Mirrors Blink's SVGImage
// (core/svg/graphics/svg_image.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type SVGImage struct {
	data   []byte
	Sizing SVGSizingInfo
}

// Data returns the SVG resource's bytes (Image::Data). The image is laid
// out and painted from them by the renderer (render.Renderer's
// svgImageForContainer, SVGImage::DrawForContainer).
func (s *SVGImage) Data() []byte { return s.data }

// svgImageCache caches SVGImage loads. byContent holds one SVGImage per
// distinct resource body (keyed by its SHA-256), so every load of the same
// bytes shares one *SVGImage and one natural-size parse. byRequest short-cuts
// the fetch of a request made before (as in ImageCache) for a URL that names
// the same resource whatever document loads it — data:, file:, absolute path
// and network URLs; a nil entry records a resource that is not SVG or failed
// to fetch.
//
// A relative URL reaches here uncompleted (a top-level document has no base
// URL; its fetcher resolves the string), so the same string can name
// different resources in different documents and its SVG load is fetched
// every time. LOU-633 completes URLs against a document base so both caches
// can key by URL, as Blink's MemoryCache keys by the completed KURL.
var svgImageCache = struct {
	sync.RWMutex
	byContent map[[sha256.Size]byte]*SVGImage
	byRequest map[ImageRequest]*SVGImage
}{byContent: make(map[[sha256.Size]byte]*SVGImage), byRequest: make(map[ImageRequest]*SVGImage)}

// LoadSVGImageWithFetcher returns the SVG document at path, or nil when the
// resource cannot be fetched or is not SVG. A nil fetcher still serves
// data: URLs. A fetched non-SVG resource is decoded into the raster image
// cache (unless already there), so a following LoadImageWithFetcher does
// not fetch it again.
func LoadSVGImageWithFetcher(path string, fetcher ImageFetcher) *SVGImage {
	if fetcher == nil {
		fetcher = BytesFetcher(stdnet.RequestResource(nil))
	}
	request := fetcher.CreateRequest(path)
	unambiguous := stdnet.IsDataURL(path) || filepath.IsAbs(path) || isNetworkURI(path) || strings.HasPrefix(path, "file:")
	if unambiguous {
		svgImageCache.RLock()
		img, ok := svgImageCache.byRequest[request]
		svgImageCache.RUnlock()
		if ok {
			return img
		}
	}
	response, err := fetcher.Fetch(request)
	data := response.Data
	isSVG := err == nil && isSVGData(data)
	if err == nil && !isSVG && globalCache.cached(request) == nil {
		_, _ = decodeAndCache(request, response)
	}
	var img *SVGImage
	svgImageCache.Lock()
	defer svgImageCache.Unlock()
	if isSVG {
		key := sha256.Sum256(data)
		if img = svgImageCache.byContent[key]; img == nil {
			img = &SVGImage{data: data, Sizing: GetSVGSizingInfo(data)}
			svgImageCache.byContent[key] = img
		}
	}
	if unambiguous {
		svgImageCache.byRequest[request] = img
	}
	return img
}

// LoadImageWithFetcher loads the image at path as it is stored, through the
// provided fetcher or, without one, from disk or a data: URL (load).
func LoadImageWithFetcher(path string, fetcher ImageFetcher) (image.Image, error) {
	e, err := load(path, fetcher)
	if err != nil {
		return nil, err
	}
	return e.img, nil
}

// SVGSizingInfo holds the parsed intrinsic sizing metadata from an SVG file.
// Per the SVG and CSS specs, an SVG's intrinsic dimensions come from its explicit
// width/height attributes (not percentage-based). The viewBox provides the intrinsic
// aspect ratio. When width/height are absent, the SVG has no intrinsic dimensions
// but may have an intrinsic ratio from the viewBox.
type SVGSizingInfo struct {
	HasExplicitWidth  bool
	HasExplicitHeight bool
	ExplicitWidth     float64 // only valid when HasExplicitWidth is true
	ExplicitHeight    float64 // only valid when HasExplicitHeight is true
	HasViewBox        bool
	ViewBoxWidth      float64
	ViewBoxHeight     float64
	// PreserveAspectRatioNone is true when the root's preserveAspectRatio
	// align is `none` (SVGImage::GetNaturalDimensions drops a natural ratio
	// for a partially sized image in that case).
	PreserveAspectRatioNone bool
}

// NaturalSize returns the SVG image's natural width and height, each only
// when the root's width/height is an absolute length (a percentage is not
// natural). NaturalRatio returns its natural aspect ratio: the natural size
// when both are non-empty, else the viewBox; 0, 0 for none. Together they
// are SVGImage::GetNaturalDimensions (core/svg/graphics/svg_image.cc:238-264
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) over
// LayoutSVGRoot::UnscaledNaturalSizingInfo (layout_svg_root.cc:74-103): a
// partially sized image with preserveAspectRatio="none" reports nothing
// (the SvgSizingWithPreserveAspectRatioNone flag that removes that is
// experimental).
func (s SVGSizingInfo) NaturalSize() (width, height float64, hasWidth, hasHeight bool) {
	if s.partiallySizedWithPreserveAspectRatioNone() {
		return 0, 0, false, false
	}
	return s.ExplicitWidth, s.ExplicitHeight, s.HasExplicitWidth, s.HasExplicitHeight
}

// NaturalRatio: see NaturalSize.
func (s SVGSizingInfo) NaturalRatio() (width, height float64) {
	switch {
	case s.partiallySizedWithPreserveAspectRatioNone():
		return 0, 0
	case s.ExplicitWidth > 0 && s.ExplicitHeight > 0:
		return s.ExplicitWidth, s.ExplicitHeight
	case s.HasViewBox && s.ViewBoxWidth > 0 && s.ViewBoxHeight > 0:
		// The viewBox can only yield a natural ratio, not a natural size.
		return s.ViewBoxWidth, s.ViewBoxHeight
	}
	return 0, 0
}

func (s SVGSizingInfo) partiallySizedWithPreserveAspectRatioNone() bool {
	return (!s.HasExplicitWidth || !s.HasExplicitHeight) && s.PreserveAspectRatioNone
}

// GetSVGSizingInfo parses SVG data to extract explicit width/height and viewBox.
func GetSVGSizingInfo(data []byte) SVGSizingInfo {
	var info SVGSizingInfo
	rootMatch := svgOpenTagRE.FindSubmatch(data)
	if rootMatch == nil {
		return info
	}
	attrs := svgTagAttrs(string(rootMatch[1]))
	info.ExplicitWidth, info.HasExplicitWidth = svgLengthPx(attrs["width"])
	info.ExplicitHeight, info.HasExplicitHeight = svgLengthPx(attrs["height"])
	info.ViewBoxWidth, info.ViewBoxHeight, info.HasViewBox = svgViewBoxSize(attrs)
	align := strings.Fields(attrs["preserveAspectRatio"])
	info.PreserveAspectRatioNone = len(align) > 0 && align[0] == "none"
	return info
}

// GetImageDimensionsWithFetcher returns the width and height of an image,
// using the provided fetcher for network URIs.
func GetImageDimensionsWithFetcher(path string, fetcher ImageFetcher) (width, height int, err error) {
	img, err := LoadImageWithFetcher(path, fetcher)
	if err != nil {
		return 0, 0, err
	}

	bounds := img.Bounds()
	return bounds.Dx(), bounds.Dy(), nil
}

// ImageLoadIsAttempted reports whether louis14 loads src now: always with
// a fetcher, and without one only for a data: URL, which decodes inline.
// Any other source without a fetcher is an image that is still loading.
func ImageLoadIsAttempted(src string, fetcher ImageFetcher) bool {
	return fetcher != nil || stdnet.IsDataURL(src)
}

// ImageIsPotentiallyAvailable reports whether the image at src can be shown:
// it loaded with usable dimensions, or no load was attempted yet. Mirrors
// ImageLoader::ImageIsPotentiallyAvailable (image_loader.cc:284-310 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520): an empty source URL is never
// available, and an image that is still loading is. louis14 loads
// synchronously, so "still loading" is the case with no fetcher (no load is
// attempted; data: URIs decode without one). Otherwise an SVG document is
// available whatever its natural size (an SVGImage need not have one,
// SVGImage::DataChanged @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and a
// bitmap must fetch and decode to a positive size — Blink's "loaded without
// error and has an image".
func ImageIsPotentiallyAvailable(src string, fetcher ImageFetcher) bool {
	if src == "" {
		return false
	}
	if !ImageLoadIsAttempted(src, fetcher) {
		return true
	}
	if LoadSVGImageWithFetcher(src, fetcher) != nil {
		return true
	}
	w, h, err := GetImageDimensionsWithFetcher(src, fetcher)
	return err == nil && w > 0 && h > 0
}

// isNetworkURI returns true if the string looks like an HTTP/HTTPS URL.
func isNetworkURI(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

// NewFilesystemFetcher creates an ImageFetcher that resolves relative paths
// against a base URL (typically the document's file path); data: URLs are
// served through stdnet.RequestResource.
func NewFilesystemFetcher(baseURL string) ImageFetcher {
	return BytesFetcher(stdnet.RequestResource(func(uri string) ([]byte, error) {
		// Don't resolve absolute network URLs
		if isNetworkURI(uri) {
			return nil, fmt.Errorf("filesystem fetcher only handles file paths")
		}

		// Resolve relative paths against base URL
		resolvedPath := uri
		if baseURL != "" && !filepath.IsAbs(uri) {
			baseDir := filepath.Dir(baseURL)
			resolvedPath = filepath.Join(baseDir, uri)
		}

		// Read the file
		data, err := os.ReadFile(resolvedPath)
		if err != nil {
			return nil, fmt.Errorf("reading file %s: %w", resolvedPath, err)
		}

		return data, nil
	}))
}
