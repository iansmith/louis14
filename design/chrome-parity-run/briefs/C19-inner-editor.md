# LOU-1118 (C19, inner editor): a text field shows its value

Branch `feat/LOU-1118-inner-editor`. Target: `css-pseudo/selection-input-011` (+1; Chrome 159 passes). From reading, 2026-12-27: check every claim. The buttons (#824) and the range input (#842) are merged and are the pattern. `<textarea>` stays as it is (its children are laid out directly, #845).

## What is wrong
* A text field lays out and paints no text. `css/cascade.go`, `case "input"`, the `default:` arm (about :483) declares `width: 173px; height: 19px; padding 1px 2px; border 2px solid; background white; overflow hidden`.
* The test sets `font-size: 48px; line-height: 56px; padding: 0; width: 13ch`, no height, value "Selected Text", then `select()` in onload. So three things are needed: the value as laid-out text, an auto height that comes from the text's line, and the selection from `select()` painted with `input::selection`.
* `html/text_control_element.go` (`SelectTextControl`, `SetTextAreaValue`, `textControlRange`) puts the selection on the control's children; `select()` on an `<input>` selects nothing today. `render/frame_caret.go` (`shouldShowCaret`) allows a caret for `<textarea>` only.
* `js/scroll_into_view.go:924` `innerEditorCaretRect` stands in for the missing inner editor.
* `layout/{intrinsic_sizing.go:86, min_max_sizing.go:986, layout_input_node.go:384, layout_tree_builder.go:315}` and `cascade.go:648, :822` have `<input>` cases: find out which of them only exist because there was no inner editor.

## Blink (under `core/`; lines @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; port the 159 form @ feb46ee808abee961e9321277b70b55697d3f8ad where they differ)
* `html/forms/text_field_input_type.cc:464` `CreateShadowSubtree` (inner editor alone, or container > editing view port > inner editor when there is a spin button, a datalist or a search field's button), `AdjustStyle`, `UpdateView`, `UpdatePlaceholderText`.
* `html/forms/text_control_inner_elements.cc:133` onwards: `TextControlInnerEditorElement::CustomStyleForLayoutObject` / `CreateInnerEditorStyle` (white-space, overflow, line-height, text-overflow, `user-modify`, unicode-bidi); `:50` `EditingViewPortElement`.
* `html/forms/text_control_element.cc`: `CreateInnerEditorElement`, `SetInnerEditorValue`, `select`, `SetSelectionRange`.
* `layout/forms/layout_text_control_single_line.{h,cc}`, `layout_text_control.cc`, `layout_text_control_inner_editor.{h,cc}`; the default inline size from `size` (`layout/layout_box.cc` `TextFieldIntrinsicInlineSize`); vertical centring of the inner editor (`layout/block_layout_algorithm.cc`, search TextField / inner editor); the baseline.
* `html/resources/html.css` (input, `::placeholder`, `:622` onwards, `input[type=password]`).

## Scope of this PR
1. `html/input_type_view.go` (`updateInputShadowTree`): a text field gets a user-agent shadow tree with an inner editor holding the value (sanitised as Blink does: one line). It must not leak into the DOM (childNodes, innerHTML, querySelector, events' path to script).
2. Layout: Blink's sizes. Remove the declared 173x19 and size the box from `size`, the font and the line height, as Blink does. Every number checked against Chrome 159.
3. The selection from `select()`, and the caret when focused, inside the inner editor. Script sees the same ranges as in Chrome (`js/dom_selection.go` `documentRange`, #845).
4. `type=password` must never show its value: disc characters (`-webkit-text-security`). If that does not fit, lay out no text for it and list it.
Not in this PR, list with the difference from Chrome: placeholder text, spin buttons, search cancel button, datalist arrow, date/time fields, file inputs, selectionStart/End for script. **Date, time, colour and file inputs are not text fields: do not show their raw value.** If a type cannot be shown right, it must look no worse than today.

## Risk
Values become visible in about 140 test files (css-ui 54, css-transforms 34, selectors 11, css-overflow 9, css-pseudo 8, …), so tests that pass today only because both sides are blank can start to fail. For each one look at the picture against Chrome's; repair the cause. A new failure on a test Chrome passes blocks the merge. If the font of the field is the cause (`font: -webkit-small-control` is Arial 13.3333px in Chrome), say which font Chrome uses on this box and on wpt.fyi.

## Files
Yours: `html/{input_type_view,text_control_element,editing,range_input_type,base_button_input_type}.go` and new files in `pkg/html`; `css/{cascade,layout_theme}.go`; `layout/{intrinsic_sizing,layout_tree_builder,block_layout,block_layout_algorithm_utils,flex_layout,grid_layout,out_of_flow_layout,fragment_geometry}.go`; `render/{frame_caret,selection_paint}.go`; `js/{scroll_into_view,dom_selection}.go`; tests.
Also yours: `layout/min_max_sizing.go` except `measureInlineMinMax`, which is lane 3's.
Held, do not touch: **lane 1 (LOU-1124)** `text/{font_fallback_iterator,shaping_line_breaker,han_kerning,font_features}.go`, `render/{shape_result_bloberizer,text_decoration_skip_ink}.go`, `layout/{bidi,ruby_utils,hyphen_result,inline_layout_ruby}.go`. **Lane 2 (LOU-1024)** the other `pkg/text` font files, `css/{font_selection,text_properties,stylesheet}.go`, `render/{render,svg_text_painter,text_decoration_info}.go`. **Lane 3 (LOU-1597)** `layout/{inline_layout,line_breaker,paragraph_line_breaker,score_line_breaker,layout_input_node,inline_break_token}.go` (for the `<input>` case in `layout_input_node.go:384` ask first and name the lines), `measureInlineMinMax`, the text-indent functions of `css/style.go`. **#821** `css/matcher.go`, `js/{engine,event_loop,event_target,element_from_point,dom_animation}.go`, `visualtest/helpers.go`, `resource/renderer.go`, `render/hit_testing.go`. **#839/#844** `go.mod`, `html/{base_element,input_element,parser,shadow_root,tree_scope}.go` (if you need `shadow_root.go` or `input_element.go`, ask first and name the lines), `js/{dom,dom_event,engine,event_path,event_target,file_reader,html_element_popover,message_event,register_bindings,shadow_root,custom_element_registry}.go`, `js/bindings/*`.

## Proof
* RED first: the target; unit tests with Chrome 159's border box, baseline and text position for: default; `size`; font-size, line-height, padding, explicit height larger and smaller than the line; text-align; rtl value; vertical writing mode; `appearance: none`; flex and grid items; percentage and stretch widths; every text type (text, search, tel, url, email, number, password, unknown).
* A generated comparison with Chrome 159, mismatches before and after in the PR.
* Values set by script (`input.value = …`, `setAttribute("value")`, type changes) reach the inner editor.
* Gate: css-pseudo css-ui css-transforms selectors css-overflow css-sizing css-flexbox css-grid css-align css-contain css-position css-backgrounds css-inline css-multicol css-scrollbars css-cascade css-color css-display css-ruby css-tables css-text css2. Split over at most 4 commands.
* Cost: pages without text fields within 1%.
