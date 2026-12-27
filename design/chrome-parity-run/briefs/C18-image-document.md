# LOU-615 (C18 PR 5): a frame navigated to an image gets an ImageDocument

Branch `feat/LOU-615-image-document` from `origin/master` (it must contain the merge of #822). Target: `css-images/image-orientation/image-orientation-none-image-document`. From reading, 2026-12-27: check every claim.

## What is wrong
`openFrameOwnerURL` (pkg/layout/engine.go, about :385) hands whatever the document fetcher returned to `html.ParseDocumentWithBaseURL`, so an `<iframe src="x.jpg">` shows the bytes as text. `image-orientation-iframe` passes only because test and reference are wrong in the same way.

## Blink (core/, Chrome 159 = feb46ee808abee961e9321277b70b55697d3f8ad; a copy of image_document.{cc,h} is in `~/lane-scratch/plan-2026-12-22/b159-triage/`; cite `file:line @ <SHA>`)
* `DOMImplementation` / `DocumentInit::ComputeDocumentClass` choose the class from the MIME type (core/dom/document_init.cc, fetch it): which types are images (`Image` supported types; **SVG is not one: `image/svg+xml` is an XML document and must stay one**), what an unknown or unsupported type gets.
* `ImageDocument::CreateDocumentStructure` (html/image_document.cc, about :252): `<html style="height: 100%">`, `<head>` with the viewport `<meta>`, `<body style="margin: 0px; height: 100%">`, one `<img>` with the style of `UpdateImageStyle`. `ShouldShrinkToFit` is `IsOutermostMainFrame()`: **in a frame there is no dark background, no shadow `<div>`, no `margin: auto`, no resizing, no listeners.** Port the frame case; louis14 has no top-level image page, so leave the outermost arm out and say so in a comment rather than writing dead code.
* The document is `kNoQuirksMode` and locked. `UpdateTitle` sets the title `name (W×H)`.
* The `<img>` has the initial `image-orientation` (`from-image`): the iframe's value does not cross the document. The image comes from the response already fetched (`StartLoadingImageDocument`), not a second request; its `src` attribute is not set by the document structure: check html_image_element.cc and what `contentDocument.images[0].src` gives in Chrome 159, and choose the nearest thing louis14's image loader can do.

## louis14
* The MIME type is the second result of `ctx.DocumentFetcher`. Find who implements it (the runner in pkg/visualtest, pkg/resource, cmd/) and whether it reports an image type for images; an `<iframe>` whose response says `text/html` stays HTML whatever its extension.
* An `<object data=x.jpg>` or `<embed>` with an image type is an image, not a frame (`HTMLPlugInElement`, html/html_plugin_element.go); that must not change.
* Put the class in a new `pkg/html/image_document.go`. The frame's `contentDocument` in script must see the same tree.
* A failed load, an empty body and undecodable bytes: see `AppendBytes` / `Finish` and measure Chrome.

## Files
Yours: `layout/engine.go` (`openFrameOwnerURL` and its helpers), new `html/image_document.go` and its test, `html/{base_element,frame_owner,html_plugin_element}.go`, the document fetcher implementations, tests.
Not to touch (other lanes): `js/{engine,event_loop,event_target,element_from_point,dom_animation}.go`, `visualtest/helpers.go`, `resource/renderer.go`, `css/{matcher,cascade}.go`, `html/{shadow_root,text_control_element}.go`, `layout/{layout_tree_builder,block_layout,block_layout_algorithm_utils,layout_input_node,intrinsic_sizing,out_of_flow_layout,flex_layout,grid_layout,inline_*,line_*,min_max_sizing}.go`, `render/`, `text/`. If you need one, stop and ask, naming the function.

## Proof
* RED first: element tree and styles for jpeg, png, gif and webp; SVG and text/plain unchanged; mode; title; 404; undecodable bytes; `<object>` unchanged; the target reftest.
* Compare with Chrome 159 (`~/lane-scratch/plan-2026-12-22/chrome159.sh dump|shot`): a frame larger and smaller than its image (scrollbars), with rotated EXIF.
* Tests with an image in a frame: css-images `object-view-box-iframe`, `image-orientation-iframe`, `-from-image-embedded-content`; css-contain `contain-size-replaced-003a/b/c`; css-ui `resize-012`; css-cascade `presentational-hints-rollback`.
* Gate: css-images css-contain css-ui css-cascade css-backgrounds css-overflow css-sizing css-position css2.
