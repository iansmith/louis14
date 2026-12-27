# LOU-449: transitions and animations apply inside the cascade

Approved by the orchestrator on 2026-12-24 with one correction (design item 3) and one check
(ancestor animations); both are included. Planned against louis14 `9fbc1f47`.
Branch: `fix/LOU-449-transitions-in-cascade`, empty, at `9fbc1f47`.
"Today" values were measured by `probe_test.go.txt` in this directory (copy it to
`pkg/css/zz_probe_test.go` to run it; never commit it).

## Blink vetting log

Vetted against Chromium on 2026-12-24:

- **pin** = `a9f50e522efa9005e6ec765a9a785c74f5c2c86b`
- **159** = Chrome 159.0.8154.59 = `feb46ee808abee961e9321277b70b55697d3f8ad`

The 159 tree on this machine is partial. It has no `style_resolver.cc`, `css_animations.cc`,
`style_recalc_context.*`, `css_animation_update.h` or interpolation-type files, so claims from
those rest on the pin alone. Paths are below `third_party/blink/renderer/core/`.

| # | Claim | Pin | 159 |
|---|---|---|---|
| B1 | `StyleResolver::ResolveStyle`: base style, then `ApplyAnimatedStyle`, then `StyleAdjuster` again if that applied; the update is stashed and applied after the recalc | `css/resolver/style_resolver.cc:1367-1494`, `:225-244` | absent |
| B2 | `ResolveBaseStyle`: parent overrides, base cascade only, no animations | `style_resolver.cc:1496-1511` | absent |
| B3 | `ApplyAnimatedStyle` (steps below) | `style_resolver.cc:2565-2671`; guard `HasAnimationsOrTransitions` `:260-265`, `:2586` | absent |
| B4 | `BeforeChangeStyleForTransitionUpdate`: a clone of the base with the transitions applied by a cascade; the root's parent is the initial style | `style_resolver.cc:3109-3145` | absent |
| B5 | `StyleCascade::Apply` order (steps below) | `css/resolver/style_cascade.cc:297-323` | `:294-320`, same order |
| B6 | `LookupAndApplyValue` picks declaration or interpolation by origin, so an interpolated `font-size` applies before `UpdateFont` | `style_cascade.cc:959-969` | `:993-1003` |
| B7 | `AddInterpolations` | `style_cascade.cc:290-295` | `:287` |
| B8 | `CSSAnimations::CalculateTransitionUpdate` | `animation/css/css_animations.cc:2954-3064` | absent |
| B9 | `CalculateTransitionUpdateForPropertyHandle`; `CanCalculate...` | `css_animations.cc:2541-2804`; `:2523-2539` | absent |
| B10 | `CalculateBeforeChangeStyle`: base of the old style, with its transitions sampled | `css_animations.cc:3066-3170` | absent |
| B11 | `EnsureAfterChangeStyleIfNecessary`, `EnsureAfterChangeStyle`, `CollectAncestorsToEnsure` | `css_animations.cc:3235-3290`, `:3187-3233`, `:3174-3183` | absent |
| B12 | `CalculateAfterChangeStyle`: the base style if no ancestor animates; an ensured style is kept for all later properties | `css_animations.cc:3293-3309` | absent |
| B13 | `CalculateTransitionActiveInterpolations`: an animation of the property wins | `css_animations.cc:3436-3473` | absent |
| B14 | `StyleRecalcContext::has_animating_ancestor` | `css/style_recalc_context.h:130`, `.cc:63-64`, `:124-125` | absent |
| B15 | `Element::RecalcOwnStyle` cancels only if the *base* style is `display: none`, then clears pseudo-elements and the style | `dom/element.cc:5614-5626` | `:5990-6008` |
| B16 | `Element::DetachLayoutTree` clears and cancels below an undisplayed ancestor | `dom/element.cc:4745-4761` | function `:5110`, cancel `:5131` |
| B17 | `UpdateRootRelativeUnits`: a new root font recalculates all descendants | `dom/element.cc:5732` | `:6107` |
| B18 | `ClampLineWidth`, `ConvertBorderWidth`, `ConvertOutlineOffset` floor to whole px | `css/resolver/style_builder_converter.cc:1964-2014` | `:1965-2015` |
| B20 | Container queries read the container's and the root's *finished* `ComputedStyle`: writing direction, font sizes, line height | `css/css_container_values.cc:34`, `:44-49` | not compared |
| B21 | Root font units read the root's *finished* style; when the element being resolved **is** the root, that style is left null | `css/resolver/element_resolve_context.cc:111-115` | not compared |
| B22 | The ancestor walk counts an ancestor's running CSS *animations* as well as its transitions | `animation/css/css_animation_update.h:332-336` | absent |
| B19 | An interpolated length keeps its units and resolves when applied; a property without a direct length setter goes through `StyleBuilder::ApplyProperty`, hence B18 | `animation/css_length_interpolation_type.cc:240-262` onward; `animation/length_property_functions.cc:522-646` | absent |

