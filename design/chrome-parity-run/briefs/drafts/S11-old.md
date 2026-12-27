# S11: font-variation-settings and MVAR metrics
Ticket LOU-1024 (check in Linear that it covers only the two tests below; if it is wider, the orchestrator names a child ticket in your task text). Branch and baseline: see your task text.
**Not before T1 (#717) has merged**: needs line_breaker.go, measure.go, render.go.

Files: `pkg/text/{fontcache,font_metrics,measure,css_font_selector,typeface,font_fallback_list,font}.go`, `pkg/layout/line_breaker.go` (`resolveFont` only), `pkg/render/{render,paint_layer}.go` (`openFont`, `fontOfLayer`, `usedFontUnderlineThickness`), tests. mazarin already has the API (S0, mazarin #131): no mazarin change expected; if one is needed, stop and report.

Tests (css-text-decor): `text-decoration-thickness-from-font-variable`, `text-underline-offset-variable`. Both use the UNDS / UNDO axes of `resources/UnderlineTest-VF.ttf`; the second reference uses axes too.

State of louis14 (master 2d737fa7): the css side is done (`Style.GetFontVariationSettings`, css/text_properties.go:53). Nothing in text, layout or render reads it. A font is identified by its path alone: `fontIDKey{path,size}` (measure.go), `fontCacheKey` (render.go), width caches (`measureCacheKey`, `Font.cacheKeyID`), `typefaceForPath`. `resolveFont` (line_breaker.go), `CSSFontSelector.CreateFont` and render.go's `fontOfLayer` each build the FontConfig from a style: extend it the way `WithFontSizeAdjust` / `WithLocale` do.
mazarin: `OpenFontRequest.Variations []FontVariation`, `VariableGlyphProvider`. render.go opens with `OpenTemporaryFont(family, variant, size)`, which takes no request: find how a temporary open passes variations.

Blink (a9f50e52, open the 159 copy too, cite both): `FontCustomPlatformData::GetFontPlatformData` font_custom_platform_data.cc:102 (wght, wdth, slnt from the selection request clamped to the face's range, then opsz, then the settings; the last setting wins; synthetic bold and italic go off when the axis covers them); `FontDescription::VariationSettings` in the cache key, font_description.cc:588-615; `SimpleFontData::PlatformInit` simple_font_data.cc:113-142 (hasUnderlinePosition / hasUnderlineThickness).
Decide from Blink whether wght/wdth/slnt/opsz belong in this PR: they are the same function. Porting them changes every variable face in the corpus, so measure that first, and if it is large report it as a second PR.
`ResolveUnderlinePosition` from-font is documented in style.go:13473 as falling back to auto; the second test needs the real underline position. Check text_decoration_info.go:219 against text_decoration_info.cc.

Watch for: each cache that keys on path; ascent, descent, x-height and cap-height read by `typeface` from raw tables (MVAR changes them too); font slots (`textshape.MaxFonts`) when settings animate; a font with no axes must keep its present identity and cache entries.
Gate: css-text-decor, css-fonts, css-text, css-values, css-pseudo, css-ruby, css-writing-modes.
