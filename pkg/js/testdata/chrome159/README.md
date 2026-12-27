Each `NAME.js` is a script that calls `log(s)`; `NAME.txt` is the log Chrome 159
(Chromium feb46ee808abee961e9321277b70b55697d3f8ad, headless shell, the page
loaded from a `file:` URL with `--allow-file-access-from-files`) wrote for it,
its entries joined with `;`. `chrome159_scenario_test.go` runs each script in a
document whose URL is a `file:` URL and compares the log.

A `NAME_pixels.js` paints canvases instead: its `run(record)` calls
`record(name, canvas)` for each, and `NAME_pixels.txt` has a line
`name=WxH:RGBA bytes in hex` for it. `chrome159_canvas_test.go` compares them.
The bytes of `canvas_pattern_pixels.txt` are getImageData's. Chrome taints a
canvas a CSSImageValue was drawn on, so those of `css_image_value_pixels.txt`
come from two screenshots of the canvases (each at a whole pixel, 1:1), on a
white page and on a black one: a pixel that is the page's colour in both is
transparent, any other is opaque. That page and the files of
`css_image_value_pixels/` were served over HTTP, `other` being the same
directory under another host name.

A `NAME.html` with a `NAME.txt` is a whole page, whose scripts and frames append
to its `#log`; `runChrome159Page` runs it with layout and compares the log. The
documents its frames load by URL are in and under the directory `NAME`. A frame's
timer of 0 ms and the commit of a navigation race in Chrome, so no page has both.
`frame_can_navigate.html` was served over HTTP as `http://a.test`'s, with the same
files under `b.test` and `c.test`, and `frame_opaque_origin.html` too. Each line
of `frame_navigates_page.txt` is the URL that page was served at, every host name
being mapped to the same files, and its log; the URL in the query answered with
204 (No Content), so that the page stayed.
The `reftest-wait`
class keeps louis14's event loop running until the page is done and means
nothing to Chrome. Chrome's `--dump-dom` runs no frame callback in a frame, so
the logs of `frame_animation_order.html` and `frame_removed_in_listener.html`
were read off screenshots of the pages. A page that waits for transition or
animation events was dumped without `--virtual-time-budget`, under which Chrome
dispatches none, with a slow image added that kept the load event, and so the
dump, waiting for 4 seconds; `frame_transition_sizes.html` without
`--hide-scrollbars` too.