## Order of steps: Blink, today, and after

### `ApplyAnimatedStyle` (B3)

| Blink | louis14 today | After |
|---|---|---|
| 1. Base style fully computed | `computeStyle` mixes base and animations (`cascade.go:1255-1470`) | `resolveStyle`: collect once, apply without interpolations |
| 2. Stop if nothing animates | none | same guard; most elements take this exit |
| 3. `SetBaseData` | `baseComputedStyle` set only by `resolveWithTransitions` and `applyTransitionInterpolations` | set in `resolveStyle` |
| 4. `CalculateAnimationUpdate` | inside `computeStyle`, `cascade.go:1438`; runs again on every re-resolve | once per recalc, after the base style |
| 5. `CalculateTransitionUpdate` | walk 1 of `UpdateTransitions`, after the whole document | in `resolveStyle`, before the element's children |
| 6. `AddInterpolations` ×2 | animations into the layers; transitions written over the finished style | both into the layers; new `cascadeRankTransition` above every other rank |
| 7. `cascade.Apply` again | only for custom-property transitions (`transitionedStyle`) | the apply phase runs again, rules not matched again |
| 8. Adjuster again (B1) | not repeated after transitions | part of the apply phase |
| 9. Pending update applied after the recalc | applied at once | applied at once, before the children. *No Blink analog:* there is no `PostStyleUpdateScope`; children read an ancestor's running transitions where Blink reads its pending update |

### `StyleCascade::Apply` (B5)

| Blink | After, in the apply phase |
|---|---|
| Collect declarations if needed | reuse the layers saved at the split point |
| Cascade-affecting, viewport units | existing order kept |
| High priority, interpolations included | custom properties, `font-*`, `writing-mode`, `direction` interpolations first |
| `UpdateFont` | `applyFontAndLineHeight`, first half |
| `line-height`, `UpdateLineHeight` | second half |
| Remaining declarations and interpolations | remaining interpolations, then `absolutizeComputedLengths`, `applyTransformConversions` |
| (adjuster) | `AdjustComputedStyle`, `ResolveAppliedTextDecorations` |

**Split point:** between `cascade.go:1386` (last `applyRules`) and `:1390`
(`resolveSubstitutedKeywords`). It must come before `var()` substitution, so that a custom
property's transition value is seen by every `var()`.

## Design

1. **Collect and apply** (B3, B5). `computeStyle` becomes a collect phase (rules matched once)
   and an apply phase that takes a set of interpolations. The layers are copied only when the
   guard of step 2 says the element may animate.
2. **`resolveStyle` mirrors `ResolveStyle` + `ApplyAnimatedStyle`** (B1, B3). Base, then
   update, then the second apply if any interpolation is active. It also stores
   `node.ComputedStyle`, and does the `display: none` bookkeeping now in walk 1 beside
   `recordDisplayedStyle` (B15, B16).
