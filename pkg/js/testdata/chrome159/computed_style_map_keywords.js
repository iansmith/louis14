// The interface of the value computedStyleMap() has for each identifier a
// property takes: every name Chrome 159 has (computed_style_map_names.js) with
// every keyword of core/css/css_value_keywords.json5 it takes as its whole
// value. A name that takes any identifier has a few. Left out are the names
// that take no identifier, the named colours and the -internal- keywords.
var lines = `
-epub-caption-side: bottom top
-epub-text-combine: horizontal none
-epub-text-emphasis: circle currentcolor dot double-circle filled none open sesame triangle
-epub-text-emphasis-color: currentcolor
-epub-text-emphasis-style: circle dot double-circle filled none open sesame triangle
-epub-text-orientation: sideways sideways-right upright vertical-right
-epub-text-transform: capitalize lowercase math-auto none uppercase
-epub-word-break: auto-phrase break-all break-word keep-all normal
-epub-writing-mode: horizontal-tb vertical-lr vertical-rl
-webkit-align-content: baseline center end flex-end flex-start flow-end flow-start normal space-around space-between space-evenly start stretch
-webkit-align-items: baseline center end flex-end flex-start flow-end flow-start normal self-end self-start start stretch
-webkit-align-self: anchor-center auto baseline center end flex-end flex-start flow-end flow-start normal self-end self-start start stretch
-webkit-animation: --Foo Foo all auto none normal
-webkit-animation-direction: alternate alternate-reverse normal reverse
-webkit-animation-duration: auto
-webkit-animation-fill-mode: backwards both forwards none
-webkit-animation-iteration-count: infinite
-webkit-animation-name: --Foo Foo all auto none normal
-webkit-animation-play-state: paused running
-webkit-animation-timing-function: ease ease-in ease-in-out ease-out linear step-end step-start
-webkit-app-region: drag no-drag none
-webkit-appearance: auto base-select button checkbox listbox menulist menulist-button meter none progress-bar radio searchfield slider-vertical textarea textfield
-webkit-backface-visibility: hidden visible
-webkit-background-clip: border-box content-box padding-box text
-webkit-background-origin: border border-box content content-box padding padding-box
-webkit-background-size: auto contain cover
-webkit-border-after: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
-webkit-border-after-color: currentcolor
-webkit-border-after-style: dashed dotted double groove hidden inset none outset ridge solid
-webkit-border-after-width: medium thick thin
-webkit-border-before: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
-webkit-border-before-color: currentcolor
-webkit-border-before-style: dashed dotted double groove hidden inset none outset ridge solid
-webkit-border-before-width: medium thick thin
-webkit-border-end: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
-webkit-border-end-color: currentcolor
-webkit-border-end-style: dashed dotted double groove hidden inset none outset ridge solid
-webkit-border-end-width: medium thick thin
-webkit-border-image: none repeat round space stretch
-webkit-border-start: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
-webkit-border-start-color: currentcolor
-webkit-border-start-style: dashed dotted double groove hidden inset none outset ridge solid
-webkit-border-start-width: medium thick thin
-webkit-box-align: baseline center end start stretch
-webkit-box-decoration-break: clone slice
-webkit-box-direction: normal reverse
-webkit-box-orient: block-axis horizontal inline-axis vertical
-webkit-box-pack: center end justify start
-webkit-box-reflect: above below left right
-webkit-box-shadow: none
-webkit-box-sizing: border-box content-box
-webkit-clip-path: border-box content-box fill-box margin-box none padding-box stroke-box view-box
-webkit-column-break-after: always auto avoid
-webkit-column-break-before: always auto avoid
-webkit-column-break-inside: auto avoid
-webkit-column-count: auto
-webkit-column-gap: normal
-webkit-column-rule: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
-webkit-column-rule-color: currentcolor
-webkit-column-rule-style: dashed dotted double groove hidden inset none outset ridge solid
-webkit-column-rule-width: medium thick thin
-webkit-column-span: all none
-webkit-column-width: auto
-webkit-columns: auto
-webkit-filter: none
-webkit-flex: auto content fit-content max-content min-content none stretch
-webkit-flex-basis: auto content fit-content max-content min-content stretch
-webkit-flex-direction: column column-reverse row row-reverse
-webkit-flex-flow: balance column column-reverse nowrap row row-reverse wrap wrap-reverse
-webkit-flex-wrap: balance nowrap wrap wrap-reverse
-webkit-font-feature-settings: normal
-webkit-font-smoothing: antialiased auto none subpixel-antialiased
-webkit-hyphenate-character: auto
-webkit-justify-content: center end flex-end flex-start flow-end flow-start left normal right space-around space-between space-evenly start stretch
-webkit-line-break: after-white-space auto loose normal strict
-webkit-line-clamp: none
-webkit-locale: auto
-webkit-logical-height: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content auto fit-content max-content min-content stretch
-webkit-logical-width: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content auto fit-content max-content min-content stretch
-webkit-margin-after: auto
-webkit-margin-before: auto
-webkit-margin-end: auto
-webkit-margin-start: auto
-webkit-mask: add alpha border border-box bottom center content content-box exclude intersect left luminance match-source no-repeat none padding padding-box repeat repeat-x repeat-y right round space subtract text top
-webkit-mask-box-image: none repeat round space stretch
-webkit-mask-box-image-repeat: repeat round space stretch
-webkit-mask-box-image-source: none
-webkit-mask-box-image-width: auto
-webkit-mask-clip: border border-box content content-box padding padding-box text
-webkit-mask-composite: clear copy destination-atop destination-in destination-out destination-over plus-lighter source-atop source-in source-out source-over xor
-webkit-mask-image: none
-webkit-mask-origin: border border-box content content-box padding padding-box
-webkit-mask-position: bottom center left right top
-webkit-mask-position-x: center left right
-webkit-mask-position-y: bottom center top
-webkit-mask-repeat: no-repeat repeat repeat-x repeat-y round space
-webkit-mask-size: auto contain cover
-webkit-max-logical-height: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content fit-content max-content min-content none stretch
-webkit-max-logical-width: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content fit-content max-content min-content none stretch
-webkit-min-logical-height: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content auto fit-content max-content min-content stretch
-webkit-min-logical-width: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content auto fit-content max-content min-content stretch
-webkit-perspective: none
-webkit-perspective-origin: bottom center left right top
-webkit-perspective-origin-x: center left right
-webkit-perspective-origin-y: bottom center top
-webkit-print-color-adjust: economy exact
-webkit-rtl-ordering: logical visual
-webkit-ruby-position: after before
-webkit-shape-outside: border-box content-box margin-box none padding-box
-webkit-tap-highlight-color: currentcolor
-webkit-text-combine: horizontal none
-webkit-text-decorations-in-effect: blink grammar-error line-through none overline spelling-error underline
-webkit-text-emphasis: circle currentcolor dot double-circle filled none open sesame triangle
-webkit-text-emphasis-color: currentcolor
-webkit-text-emphasis-position: over under
-webkit-text-emphasis-style: circle dot double-circle filled none open sesame triangle
-webkit-text-fill-color: currentcolor
-webkit-text-orientation: sideways sideways-right upright vertical-right
-webkit-text-security: circle disc none square
-webkit-text-size-adjust: auto none
-webkit-text-stroke: currentcolor medium thick thin
-webkit-text-stroke-color: currentcolor
-webkit-text-stroke-width: medium thick thin
-webkit-transform: none
-webkit-transform-origin: bottom center left right top
-webkit-transform-origin-x: center left right
-webkit-transform-origin-y: bottom center top
-webkit-transform-style: flat preserve-3d
-webkit-transition: --Foo Foo all auto none normal
-webkit-transition-property: --Foo Foo all auto none normal
-webkit-transition-timing-function: ease ease-in ease-in-out ease-out linear step-end step-start
-webkit-user-drag: auto element none
-webkit-user-modify: read-only read-write read-write-plaintext-only
-webkit-user-select: all auto none text
-webkit-writing-mode: horizontal-tb vertical-lr vertical-rl
accent-color: auto currentcolor
align-content: baseline center end flex-end flex-start flow-end flow-start normal space-around space-between space-evenly start stretch
align-items: baseline center end flex-end flex-start flow-end flow-start normal self-end self-start start stretch
align-self: anchor-center auto baseline center end flex-end flex-start flow-end flow-start normal self-end self-start start stretch
alignment-baseline: after-edge alphabetic auto baseline before-edge central hanging ideographic mathematical middle text-after-edge text-before-edge
anchor-name: --Foo none
anchor-scope: --Foo all none
animation: --Foo Foo all auto none normal
animation-composition: accumulate add replace
animation-direction: alternate alternate-reverse normal reverse
animation-duration: auto
animation-fill-mode: backwards both forwards none
animation-iteration-count: infinite
animation-name: --Foo Foo all auto none normal
animation-play-state: paused running
animation-range: contain cover entry entry-crossing exit exit-crossing normal scroll
animation-range-end: contain cover entry entry-crossing exit exit-crossing normal scroll
animation-range-start: contain cover entry entry-crossing exit exit-crossing normal scroll
animation-timeline: --Foo auto none
animation-timing-function: ease ease-in ease-in-out ease-out linear step-end step-start
animation-trigger: none
app-region: drag no-drag none
appearance: auto base-select button checkbox listbox menulist menulist-button meter none progress-bar radio searchfield slider-vertical textarea textfield
aspect-ratio: auto
backdrop-filter: none
backface-visibility: hidden visible
background: border-area border-box bottom center content-box currentcolor fixed left local no-repeat none padding-box repeat repeat-x repeat-y right round scroll space text top
background-attachment: fixed local scroll
background-blend-mode: color color-burn color-dodge darken difference exclusion hard-light hue lighten luminosity multiply normal overlay saturation screen soft-light
background-clip: border-area border-box content-box padding-box text
background-color: currentcolor
background-image: none
background-origin: border-box content-box padding-box
background-position: bottom center left right top
background-position-x: center left right
background-position-y: bottom center top
background-repeat: no-repeat repeat repeat-x repeat-y round space
background-size: auto contain cover
baseline-shift: baseline sub super
baseline-source: auto first last
block-size: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content auto fit-content max-content min-content stretch
border: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
border-block: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
border-block-color: currentcolor
border-block-end: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
border-block-end-color: currentcolor
border-block-end-style: dashed dotted double groove hidden inset none outset ridge solid
border-block-end-width: medium thick thin
border-block-start: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
border-block-start-color: currentcolor
border-block-start-style: dashed dotted double groove hidden inset none outset ridge solid
border-block-start-width: medium thick thin
border-block-style: dashed dotted double groove hidden inset none outset ridge solid
border-block-width: medium thick thin
border-bottom: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
border-bottom-color: currentcolor
border-bottom-style: dashed dotted double groove hidden inset none outset ridge solid
border-bottom-width: medium thick thin
border-collapse: collapse separate
border-color: currentcolor
border-image: none repeat round space stretch
border-image-repeat: repeat round space stretch
border-image-source: none
border-image-width: auto
border-inline: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
border-inline-color: currentcolor
border-inline-end: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
border-inline-end-color: currentcolor
border-inline-end-style: dashed dotted double groove hidden inset none outset ridge solid
border-inline-end-width: medium thick thin
border-inline-start: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
border-inline-start-color: currentcolor
border-inline-start-style: dashed dotted double groove hidden inset none outset ridge solid
border-inline-start-width: medium thick thin
border-inline-style: dashed dotted double groove hidden inset none outset ridge solid
border-inline-width: medium thick thin
border-left: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
border-left-color: currentcolor
border-left-style: dashed dotted double groove hidden inset none outset ridge solid
border-left-width: medium thick thin
border-right: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
border-right-color: currentcolor
border-right-style: dashed dotted double groove hidden inset none outset ridge solid
border-right-width: medium thick thin
border-shape: none
border-style: dashed dotted double groove hidden inset none outset ridge solid
border-top: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
border-top-color: currentcolor
border-top-style: dashed dotted double groove hidden inset none outset ridge solid
border-top-width: medium thick thin
border-width: medium thick thin
bottom: auto
box-decoration-break: clone slice
box-shadow: none
box-sizing: border-box content-box
break-after: auto avoid avoid-column avoid-page column left page recto right verso
break-before: auto avoid avoid-column avoid-page column left page recto right verso
break-inside: auto avoid avoid-column avoid-page
buffered-rendering: auto dynamic static
caption-side: bottom top
caret-animation: auto manual
caret-color: auto currentcolor
caret-shape: auto bar block underscore
clear: both inline-end inline-start left none right
clip: auto
clip-path: border-box content-box fill-box margin-box none padding-box stroke-box view-box
clip-rule: evenodd nonzero
color: currentcolor
color-interpolation: auto linearrgb srgb
color-interpolation-filters: auto linearrgb srgb
color-rendering: auto optimizequality optimizespeed
color-scheme: --Foo Foo all auto none normal
column-count: auto
column-fill: auto balance
column-gap: normal
column-height: auto
column-rule: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
column-rule-break: intersection none normal
column-rule-color: currentcolor
column-rule-inset: overlap-join
column-rule-inset-cap: overlap-join
column-rule-inset-cap-end: overlap-join
column-rule-inset-cap-start: overlap-join
column-rule-inset-end: overlap-join
column-rule-inset-junction: overlap-join
column-rule-inset-junction-end: overlap-join
column-rule-inset-junction-start: overlap-join
column-rule-inset-start: overlap-join
column-rule-style: dashed dotted double groove hidden inset none outset ridge solid
column-rule-visibility-items: all around between normal
column-rule-width: medium thick thin
column-span: all none
column-width: auto
column-wrap: auto nowrap wrap
columns: auto
contain: content inline-size layout none paint size strict style
contain-intrinsic-block-size: none
contain-intrinsic-height: none
contain-intrinsic-inline-size: none
contain-intrinsic-size: none
contain-intrinsic-width: none
container: --Foo Foo all auto none normal
container-name: --Foo Foo all auto none normal
container-type: anchored inline-size normal scroll-state size
content: close-quote no-close-quote no-open-quote none normal open-quote
content-visibility: auto hidden visible
corner-block-end-shape: bevel notch round scoop square squircle
corner-block-start-shape: bevel notch round scoop square squircle
corner-bottom-left-shape: bevel notch round scoop square squircle
corner-bottom-right-shape: bevel notch round scoop square squircle
corner-bottom-shape: bevel notch round scoop square squircle
corner-end-end-shape: bevel notch round scoop square squircle
corner-end-start-shape: bevel notch round scoop square squircle
corner-inline-end-shape: bevel notch round scoop square squircle
corner-inline-start-shape: bevel notch round scoop square squircle
corner-left-shape: bevel notch round scoop square squircle
corner-right-shape: bevel notch round scoop square squircle
corner-shape: bevel notch round scoop square squircle
corner-start-end-shape: bevel notch round scoop square squircle
corner-start-start-shape: bevel notch round scoop square squircle
corner-top-left-shape: bevel notch round scoop square squircle
corner-top-right-shape: bevel notch round scoop square squircle
corner-top-shape: bevel notch round scoop square squircle
counter-increment: --Foo Foo all auto none normal
counter-reset: --Foo Foo all auto none normal
counter-set: --Foo Foo all auto none normal
cursor: -webkit-grab -webkit-grabbing -webkit-zoom-in -webkit-zoom-out alias all-scroll auto cell col-resize context-menu copy crosshair default e-resize ew-resize grab grabbing help move n-resize ne-resize nesw-resize no-drop none not-allowed ns-resize nw-resize nwse-resize pointer progress row-resize s-resize se-resize sw-resize text vertical-text w-resize wait zoom-in zoom-out
d: none
direction: ltr rtl
display: -webkit-box -webkit-flex -webkit-inline-box -webkit-inline-flex block contents flex flow flow-root grid inline inline-block inline-flex inline-grid inline-table list-item math none ruby ruby-text table table-caption table-cell table-column table-column-group table-footer-group table-header-group table-row table-row-group
dominant-baseline: alphabetic auto central hanging ideographic mathematical middle no-change reset-size text-after-edge text-before-edge use-script
dynamic-range-limit: constrained no-limit standard
empty-cells: hide show
field-sizing: content fixed
fill: context-fill context-stroke currentcolor none
fill-rule: evenodd nonzero
filter: none
flex: auto content fit-content max-content min-content none stretch
flex-basis: auto content fit-content max-content min-content stretch
flex-direction: column column-reverse row row-reverse
flex-flow: balance column column-reverse nowrap row row-reverse wrap wrap-reverse
flex-wrap: balance nowrap wrap wrap-reverse
float: inline-end inline-start left none right
flood-color: currentcolor
font: -webkit-control -webkit-mini-control -webkit-small-control caption icon message-box small-caption status-bar
font-family: --Foo Foo all auto none normal
font-feature-settings: normal
font-kerning: auto none normal
font-language-override: normal
font-optical-sizing: auto none
font-palette: --Foo dark light normal
font-size: -webkit-xxx-large large larger math medium small smaller x-large x-small xx-large xx-small xxx-large
font-size-adjust: from-font none
font-stretch: condensed expanded extra-condensed extra-expanded normal semi-condensed semi-expanded ultra-condensed ultra-expanded
font-style: italic normal oblique
font-synthesis: none small-caps style weight
font-synthesis-small-caps: auto none
font-synthesis-style: auto none
font-synthesis-weight: auto none
font-variant: all-petite-caps all-small-caps common-ligatures contextual diagonal-fractions discretionary-ligatures emoji full-width historical-forms historical-ligatures jis04 jis78 jis83 jis90 lining-nums no-common-ligatures no-contextual no-discretionary-ligatures no-historical-ligatures none normal oldstyle-nums ordinal petite-caps proportional-nums proportional-width ruby simplified slashed-zero small-caps stacked-fractions sub super tabular-nums text titling-caps traditional unicase unicode
font-variant-alternates: historical-forms normal
font-variant-caps: all-petite-caps all-small-caps normal petite-caps small-caps titling-caps unicase
font-variant-east-asian: full-width jis04 jis78 jis83 jis90 normal proportional-width ruby simplified traditional
font-variant-emoji: emoji normal text unicode
font-variant-ligatures: common-ligatures contextual discretionary-ligatures historical-ligatures no-common-ligatures no-contextual no-discretionary-ligatures no-historical-ligatures none normal
font-variant-numeric: diagonal-fractions lining-nums normal oldstyle-nums ordinal proportional-nums slashed-zero stacked-fractions tabular-nums
font-variant-position: normal sub super
font-variation-settings: normal
font-weight: bold bolder lighter normal
forced-color-adjust: auto none preserve-parent-color
frame-sizing: auto content-block-size content-height content-inline-size content-width
gap: normal
grid: none
grid-area: --Foo Foo all auto none normal
grid-auto-columns: auto max-content min-content
grid-auto-flow: column dense row
grid-auto-rows: auto max-content min-content
grid-column: --Foo Foo all auto none normal
grid-column-end: --Foo Foo all auto none normal
grid-column-gap: normal
grid-column-start: --Foo Foo all auto none normal
grid-gap: normal
grid-row: --Foo Foo all auto none normal
grid-row-end: --Foo Foo all auto none normal
grid-row-gap: normal
grid-row-start: --Foo Foo all auto none normal
grid-template: none
grid-template-areas: none
grid-template-columns: auto max-content min-content none subgrid
grid-template-rows: auto max-content min-content none subgrid
height: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content auto fit-content max-content min-content stretch
hyphenate-character: auto
hyphenate-limit-chars: auto
hyphens: auto manual none
image-orientation: from-image none
image-rendering: -webkit-optimize-contrast auto crisp-edges pixelated
initial-letter: normal
inline-size: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content auto fit-content max-content min-content stretch
inset: auto
inset-block: auto
inset-block-end: auto
inset-block-start: auto
inset-inline: auto
inset-inline-end: auto
inset-inline-start: auto
interactivity: auto inert
interest-delay: normal
interest-delay-end: normal
interest-delay-start: normal
interpolate-size: allow-keywords numeric-only
isolation: auto isolate
justify-content: center end flex-end flex-start flow-end flow-start left normal right space-around space-between space-evenly start stretch
justify-items: baseline center end flex-end flex-start flow-end flow-start left legacy normal right self-end self-start start stretch
justify-self: anchor-center auto baseline center end flex-end flex-start flow-end flow-start left normal right self-end self-start start stretch
left: auto
letter-spacing: normal
lighting-color: currentcolor
line-break: anywhere auto loose normal strict
line-height: normal
list-style: --Foo Foo all auto none normal
list-style-image: none
list-style-position: inside outside
list-style-type: --Foo Foo all auto none normal
margin: auto
margin-block: auto
margin-block-end: auto
margin-block-start: auto
margin-bottom: auto
margin-inline: auto
margin-inline-end: auto
margin-inline-start: auto
margin-left: auto
margin-right: auto
margin-top: auto
margin-trim: block block-end block-start none
marker: none
marker-end: none
marker-mid: none
marker-start: none
mask: add alpha border-box bottom center content-box exclude fill-box intersect left luminance match-source no-clip no-repeat none padding-box repeat repeat-x repeat-y right round space stroke-box subtract top view-box
mask-clip: border-box content-box fill-box no-clip padding-box stroke-box view-box
mask-composite: add exclude intersect subtract
mask-image: none
mask-mode: alpha luminance match-source
mask-origin: border-box content-box fill-box padding-box stroke-box view-box
mask-position: bottom center left right top
mask-repeat: no-repeat repeat repeat-x repeat-y round space
mask-size: auto contain cover
mask-type: alpha luminance
math-depth: auto-add
math-shift: compact normal
math-style: compact normal
max-block-size: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content fit-content max-content min-content none stretch
max-height: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content fit-content max-content min-content none stretch
max-inline-size: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content fit-content max-content min-content none stretch
max-width: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content fit-content max-content min-content none stretch
min-block-size: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content auto fit-content max-content min-content stretch
min-height: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content auto fit-content max-content min-content stretch
min-inline-size: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content auto fit-content max-content min-content stretch
min-width: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content auto fit-content max-content min-content stretch
mix-blend-mode: color color-burn color-dodge darken difference exclusion hard-light hue lighten luminosity multiply normal overlay plus-lighter saturation screen soft-light
object-fit: contain cover fill none scale-down
object-position: bottom center left right top
object-view-box: none
offset: auto border-box bottom center content-box fill-box left none normal padding-box right stroke-box top view-box
offset-anchor: auto bottom center left right top
offset-path: border-box content-box fill-box none padding-box stroke-box view-box
offset-position: auto bottom center left normal right top
offset-rotate: auto reverse
outline: -webkit-focus-ring-color auto currentcolor dashed dotted double groove inset medium none outset ridge solid thick thin
outline-color: -webkit-focus-ring-color currentcolor
outline-style: auto dashed dotted double groove inset none outset ridge solid
outline-width: medium thick thin
overflow: auto clip hidden overlay scroll visible
overflow-anchor: auto none visible
overflow-block: auto clip hidden overlay scroll visible
overflow-clip-margin: border-box content-box padding-box
overflow-inline: auto clip hidden overlay scroll visible
overflow-wrap: anywhere break-word normal
overflow-x: auto clip hidden overlay scroll visible
overflow-y: auto clip hidden overlay scroll visible
overlay: auto none
overscroll-behavior: auto chain contain none
overscroll-behavior-block: auto chain contain none
overscroll-behavior-inline: auto chain contain none
overscroll-behavior-x: auto chain contain none
overscroll-behavior-y: auto chain contain none
page: --Foo Foo all auto none normal
page-break-after: always auto avoid left right
page-break-before: always auto avoid left right
page-break-inside: auto avoid
page-margin-safety: add clamp none
page-orientation: rotate-left rotate-right upright
paint-order: fill markers normal stroke
perspective: none
perspective-origin: bottom center left right top
place-content: baseline center end flex-end flex-start flow-end flow-start normal space-around space-between space-evenly start stretch
place-items: baseline center end flex-end flex-start flow-end flow-start normal self-end self-start start stretch
place-self: anchor-center auto baseline center end flex-end flex-start flow-end flow-start normal self-end self-start start stretch
pointer-events: all auto bounding-box fill none painted stroke visible visiblefill visiblepainted visiblestroke
position: absolute fixed relative static sticky
position-anchor: --Foo auto none normal
position-area: block-end block-start bottom center end inline-end inline-start left none right self-block-end self-block-start self-end self-inline-end self-inline-start self-start self-x-end self-x-start self-y-end self-y-start span-all span-block-end span-block-start span-bottom span-end span-inline-end span-inline-start span-left span-right span-self-block-end span-self-block-start span-self-end span-self-inline-end span-self-inline-start span-self-start span-self-x-end span-self-x-start span-self-y-end span-self-y-start span-start span-top span-x-end span-x-start span-y-end span-y-start start top x-end x-start y-end y-start
position-try: --Foo block-end block-start bottom center end flip-block flip-inline flip-start flip-x flip-y inline-end inline-start left none right self-block-end self-block-start self-end self-inline-end self-inline-start self-start self-x-end self-x-start self-y-end self-y-start span-all span-block-end span-block-start span-bottom span-end span-inline-end span-inline-start span-left span-right span-self-block-end span-self-block-start span-self-end span-self-inline-end span-self-inline-start span-self-start span-self-x-end span-self-x-start span-self-y-end span-self-y-start span-start span-top span-x-end span-x-start span-y-end span-y-start start top x-end x-start y-end y-start
position-try-fallbacks: --Foo block-end block-start bottom center end flip-block flip-inline flip-start flip-x flip-y inline-end inline-start left none right self-block-end self-block-start self-end self-inline-end self-inline-start self-start self-x-end self-x-start self-y-end self-y-start span-all span-block-end span-block-start span-bottom span-end span-inline-end span-inline-start span-left span-right span-self-block-end span-self-block-start span-self-end span-self-inline-end span-self-inline-start span-self-start span-self-x-end span-self-x-start span-self-y-end span-self-y-start span-start span-top span-x-end span-x-start span-y-end span-y-start start top x-end x-start y-end y-start
position-try-order: most-block-size most-height most-inline-size most-width normal
position-visibility: always anchor-valid anchor-visible anchors-visible no-overflow
print-color-adjust: economy exact
quotes: auto none
reading-flow: flex-flow flex-visual grid-columns grid-order grid-rows normal source-order
resize: auto block both horizontal inline none vertical
right: auto
rotate: none
row-gap: normal
row-rule: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
row-rule-break: intersection none normal
row-rule-color: currentcolor
row-rule-inset: overlap-join
row-rule-inset-cap: overlap-join
row-rule-inset-cap-end: overlap-join
row-rule-inset-cap-start: overlap-join
row-rule-inset-end: overlap-join
row-rule-inset-junction: overlap-join
row-rule-inset-junction-end: overlap-join
row-rule-inset-junction-start: overlap-join
row-rule-inset-start: overlap-join
row-rule-style: dashed dotted double groove hidden inset none outset ridge solid
row-rule-visibility-items: all around between normal
row-rule-width: medium thick thin
ruby-align: center space-around space-between start
ruby-overhang: auto none spaces
ruby-position: over under
rule: currentcolor dashed dotted double groove hidden inset medium none outset ridge solid thick thin
rule-break: intersection none normal
rule-color: currentcolor
rule-inset: overlap-join
rule-inset-cap: overlap-join
rule-inset-end: overlap-join
rule-inset-junction: overlap-join
rule-inset-start: overlap-join
rule-overlap: column-over-row row-over-column
rule-style: dashed dotted double groove hidden inset none outset ridge solid
rule-visibility-items: all around between normal
rule-width: medium thick thin
rx: auto
ry: auto
scale: none
scroll-axis-lock: auto none
scroll-behavior: auto smooth
scroll-initial-target: nearest none
scroll-marker-group: after before none
scroll-padding: auto
scroll-padding-block: auto
scroll-padding-block-end: auto
scroll-padding-block-start: auto
scroll-padding-bottom: auto
scroll-padding-inline: auto
scroll-padding-inline-end: auto
scroll-padding-inline-start: auto
scroll-padding-left: auto
scroll-padding-right: auto
scroll-padding-top: auto
scroll-snap-align: center end none start
scroll-snap-stop: always normal
scroll-snap-type: block both inline none pair x y
scroll-target-group: auto none
scroll-timeline: --Foo none
scroll-timeline-axis: block inline x y
scroll-timeline-name: --Foo none
scrollbar-color: auto
scrollbar-gutter: auto stable
scrollbar-width: auto none thin
shape-outside: border-box content-box margin-box none padding-box
shape-rendering: auto crispedges geometricprecision optimizespeed
size: a3 a4 a5 auto b4 b5 jis-b4 jis-b5 landscape ledger legal letter portrait
speak: digits literal-punctuation no-punctuation none normal spell-out
stop-color: currentcolor
stroke: context-fill context-stroke currentcolor none
stroke-dasharray: none
stroke-linecap: butt round square
stroke-linejoin: bevel miter round
table-layout: auto fixed
text-align: -webkit-auto -webkit-center -webkit-left -webkit-match-parent -webkit-right center end justify left right start
text-align-last: auto center end justify left right start
text-anchor: end middle start
text-autospace: no-autospace normal
text-box: auto none normal text trim-both trim-end trim-start
text-box-edge: auto text
text-box-trim: none trim-both trim-end trim-start
text-combine-upright: all none
text-decoration: auto blink currentcolor dashed dotted double from-font grammar-error line-through none overline solid spelling-error underline wavy
text-decoration-color: currentcolor
text-decoration-inset: auto
text-decoration-line: blink grammar-error line-through none overline spelling-error underline
text-decoration-skip-ink: all auto none
text-decoration-style: dashed dotted double solid wavy
text-decoration-thickness: auto from-font
text-emphasis: circle currentcolor dot double-circle filled none open sesame triangle
text-emphasis-color: currentcolor
text-emphasis-position: over under
text-emphasis-style: circle dot double-circle filled none open sesame triangle
text-fit: grow none shrink
text-justify: auto distribute inter-character inter-word none
text-orientation: mixed sideways sideways-right upright
text-overflow: clip ellipsis
text-rendering: auto geometricprecision optimizelegibility optimizespeed
text-shadow: none
text-size-adjust: auto none
text-spacing-trim: normal space-all space-first trim-start
text-transform: capitalize lowercase math-auto none uppercase
text-underline-offset: auto
text-underline-position: auto from-font left right under
text-wrap: auto balance nowrap pretty stable wrap
text-wrap-mode: nowrap wrap
text-wrap-style: auto balance pretty stable
timeline-scope: --Foo none
timeline-trigger: --Foo auto contain cover entry entry-crossing exit exit-crossing none normal scroll
timeline-trigger-activation-range: contain cover entry entry-crossing exit exit-crossing normal scroll
timeline-trigger-activation-range-end: contain cover entry entry-crossing exit exit-crossing normal scroll
timeline-trigger-activation-range-start: contain cover entry entry-crossing exit exit-crossing normal scroll
timeline-trigger-active-range: auto contain cover entry entry-crossing exit exit-crossing normal scroll
timeline-trigger-active-range-end: auto contain cover entry entry-crossing exit exit-crossing normal scroll
timeline-trigger-active-range-start: auto contain cover entry entry-crossing exit exit-crossing normal scroll
timeline-trigger-name: --Foo none
timeline-trigger-source: --Foo auto none
top: auto
touch-action: auto manipulation none pan-down pan-left pan-right pan-up pan-x pan-y pinch-zoom
transform: none
transform-box: border-box content-box fill-box stroke-box view-box
transform-origin: bottom center left right top
transform-style: flat preserve-3d
transition: --Foo Foo all auto none normal
transition-behavior: allow-discrete normal
transition-property: --Foo Foo all auto none normal
transition-timing-function: ease ease-in ease-in-out ease-out linear step-end step-start
translate: none
trigger-scope: --Foo all none
unicode-bidi: -webkit-isolate -webkit-isolate-override -webkit-plaintext bidi-override embed isolate isolate-override normal plaintext
user-select: all auto none text
vector-effect: non-scaling-stroke none
vertical-align: -webkit-baseline-middle baseline bottom middle sub super text-bottom text-top top
view-timeline: --Foo none
view-timeline-axis: block inline x y
view-timeline-inset: auto
view-timeline-name: --Foo none
view-transition-class: --Foo Foo all auto none normal
view-transition-group: --Foo Foo all auto none normal
view-transition-name: --Foo Foo all none normal
view-transition-scope: all none
visibility: collapse hidden visible
white-space: break-spaces collapse normal nowrap pre pre-line pre-wrap preserve preserve-breaks wrap
white-space-collapse: break-spaces collapse preserve preserve-breaks
width: -webkit-fill-available -webkit-fit-content -webkit-max-content -webkit-min-content auto fit-content max-content min-content stretch
will-change: --Foo Foo auto normal
window-drag: move none
word-break: auto-phrase break-all break-word keep-all normal
word-spacing: normal
word-wrap: anywhere break-word normal
writing-mode: horizontal-tb lr lr-tb rl rl-tb sideways-lr sideways-rl tb tb-rl vertical-lr vertical-rl
z-index: auto
zoom: normal
`.trim().split("\n").map(function(line) {
  var name = line.split(": ")[0];
  return [name, line.split(": ")[1].split(" ").map(function(identifier) {
    var element = document.createElement("div");
    element.setAttribute("style", name + ": " + identifier);
    document.body.appendChild(element);
    return [identifier, element];
  })];
});
lines.forEach(function(line) {
  var name = line[0], identifiers = {};
  line[1].forEach(function(pair) {
    var value = pair[1].computedStyleMap().get(name);
    var type = value ? value.constructor.name : value;
    (identifiers[type] = identifiers[type] || []).push(pair[0]);
  });
  log(name + Object.keys(identifiers).sort().map(function(type) {
    return " " + type + "(" + identifiers[type].join(" ") + ")";
  }).join(""));
});
