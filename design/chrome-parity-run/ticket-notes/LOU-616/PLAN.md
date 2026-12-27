# LOU-616 PR 1: origin in the runner and the loader; forced orientation

Branch `feat/LOU-616-image-origin`, cut from `92ead167`. State: plan only, no code changed.

## Blink vetting log
Vetted 2026-12-24 against Chrome 159 `feb46ee808abee961e9321277b70b55697d3f8ad` (B, opened and read) and the pin
`a9f50e522efa9005e6ec765a9a785c74f5c2c86b` (A, lines located by grep in the downloaded files; the A code itself still has to be
read before a comment cites it). Lines are B (A).

## 1. Blink survey

### Callers of ForceOrientationIfNecessary
| Blink (core/) | What it decides | louis14 home |
|---|---|---|
| `ImageResourceContent::ForceOrientationIfNecessary` loader/resource/image_resource_content.cc:348 (347); used by `IntrinsicSize` :344 (343) | the rule: bitmap and not CORS-same-origin -> respect | `pkg/images/loader.go`, once |
| `StyleImage::ForceOrientationIfNecessary` style/style_image.cc:11 (11) | same rule for CSS images | the same function |
| `LayoutImageResource::ImageOrientation` layout/layout_image_resource.cc:143 (141) | `<img>` and SVG `<image>`, natural size and paint | `imageNaturalSizingInfo` (layout), `drawImage` (render), `svgImageResource` |
| `LayoutImageResourceStyleImage::ImageOrientation` layout/layout_image_resource_style_image.cc:93 (93) | `content: url()` images | goes through the same loader calls |
| `StyleFetchedImage::ImageSize`, `GetNaturalSizingInfo` style/style_fetched_image.cc:159, :177 (:158, :176) | CSS image size; the SVG branch does not ask | `loadFillLayerImage` (size is read off the oriented bitmap) |
| box_painter_base.cc:680 (686) | background layers | `loadFillLayerImage` |
| nine_piece_image_painter.cc:215 (215) | border-image | `acquireNinePieceImageSource` |
| svg_mask_painter.cc:197 (196) | mask image; requested as anonymous CORS | mask load, render.go:1176 |
| shape_outside_info.cc:156 (166); :267 (282) refuses a cross-origin image | shape-outside image | none: louis14 has no shape-outside |

Canvas (`WouldTaintOrigin`, image_element_base.cc:95 (99)) is PR 3.

### Response types
`IsCorsSameOriginResponseType` services/network/public/cpp/cors/cors.cc:483 (473): basic, cors, default -> true; error, opaque,
opaque-redirect -> false. `CalculateResponseTainting` services/network/cors/cors_url_loader.cc:193 (183): data: -> basic; CORS
request -> cors; no request origin -> basic; no-cors to another origin -> opaque; else basic.

### CORS check
`CheckAccess` cors.cc:141 (144), `ShouldCheckCors` :220 (223). `*` passes unless credentials are included; otherwise
`Access-Control-Allow-Origin` must equal the serialized origin; with credentials `Access-Control-Allow-Credentials` must be exactly
`true`. The attribute: `GetCrossOriginAttributeValue` html/cross_origin_attribute.cc:9 (9) and
`FetchParameters::SetCrossOriginAccessControl` platform/loader/fetch/fetch_parameters.cc:55 (54). Callers: image_loader.cc:338 (337)
`ConfigureRequest`; SVG `<image>` svg_image_element.cc:134 (A line to look up); css_image_value.cc:115 (93). Mask images are always anonymous
(element_style_resources.cc:436, :541 (387, 498)).

### Origin and reuse
`SecurityOrigin::IsSameOriginWith` platform/weborigin/security_origin.cc:592 (587), `CreateWithReferenceOrigin` :225 (225): scheme,
host, port; an opaque origin equals only itself; blob: takes its inner URL's origin.
`Resource::CanReuse` platform/loader/fetch/resource.cc:891 (829): requests that differ in origin, mode or credentials do not share a
resource, so the loader's cache key must hold them.

## 2. Shape of the data, runner to loader
- `pkg/weborigin` (new; platform/weborigin/security_origin.cc): `SecurityOrigin`.
- `pkg/network/cors` (new; services/network/public/cpp/cors/cors.cc): request mode, credentials mode, response type, `CheckAccess`,
  `CalculateResponseTainting`, `IsCorsSameOriginResponseType`.