3. **After-change style per property** (B11, B12, B2). Port `EnsureAfterChangeStyleIfNecessary`
   and `EnsureAfterChangeStyle` with a `resolveBaseStyle` that samples no animation or
   transition and changes no state. **Two inputs, kept apart:**
   - *Inheritance* (parent and layout parent) reads the chain of ancestor **base** styles,
     resolved from the outermost animating ancestor down. That ancestor's own parent is a
     finished style.
   - *The rule collector* (container queries, B20) and the *root font* (`rem`, `rex`, ..., B21)
     read the **finished** styles, as in any other resolve.

   One map of base styles for everything would be wrong: see R14 and R15. When the ancestor
   resolved again is the root itself, there is no root style to read (B21); louis14 has the same
   case in `fontParentStyle`, which is nil for `isRootElement`.
   The walk counts an ancestor's CSS animations too (B22), and `resolveBaseStyle` leaves them out.
   For a child that inherits the animated value unchanged, see R16.
4. **Transitions are opt-in per document.** `styleResolver` gets a field; only the top-level
   call in `engine.go` turns it on (nested documents stay without them). `ApplyStylesToDocument` keeps its meaning.
5. **Synthetic document root.** *No Blink analog:* Blink always has `<html>`. Today the
   synthetic style comes from an unanimated probe of the first element. Instead, resolve the
   first element first, with no parent, as the real root is; build the synthetic style from
   its *final* style; then style the siblings. That fixes case 6 and removes the probe.

### What goes away

| Helper (`transition.go`) | Replaced by |
|---|---|
| `applyTransitionInterpolations` :855 | second apply. Its caller in `UpdateTransitions` goes; `UpdatePseudoElementTransitions` too |
| `customPropertyTransitions` :912, `resolveWithTransitions` :935, `transitionedStyle` :950 | second apply; a custom property is no longer a special case |
| `rebuildTransitionedStyle` :982 | font, line-height and transforms run once, on the result |
| `recomputeLengths` :1001, `hasTransitionValue` :1030 | lengths are computed after the font. `declaredLengths` **stays**: `::first-line` uses it (`lengthForFont`, `style.go:7560`) |
| `propagateInheritedTransitionValue` :1211, `propagateTransitionedValues` :1246 | children are resolved after the parent and just inherit |
| `UpdateTransitions` :1059, `forEachStyledElement` :1120 | both walks go. Walk 1 moves into `resolveStyle`; walk 2 has no job left |
| `UpdatePseudoElementTransitions` :1150 | one entry point that resolves an animating pseudo-element |
| `afterChangeStyle`, `AfterChangeStyle()` (`style.go`) | design item 3 |
| `recomputeTextDecorationInsets` (`engine.go:1079-1120`) | decorations are recorded after transitions apply |

Callers: `engine.go:114-123` (one call remains); `layout_tree_builder.go:1264-1290` (three
calls become one); five test files (see Tests). The other `ComputePseudoElementStyle` callers
(`layout_tree_builder.go:1217, 2092, 2300, 2851, 3517`, `selection_paint.go:392`) stay
stateless and unchanged.

## Hard corners

- **Container queries.** louis14 has no layout-driven pass and no later re-resolution:
  `evaluateContainerQuery` (`cascade.go:4103`) reads the ancestor's *style* width during the
  cascade. So nothing is left that could overwrite `@container` values. In tree order it will
  read the container's transitioned width; today it reads the after-change one, which is wrong
  (R5, R6). If a layout-driven pass is added later, it must not run the update twice.
- **Pseudo-elements.** Styled during tree building, after all elements. Same path, with the
  pseudo-element as animating element (B3); its ancestor walk starts at the originating
  element. The update must run only if the pseudo-element has a box, so the box check moves
  before it. The counter scan (`:2092`) computes the style again without the update, as today.
- **Custom properties.** They enter before substitution (split point). louis14 interpolates an
  unregistered property as a length, number or color; Chrome starts no transition for one.
  This recorded difference (`transition.go` header) stays; it needs `@property`.
- **Animating ancestor.** Per property and per B11. One visible quirk to keep: a child with
  `font-size: 2em` and its own `font-size` transition, under a parent transitioning
  `font-size`. The ancestor's value differs from the child's, so the walk stops, the base style
  is the after-change style, and the child starts from the parent's animated value (R7).
- **Start, run, reverse, end.** The per-property algorithm (`:592-764`) does not change, only
  its inputs and the time it runs. Existing tests cover each; they must stay green unchanged.
- **`getComputedStyle`.** Each read is a full recalc (`computed_style.go`). A second recalc in
  the same frame compares equal base styles and changes nothing (C12).
- **`display: none`.** Cancel only if the base style says none (B15); below an undisplayed
  ancestor always (B16). An animation that sets `display: none` must not cancel itself.
- **Slotted and shadow content.** Parent is `styleParent` (flat tree), as in Blink's
  `LayoutTreeBuilderTraversal::ParentElement`. Each style keeps its `scopeFrame`, so an
  ancestor can be resolved again in its own scope.
- **`currentColor`.** Kept as a keyword and resolved at use, so it follows the animated color
  (C10). Color transitions *between* `currentcolor` and a color are still compared as text; not
  examined in Blink, out of scope.
- **`!important`.** A transition beats it, an animation does not (rank order; C8).

### Cost per frame

Style recalc only, about 1,800 elements, five runs each, spread under 6%:

| Document | Today | Elements resolved after the change |
|---|---|---|
| nothing declared | 26.6 ms | N |
| `* { transition: all }`, idle | 32.4 ms | N |
| `font-size` transition on the root | 32.2 ms | N + 1 |
| `color` transition on the root | 33.3 ms | N + 1 |
| five inherited properties on the root | 50.3 ms | N + 1 |
| custom property on the root | 53.2 ms | N + 1 |

The third column is the design's count, not a measurement. PR 2 adds a test on a resolve
**counter** (exact, not timing) and commits the benchmark. Target: no row slower than today,
and the last two close to the first.

Worst case: `* { transition: all }` *under* a transitioning ancestor. Each element that inherits
the property resolves its ancestor chain for the after-change style, O(N × depth). Blink's
algorithm has the same shape (B11). I will measure it in PR 2 and report before adding a cache,
which would have no Blink analog.

## Tests

`rootface` has an x-height of .45em and a "0" advance of .65em. Transitions are 1s linear; "f0"
is the first frame, "½" is 500 ms.

**No Chrome was run.** The expected values are derived from the Blink source cited.

### RED (each measured wrong today, except where marked)