- `images.ImageFetcher` becomes an interface: it takes a request (URL, requestor origin, mode, credentials) and returns a response
  (bytes, response type) or an error. A failed CORS check is an error, so the image is broken, as in Chrome. An adapter wraps today's
  `func(uri string) ([]byte, error)`; its response type is `default`.
- Nil-safe wrappers bind a fetcher to a document's origin and to a `crossorigin` value. Loader functions keep `(path, fetcher, ...)`,
  read the request from the fetcher, and key the caches by it.
- The force is applied in the loader only: `LoadImageForOrientation`, and the orientation answer `imageNaturalSizingInfo` uses. SVG
  images are never forced.
- Runner: keeps the scheme, host and port that `stripWPTHost` drops, reads `?pipe=header(...)`, computes the response type. The top
  document's origin is `http://web-platform.test:8000`; a relative URL resolves there.
- A frame's document origin comes from its `FrameSource` URL (srcdoc and relative URLs: the container's). New file in `pkg/html`.
- No known origin (engine use outside the runner): response type `default` -> CORS-same-origin -> never forced, as today. The type
  Chrome gives a file: image still has to be looked up.

Why an interface: bytes alone cannot carry the response type, and paint fetches by URL string, so neither the attribute nor the
document's origin reaches the loader today.

## 3. Tests (RED commit)
- weborigin: same host and port, other port, other host, default port, blob:, data:, opaque.
- cors: no attribute; anonymous with and without the header; use-credentials with `*` (fails) and with the exact origin plus
  `Allow-Credentials: true`; other case of `true` (fails).
- runner: origin kept for each WPT host; `pipe=header` single, joined by `|`, escapes. It serves files, so it produces no redirect.
- orientation: the origin and CORS rows x `none` / `from-image`, for `<img>`, `background-image`, `border-image`, SVG `<image>`; layout size
  equals painted size; SVG image never forced; bytes-only fetcher unchanged; same URL with and without `crossorigin` not shared in the
  cache; an image inside a cross-origin frame.
- WPT: image-orientation-none-cross-origin-border-image.sub.html.

## 4. Baseline, run on 92ead167 (all six cross-origin tests fail)
| Test | Stops at |
|---|---|
| -border-image.sub | nothing missing in script; image not rotated, 3750 px differ. The target |
| -cross-origin, -svg, -canvas, -canvas-pattern | `ReferenceError: URL is not defined` (PR 2, then PR 3 for the pattern) |
| -canvas-css-image-value.sub (LOU-639) | no `computedStyleMap` |

## 5. Files
Held: pkg/images/loader.go, pkg/layout/intrinsic_sizing.go, pkg/layout/engine.go (image fetching), pkg/js/html_image_element.go,
pkg/visualtest runner files, new files, tests (17 test files mention the fetcher or its loader functions; those passing a func need the adapter).

NOT held, needed:
| File | Where | Why |
|---|---|---|
| pkg/render/render.go | `drawImage` | `<img crossorigin>` and the document's origin |
| | `loadImageForPaint`, `loadFillLayerImage`, its call at :3478 | the origin of the element's document; the comment there says louis14 has no origin model |
| | mask `url()` load at :1176 | anonymous CORS request |
| pkg/render/nine_piece_image_painter.go | `acquireNinePieceImageSource` | passes the layer to the two loads above |
| pkg/render/view_painter.go | call at :264 | same |
| pkg/render/filter_effect_builder.go | field at :73 | type only: raw func -> `images.ImageFetcher` |
| pkg/render/svg_filter_adapter.go | fields at :69, :178 | type only |
| pkg/resource/renderer.go | `buildFetchers` :223 | wrap the func in the adapter |
| pkg/layout/svg_image_resource.go | `svgImageResources` | `crossorigin` on SVG `<image>` |
| pkg/layout/svg/svg_layout_info.go, svg_image.go | `ImageResources` :21, its call :175 | hand the element over, for the attribute |

pkg/render/paint_layer.go is not needed: the layer already reaches its node through `Box`.

Without the grant: only the no-cors rule works, for the top document (the target test should pass). `<img crossorigin>` would lay out by one
answer and paint by another, and an image in a cross-origin frame would be forced wrongly.

## 6. Left for others
- `pkg/layout/svg/svg_document_fetcher.go` has private origin helpers (`networkOrigin`, `sameOrigin`) that `pkg/weborigin` should replace.
- `url(... crossorigin())` modifiers: not planned here.