| # | Case | Today f0 / ½ | Expected f0 / ½ | Why | PR |
|---|---|---|---|---|---|
| R1 | Root 10→20px; `p { font-size: 8px; width: 10rex; height: 10rem }` (case 2) | 90, 200 / same | 45, 100 / 67.5, 150 | B5, B17 | 2 |
| R2 | The same in a fragment without `<html>`: a child and a sibling of the root element (case 6) | 90, 200 / same | 45, 100 / 67.5, 150 | B5; design item 5 | 2 |
| R3 | Child `font-size: 2em; text-indent: 1em` below a 10→20px parent (case 1) | 40, 40 / 40, 40 | 20, 20 / 30, 30 | B6 | 2 |
| R4 | `line-height: 2em`, same transition, and the child inheriting it | 40 / 40 | 20 / 30 | B5 | 2 |
| R5 | Container width 100→300px and font 10→20px; `@container (min-width: 150px)` sets `text-indent: 3em; height: 3px` over `1em; 1px` | 30, 3 / 45, 3 | 10, 1 / 45, 3 | B11; container width is the animated one | 2 |
| R6 | Same container; the query sets `margin-left` 1→101px, itself transitioned | 1 / 51 | 1 / 1 (starts only now) | B9: base value first differs at ½ | 2 |
| R7 | Child `2em` with its own `font-size` transition | 20 / 30 | 20 / 20 | B11 quirk | 2 |
| R8 | `border-top-width` 1→4px (LOU-1387 item 1) | 1 / 2.5 | 1 / 2 | B18, B19 | 2 |
| R9 | `::before { font-size: 2em }` below a transitioning element, with its own transition | not measured | follows R3 and R7 | B3 | 2 |
| R10 | Resolve counter, as in the cost table | not measured | N, or N + 1 | B3 guard | 2 |
| R11 | Keyframes `10ex`→`20ex`, font 20px, halfway (case 3) | 150 | 135 | B19: real x-height | 3 |
| R12 | Root's own keyframes `10rex`→`20rex` (case 5) | 150 | 135 | B19 | 3 |
| R13 | Keyframes `width: 1em; font-size: 20px` → `3em; 40px`, halfway (case 3, LOU-1365) | 40 | 60 (2em × 30px) | B19 | 3 |
| R14 | Container: width 100→300px and `text-indent` 10→20px, both transitioned. Child: inherits `text-indent`, has a transition for it; `@container (min-width: 150px)` sets it to 100px | 10 / 55 | 10 / 15: at ½ a transition 15→100 starts | B20: at f0 the query still sees 100px | 2 |
| R15 | Root: `font-size` and `text-indent` 10→20px. Middle: `text-indent: 1rem`. Child: inherits it, has a transition for it | 10 / 15 | 10 / 10: at ½ a transition 10→15 starts | B21: `1rem` reads the animated root font | 2 |
| R16 | Parent: `text-indent: 10px`, animated 10→20px. Child: inherits it, has a transition for it | 10 / 10 | 10 / 15 at the ½ recalc only | B10-B12, B22; Findings 2 | 2 |

R14 and R15 are wrong today at ½, so both are RED tests. R9 and R10 must be shown red before the implementation; if R9 is green it moves to the next table.

### Characterization (right today; must stay right)

| # | Case | Value f0 / ½ |
|---|---|---|
| C1 | `outline-width: 1em`, font 10→20px | 10 / 15 |
| C2 | `outline-offset: 1ex` | 4 / 6 (4.5 and 6.75 floored) |
| C3 | `tab-size: 2em`, and a child inheriting it | 20 / 30 |
| C4 | `text-indent: 1ch`, and a child inheriting it | 6.5 / 9.75 |
| C5 | Case 4: `border: 1em`; `border-top-width` transition `steps(1, start)` | top 20 / 20, left 10 / 15 |
| C6 | #225 regression: inherited `text-indent`, `tab-size` 10→20px | child 10 / 15 |
| C7 | #225 regression: `@container` value kept under a font transition | ½ of R5 |
| C8 | Transition against `!important` | 10 / 15 |
| C9 | Physical transition against a logical declaration | 10 / 15 |
| C10 | `currentcolor` border under a `color` transition | keyword kept |
| C11 | Descendant of an element that leaves `display: none` | end value, no transition |
| C12 | Two recalcs in one frame | same values, same transitions |
| C13 | Fragment root `font-size: 2em` | 32px once, not twice; sibling `1rem` = 32 |
| C14 | Fragment whose first element is `<style>` | `<style>` is `:root`: `#t` 32px, sibling 16px (`1rem`, `1em`), inherits `:root` rules |
| C15 | Explicit `inherit` of `margin-left` | child 10 / 15 |
| C16 | Child `2em` with a transition, parent's font *animated* | 20 / 20 |
| C18 | An animation started by `@container` in a container whose width transitions through `var()` | 0 / 0 / 0 / 10 / 20 at 100..500 ms |
| C19 | R9 without a transition of its own: `::before { font-size: 2em }` below a transitioning element. Green before PR 2, so it moved here; only the case with its own transition was red | 20 / 30 |

The third #225 regression, a whole-subtree walk per property, is R10.

**Finding:** of case 1's list, `outline-width`, `outline-offset`, `tab-size` and `text-indent`
are right today, as is my reduction of case 4. Only the `2em` child (R3) is still wrong. LOU-449
therefore replaces a repair that works for these and fixes the cases it cannot reach.

### Existing tests that need a new harness

`updateTransitionsFrom` (`transition_test.go:21`) receives *hand-built* new styles that never
went through a cascade, so an update inside the cascade cannot see them. Used in
`transition_test.go`, `animation_interpolate_math_length_test.go:404`,
`font_selector_test.go:185` and `root_font_units_test.go:219`. `transition_update_test.go`
calls `UpdateTransitions` and `UpdatePseudoElementTransitions` directly.

Proposal: give the same declarations as inline `style`, set the same old style on the node, and
run the cascade. Every expected value stays. One subtest, "nil-CascadedProps node neither blocks
nor truncates propagation", tests the walk itself. I would keep its tree and its assertions
(the middle element and the leaf get the parent's value) and drop only the nil field, which a
cascade cannot produce.

## PRs

Each is its own branch from `origin/master`, cut after the one before has merged.

**PR 1: preparation, no behavior change.** Characterization tests C1-C16, C18; split of
`computeStyle` into collect and apply; test harness.
Files: `pkg/css/cascade.go`, tests.

**PR 2: transitions in the cascade, elements and pseudo-elements.** R1-R10, R14-R16. The animation
update runs once per recalc. All helpers above,
both walks, the synthetic-root probe and `recomputeTextDecorationInsets` go.
Files: `pkg/css/{cascade,transition,animation,style_cascade}.go`, `pkg/layout/engine.go`,
`pkg/layout/layout_tree_builder.go`, tests.
Elements and pseudo-elements go together because the pseudo-element path reads
`AfterChangeStyle()`, which only the removed walk fills. Splitting them would need a temporary
bridge.

**PR 3: CSS animations in the second apply.** R11-R13. High-priority interpolations before the
font, the rest after it; the base style no longer contains animations.
Files: `pkg/css/{animation,cascade,transition}.go`, tests.

Gate for each: the brief's sections in three parts, `css-text` and `css2` apart. For PR 1
the orchestrator asked for css-transitions, css-animations and the sections at risk from
`computeStyle` (at least css-cascade, css-variables, css-conditional).

### Files held by others

- **`pkg/css/{style,css_primitive_value,font_selector,font_builder}.go` (LOU-1389).** Nothing
  blocks. To delete from `style.go` in PR 2, once LOU-1389 has merged (ask the
  orchestrator first if another lane holds the file by then): the
  `afterChangeStyle` field (:168-175) and `AfterChangeStyle()` (:450-453). Comments to correct:
  :160-197, :264, :14174, :14519. Until then the field is merely unused.
- **`pkg/css/font_selector.go`:** not needed; given back for LOU-1389.
- **`pkg/text/*`:** nothing. **`font_builder.go`:** nothing foreseen.

## Other tickets

- **LOU-1387:** item 1 goes (R8). Item 2 goes with `recomputeLengths`.
- **LOU-1365:** "the update runs again on each re-resolve" goes in PR 2; "`em` does not read an
  animated font-size" in PR 3. Its "animated border widths are not floored" is already right in
  my probe (1→4px halfway gives 2px). "Child starts from the parent's animated value" is
  decided by B11 (R7). The rest is untouched.

## Risks

1. **Order of updates.** Today every update sees styles without transitions; afterwards each
   element sees its parent's animated style. A wrong port of B11 starts false transitions on
   descendants. C6, C16, R6, R7 and the existing inheritance tests guard this.
2. **R7 looks wrong by the specification** and comes only from reading Blink. If Chrome 159
   behaves differently, R7 changes, not the design.
3. **PR 3 changes the base style** of every animated element, which transitions compare. It is
   last so that a gate failure there cannot be confused with PR 2.
4. **State changes inside style resolution.** Any second resolve of an element must not run the
   update again. `resolveBaseStyle` changes no state, and C12 and R10 check it.
5. **Synthetic root order** affects every WPT test without `<html>` in the node tree. C13, C14
   and R2 cover it, then the gate.
6. **Hidden cost** of copying layers for `* { transition: all }`; the benchmark's second row.

## Findings before PR 1 (2026-12-24, both decided by the orchestrator)

1. **"The animation update runs once per recalc" changes values on its own, so it is in PR 2.**
   Measured with a prototype (`probe_step_test.go.txt`): container `width: var(--w)`, `--w`
   transitioning 100→300px, `@container (min-width: 150px) { #c { animation: k 1s linear } }`,
   `text-indent` 0→100px.

   | ms | 100 | 200 | 300 | 400 | 500 |
   |---|---|---|---|---|---|
   | today (right) | 0 | 0 | 0 | 10 | 20 |
   | first update only | 0 | 0 | 30 | 40 | 50 |

   Today the first update sees the container's after-change width; the second sees its real one.
   **How PR 2 keeps the values (C18):** elements are resolved in tree order, and `resolveStyle`
   finishes the container, transitions included, and stores that style in `styles` before any
   descendant is collected. The descendant's rule collector therefore reads the real width in its
   *first and only* collect, so `animation-name` is `k` only once the query matches, and the one
   update runs right after that base style. The after-change chain (`resolveBaseStyle`) runs no
   update, so it cannot start `k` early.
2. **C17 is wrong today, so it is RED test R16 in PR 2.** Only the 500 ms recalc is checked.
   By B10-B12 and B22 the after-change value is the parent's base, 10, and before-change is 10:
   no transition starts, the child shows 15. Today 10→15 starts and it shows 10.
   Later recalcs compare the child's finished style (15) with 10 and may start a transition toward
   the parent's base, so the result depends on how many recalcs ran. The test's comment says that,
   and that the value is derived from the source, not measured in Chrome. Also checked by the
   orchestrator: `animation_style_recalc` looks only at the element's own `ElementAnimations`, and
   `Element::PropagateInheritedProperties` (`dom/element.cc:5376` @ pin) gives up for a style with
   `Transitions()`.
   **PR 2 gate:** list every WPT flip that comes from this; ask the orchestrator before accepting
   one on a test Chrome passes.

## Decisions (orchestrator, 2026-12-24)

1. **Nested documents** stay without transitions. The orchestrator files the ticket.
2. **PR 3** stays in LOU-449.
3. **Test entry points** may change; all expected values stay. In "nil-CascadedProps" the tree and
   the assertions stay and only the nil field goes. The PR body must say so.
4. **R7** follows the source. The test's comment must say that the value is derived from the
   source and was not measured in Chrome.
5. **`style.go`** deletions: in PR 2, after LOU-1389 has merged.

## Notes for PR 2 from PR 1's simplify pass (2026-12-24)

- PR 1 has `collectDeclarations` / `collectedDeclarations.apply(parent, fontParent, transitions)`. The user
  agent's `!important` declarations are now cascaded in the collect phase, so `importantProps` is complete there.
- A copy for the second apply needs: the style, `layers.{cascade, transitions, substituted}`, `importantProps`
  (`applyCSSAnimations` adds physical keys to it). `origin`, `starts`, `deferred` and the collector are only read.
- Trap: `Style.Clone` does not copy `cascadePositions` / `cascadeSeq`; `resolveDirectionAwareProperties` reads them (C9).
- `calculateAnimationUpdate` and `recordDisplayedStyle` are still inside `apply`; move both to `resolveStyle`.
- Hold `collectedDeclarations` as a local in `resolveStyle`, never behind a stored pointer (3 heap objects per element).
- Pseudo-elements: the split goes just before `layers.resolveSubstitutedKeywords(originating)`, after the marker,
  selection and target-text cascades. Inherited values are copied in *before* the author rules there and are the
  `revert` baseline, so its collected state depends on the parent: collect again for another parent, or move inheritance.
- `recordVarDeclarations`, `substituted`, `resolveAnimatedSubstitutions` stay until PR 3 (animations still need them).
