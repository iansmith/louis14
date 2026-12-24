package layout

import (
	"slices"
	"strings"
	"unicode/utf8"

	xbidi "golang.org/x/text/unicode/bidi"
)

// textHasBidiControls returns true if the text contains any Unicode bidi
// formatting characters (LRE, RLE, LRO, RLO, PDF, LRI, RLI, FSI, PDI).
func textHasBidiControls(text string) bool {
	for _, r := range text {
		if isBidiControlChar(r) {
			return true
		}
	}
	return false
}

// resolveBidiParagraphs computes per-rune resolved bidi levels using a pure-Go
// implementation of UAX#9 (X1-X8, W1-W7, N1-N2, I1-I2, L1), replacing the Go
// bidi package's level resolution which has issues with neutral resolution.
//
// Per UAX#9 P1 the text is split into paragraphs at class-B separators (the \n
// a <br> emits) and each paragraph is resolved INDEPENDENTLY. baseLevelFn picks
// each paragraph's base embedding level from its content runes (the trailing
// separator excluded): a constant for an explicit CSS `direction`, or a
// first-strong P2/P3 detector for `unicode-bidi: plaintext`.
//
// This mirrors ICU ubidi_setPara, which Blink drives from
// BidiParagraph::SetParagraph (platform/text/bidi_paragraph.cc): it splits at
// paragraph separators internally and applies the chosen base level to every
// paragraph. Resolving the whole text as one context instead would let a
// neutral character at a paragraph boundary inherit strong-direction context
// across the separator — the LOU-313 bug, where the leading object-replacement
// neutral of a non-first RTL line resolved to an LTR embedding level.
//
// After this call, itemsData.RuneLevels holds per-rune resolved levels,
// itemsData.ParagraphLevels holds per-rune base levels, and each item's
// BidiLevel/ParagraphLevel is set from the level at its start offset, a
// float or out-of-flow item's from its neutral (below).
//
// A float or out-of-flow item takes no room in TextContent; it is resolved
// as a U+FFFC OBJECT REPLACEMENT CHARACTER (a neutral) at its offset and
// takes that character's level, as Blink's InlineNode::SegmentBidiRuns does
// (inline_node.cc:1361-1430 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b);
// RuneLevels stay per TextContent rune.
func resolveBidiParagraphs(itemsData *InlineItemsData, baseLevelFn func(content []rune) int) {
	text := itemsData.TextContent
	runeAtByte := runeIndexByByte(text)
	original := []rune(text)

	// The floats and out-of-flow items, each as a neutral before the rune
	// at its offset.
	type neutral struct {
		item *InlineItem
		at   int // index in the augmented runes
	}
	var neutrals []neutral
	runes := original
	next := 0
	for _, item := range itemsData.Items {
		if !isBidiNeutralObject(item) {
			continue
		}
		if len(neutrals) == 0 {
			runes = make([]rune, 0, len(original)+1)
		}
		at := runeAtByte[min(item.StartOffset, len(text))]
		runes = append(runes, original[next:at]...)
		next = at
		neutrals = append(neutrals, neutral{item, len(runes)})
		runes = append(runes, objectReplacementCharacter)
	}
	if len(neutrals) > 0 {
		runes = append(runes, original[next:]...)
	}

	if len(runes) == 0 {
		return
	}
	allLevels, paraLevels := resolveBidiRunes(runes, baseLevelFn)

	// Drop the neutrals from the per-rune levels.
	if len(neutrals) > 0 {
		textLevels := make([]int, 0, len(original))
		textParaLevels := make([]int, 0, len(original))
		n := 0
		for i := range runes {
			if n < len(neutrals) && neutrals[n].at == i {
				n++
				continue
			}
			textLevels = append(textLevels, allLevels[i])
			textParaLevels = append(textParaLevels, paraLevels[i])
		}
		itemsData.RuneLevels, itemsData.ParagraphLevels = textLevels, textParaLevels
	} else {
		itemsData.RuneLevels, itemsData.ParagraphLevels = allLevels, paraLevels
	}
	// What follows a last line feed is a paragraph of its own, without text.
	endLevel := paraLevels[len(paraLevels)-1]
	if strings.HasSuffix(text, "\n") {
		endLevel = baseLevelFn(nil)
	}
	assignItemBidiLevels(itemsData, runeAtByte, itemsData.RuneLevels, itemsData.ParagraphLevels, endLevel)
	for _, n := range neutrals {
		n.item.BidiLevel = allLevels[n.at]
		n.item.ParagraphLevel = paraLevels[n.at]
	}
}

// resolveBidiRunes resolves runes' per-rune levels and paragraph base
// levels, each paragraph independently (UAX#9 P1).
func resolveBidiRunes(runes []rune, baseLevelFn func(content []rune) int) (allLevels, paraLevels []int) {
	nRunes := len(runes)

	// Bidi class for each rune.
	allClasses := make([]xbidi.Class, nRunes)
	for i, r := range runes {
		props, _ := xbidi.LookupRune(r)
		allClasses[i] = props.Class()
	}

	allLevels = make([]int, nRunes)
	paraLevels = make([]int, nRunes)

	// Process each paragraph independently (UAX#9 P1). Paragraph boundaries are
	// at class-B characters; the separator is kept with the preceding paragraph.
	paraStart := 0
	for paraStart < nRunes {
		paraEnd := paraStart
		for paraEnd < nRunes && allClasses[paraEnd] != xbidi.B {
			paraEnd++
		}
		if paraEnd < nRunes {
			paraEnd++ // include the B character in this paragraph
		}

		// Base level for this paragraph, excluding the separator itself.
		contentEnd := paraEnd
		if contentEnd > paraStart && allClasses[contentEnd-1] == xbidi.B {
			contentEnd--
		}
		baseLevel := baseLevelFn(runes[paraStart:contentEnd])

		// Resolve this paragraph. computeEmbeddingLevels (X1-X8, X6 overrides)
		// mutates classes, so copy first. Then resolve weak/neutral types
		// (W1-W7, N1-N2) and implicit levels (I1-I2), then L1.
		paraRunes := runes[paraStart:paraEnd]
		paraClasses := make([]xbidi.Class, len(paraRunes))
		copy(paraClasses, allClasses[paraStart:paraEnd])

		embLevels := computeEmbeddingLevels(paraRunes, baseLevel, paraClasses)
		// X9: the boundary neutrals and the controls of embeddings and
		// overrides take no part in the rules after it.
		ignored := func(i int) bool { return isIgnoredByBidi(allClasses[paraStart+i]) }
		keptClasses := make([]xbidi.Class, 0, len(paraRunes))
		keptLevels := make([]int, 0, len(paraRunes))
		for i, class := range paraClasses {
			if !ignored(i) {
				keptClasses = append(keptClasses, class)
				keptLevels = append(keptLevels, embLevels[i])
			}
		}
		resolved := resolveAllLevels(keptClasses, keptLevels, baseLevel)
		levels := embLevels
		for i, k := 0, 0; i < len(levels); i++ {
			if !ignored(i) {
				levels[i] = resolved[k]
				k++
			}
		}
		applyL1(levels, paraRunes, baseLevel)
		// They get the level of the character after them, those at the end the
		// paragraph's from applyL1 (adjustWSLevels, third_party/icu/source/
		// common/ubidi.cpp:2288-2330 @
		// d3c612f4414600bd06a68db89944df130b5bc248).
		for i := len(levels) - 2; i >= 0; i-- {
			if ignored(i) {
				levels[i] = levels[i+1]
			}
		}

		copy(allLevels[paraStart:paraEnd], levels)
		for i := paraStart; i < paraEnd; i++ {
			paraLevels[i] = baseLevel
		}

		paraStart = paraEnd
	}
	return allLevels, paraLevels
}

// isIgnoredByBidi reports whether characters of a class are removed before the
// levels are resolved (UAX#9 X9; MASK_BN_EXPLICIT, which the runs of one level
// skip, third_party/icu/source/common/ubidi.cpp:2775-2777 @
// d3c612f4414600bd06a68db89944df130b5bc248).
func isIgnoredByBidi(class xbidi.Class) bool {
	switch class {
	case xbidi.BN, xbidi.LRE, xbidi.RLE, xbidi.LRO, xbidi.RLO, xbidi.PDF:
		return true
	}
	return false
}

// assignItemBidiLevels stamps each InlineItem's BidiLevel and ParagraphLevel
// from the resolved per-rune levels. Items past the end of TextContent take
// endLevel, the base level of the paragraph there.
func assignItemBidiLevels(itemsData *InlineItemsData, runeAtByte []int, levels, paraLevels []int, endLevel int) {
	text := itemsData.TextContent
	nRunes := len(levels)

	for _, item := range itemsData.Items {
		offset := item.StartOffset
		if offset >= len(text) {
			item.BidiLevel, item.ParagraphLevel = endLevel, endLevel
			continue
		}
		runeIdx := runeAtByte[offset]
		if runeIdx < nRunes {
			item.BidiLevel = levels[runeIdx]
			item.ParagraphLevel = paraLevels[runeIdx]
		}
	}
}

// ResolveBidiLevels resolves bidi levels for an explicit base direction (CSS
// `direction` / `dir`). Every paragraph uses the same base level — matching
// ICU ubidi_setPara with an explicit UBIDI_LTR/UBIDI_RTL para level.
//
// After this call, itemsData.RuneLevels is populated with per-rune resolved
// levels and each item's BidiLevel is set from the level at its start offset
// (a float or out-of-flow item's from its neutral, resolveBidiParagraphs).
func ResolveBidiLevels(itemsData *InlineItemsData, baseDir Direction) {
	resolveBidiParagraphs(itemsData, func([]rune) int { return baseDir.level() })
}

// ResolveBidiLevelsPlaintext resolves bidi levels for unicode-bidi: plaintext
// mode. Per CSS Writing Modes §2.2, each bidi paragraph (separated by forced
// breaks / paragraph separators) independently determines its base direction
// using UAX#9 rules P2/P3 (first strong character heuristic).
//
// This mirrors Blink's BidiParagraph which calls ICU's ubidi_setPara with
// UBIDI_DEFAULT_LTR per paragraph when in plaintext mode (InlineNode::
// SegmentBidiRuns passes a null base direction).
func ResolveBidiLevelsPlaintext(itemsData *InlineItemsData) {
	resolveBidiParagraphs(itemsData, func(content []rune) int {
		if len(content) > 0 && determineFSIDirection(content) == 1 {
			return 1
		}
		return 0
	})
}

// resolveAllLevels applies W1-W7, N1-N2, and I1-I2 to compute final per-rune
// levels. Per UAX#9 BD13, level runs connected by isolate initiator/PDI pairs
// are joined into isolating run sequences, and W/N rules are applied to each
// sequence as a unit. This is critical for correct neutral resolution when
// neutrals span across isolation boundaries.
func resolveAllLevels(classes []xbidi.Class, embLevels []int, paraLevel int) []int {
	n := len(classes)
	if n == 0 {
		return nil
	}

	// Work on a copy of classes so we can mutate during resolution.
	types := make([]xbidi.Class, n)
	copy(types, classes)

	// Step 1: Split into level runs (contiguous spans at the same embedding level).
	type levelRun struct {
		start, end int
		level      int
	}
	var runs []levelRun
	i := 0
	for i < n {
		lvl := embLevels[i]
		start := i
		for i < n && embLevels[i] == lvl {
			i++
		}
		runs = append(runs, levelRun{start, i, lvl})
	}

	// Step 2: Build isolating run sequences (BD13).
	// Each sequence is a list of run indices. Level runs connected by an
	// isolate initiator (last char) → matching PDI (first char of next run
	// at the same level) are joined.
	//
	// Track which runs have been assigned to a sequence.
	assigned := make([]bool, len(runs))
	// Map: position of isolate initiator → index of run starting with matching PDI.
	matchingPDIRun := make(map[int]int) // position → run index

	// Find matching PDI for each isolate initiator using a stack.
	var isoStack []int // stack of initiator positions
	for pos := 0; pos < n; pos++ {
		cls := classes[pos]
		if cls == xbidi.LRI || cls == xbidi.RLI || cls == xbidi.FSI {
			isoStack = append(isoStack, pos)
		} else if cls == xbidi.PDI && len(isoStack) > 0 {
			initPos := isoStack[len(isoStack)-1]
			isoStack = isoStack[:len(isoStack)-1]
			// Find which run starts with this PDI.
			for ri, r := range runs {
				if r.start == pos {
					matchingPDIRun[initPos] = ri
					break
				}
			}
		}
	}

	// Build sequences by following isolate chains.
	type isoRunSeq struct {
		runIndices []int
	}
	var sequences []isoRunSeq

	for ri, r := range runs {
		if assigned[ri] {
			continue
		}
		seq := isoRunSeq{runIndices: []int{ri}}
		assigned[ri] = true

		// Follow the chain: if the last char of the current run is an
		// isolate initiator with a matching PDI run at the same level,
		// extend the sequence.
		curRun := r
		for {
			lastPos := curRun.end - 1
			lastCls := classes[lastPos]
			if lastCls != xbidi.LRI && lastCls != xbidi.RLI && lastCls != xbidi.FSI {
				break
			}
			pdiRI, ok := matchingPDIRun[lastPos]
			if !ok || assigned[pdiRI] || runs[pdiRI].level != curRun.level {
				break
			}
			seq.runIndices = append(seq.runIndices, pdiRI)
			assigned[pdiRI] = true
			curRun = runs[pdiRI]
		}

		sequences = append(sequences, seq)
	}

	// Step 3: For each isolating run sequence, apply W and N rules.
	for _, seq := range sequences {
		// Collect indices of all characters in this sequence.
		var indices []int
		for _, ri := range seq.runIndices {
			r := runs[ri]
			for j := r.start; j < r.end; j++ {
				indices = append(indices, j)
			}
		}
		if len(indices) == 0 {
			continue
		}

		// Extract types for processing.
		seqTypes := make([]xbidi.Class, len(indices))
		for k, idx := range indices {
			seqTypes[k] = types[idx]
		}

		// Compute sos and eos for this sequence.
		firstRun := runs[seq.runIndices[0]]
		lastRun := runs[seq.runIndices[len(seq.runIndices)-1]]
		lvl := firstRun.level

		prevLevel := paraLevel
		if firstRun.start > 0 {
			prevLevel = embLevels[firstRun.start-1]
		}
		succLevel := paraLevel
		if lastRun.end < n {
			succLevel = embLevels[lastRun.end]
		}
		sos := typeForLvl(maxInt(prevLevel, lvl))
		eos := typeForLvl(maxInt(succLevel, lvl))

		// Apply W and N rules to the concatenated sequence.
		resolveWeakTypes(seqTypes, sos)
		resolveNeutralTypes(seqTypes, lvl, sos, eos)

		// Write resolved types back.
		for k, idx := range indices {
			types[idx] = seqTypes[k]
		}
	}

	// Step 4: Apply implicit levels (I1, I2).
	levels := make([]int, n)
	for j := range levels {
		emb := embLevels[j]
		t := types[j]
		if emb%2 == 0 { // even (LTR) embedding
			switch t {
			case xbidi.R:
				levels[j] = emb + 1
			case xbidi.AN, xbidi.EN:
				levels[j] = emb + 2
			default: // L
				levels[j] = emb
			}
		} else { // odd (RTL) embedding
			if t == xbidi.R {
				levels[j] = emb
			} else { // L, AN, EN
				levels[j] = emb + 1
			}
		}
	}

	return levels
}

// resolveWeakTypes applies UAX#9 rules W1-W7 to a run of characters.
func resolveWeakTypes(types []xbidi.Class, sos xbidi.Class) {
	n := len(types)

	// W1: NSM → type of preceding character (or sos).
	prev := sos
	for i, t := range types {
		if t == xbidi.NSM {
			types[i] = prev
		}
		prev = types[i]
	}

	// W2: EN → AN when preceded by AL.
	lastStrong := sos
	for i, t := range types {
		if t == xbidi.EN && lastStrong == xbidi.AL {
			types[i] = xbidi.AN
		}
		if t == xbidi.L || t == xbidi.R || t == xbidi.AL {
			lastStrong = t
		}
	}

	// W3: AL → R.
	for i, t := range types {
		if t == xbidi.AL {
			types[i] = xbidi.R
		}
	}

	// W4: ES between two ENs → EN; CS between matching number types → that type.
	for i := 1; i < n-1; i++ {
		t := types[i]
		prev := types[i-1]
		next := types[i+1]
		if t == xbidi.ES && prev == xbidi.EN && next == xbidi.EN {
			types[i] = xbidi.EN
		}
		if t == xbidi.CS {
			if prev == xbidi.EN && next == xbidi.EN {
				types[i] = xbidi.EN
			} else if prev == xbidi.AN && next == xbidi.AN {
				types[i] = xbidi.AN
			}
		}
	}

	// W5: ET adjacent to EN → EN.
	// First pass: propagate EN forward through ETs.
	for i := 0; i < n; i++ {
		if types[i] == xbidi.ET {
			// Check if preceded by EN
			if i > 0 && types[i-1] == xbidi.EN {
				types[i] = xbidi.EN
			}
		}
	}
	// Second pass: propagate EN backward through ETs.
	for i := n - 1; i >= 0; i-- {
		if types[i] == xbidi.ET {
			if i < n-1 && types[i+1] == xbidi.EN {
				types[i] = xbidi.EN
			}
		}
	}

	// W6: Remaining ES, ET, CS → ON.
	for i, t := range types {
		if t == xbidi.ES || t == xbidi.ET || t == xbidi.CS {
			types[i] = xbidi.ON
		}
	}

	// W7: EN → L when the last strong type (from sos) is L.
	lastStrong = sos
	for i, t := range types {
		if t == xbidi.EN && lastStrong == xbidi.L {
			types[i] = xbidi.L
		}
		if t == xbidi.L || t == xbidi.R {
			lastStrong = t
		}
	}
}

// resolveNeutralTypes applies UAX#9 rules N1-N2 to a run of characters.
func resolveNeutralTypes(types []xbidi.Class, level int, sos, eos xbidi.Class) {
	n := len(types)

	isNeutral := func(c xbidi.Class) bool {
		switch c {
		case xbidi.WS, xbidi.ON, xbidi.B, xbidi.S,
			xbidi.RLI, xbidi.LRI, xbidi.FSI, xbidi.PDI:
			return true
		}
		return false
	}

	// Treat EN and AN as R for purposes of N1/N2 surrounding context.
	strongDir := func(c xbidi.Class) xbidi.Class {
		if c == xbidi.EN || c == xbidi.AN {
			return xbidi.R
		}
		return c
	}

	embDir := typeForLvl(level)

	for i := 0; i < n; {
		if !isNeutral(types[i]) {
			i++
			continue
		}

		// Start of neutral run.
		start := i
		for i < n && isNeutral(types[i]) {
			i++
		}
		end := i

		// N1/N2: determine lead and trail strong types.
		var lead, trail xbidi.Class

		// Look backward for preceding strong type.
		lead = sos
		for j := start - 1; j >= 0; j-- {
			t := types[j]
			if t == xbidi.L || t == xbidi.R || t == xbidi.EN || t == xbidi.AN {
				lead = strongDir(t)
				break
			}
		}

		// Look forward for following strong type.
		trail = eos
		for j := end; j < n; j++ {
			t := types[j]
			if t == xbidi.L || t == xbidi.R || t == xbidi.EN || t == xbidi.AN {
				trail = strongDir(t)
				break
			}
		}

		var resolved xbidi.Class
		if lead == trail {
			// N1: same direction on both sides.
			resolved = lead
		} else {
			// N2: different directions → embedding direction.
			resolved = embDir
		}

		for j := start; j < end; j++ {
			types[j] = resolved
		}
	}
}

// typeForLvl returns L for even levels, R for odd levels.
func typeForLvl(level int) xbidi.Class {
	if level%2 == 0 {
		return xbidi.L
	}
	return xbidi.R
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// applyL1 implements UAX#9 Rule L1: reset embedding levels of trailing
// whitespace (WS, FSI, LRI, RLI, PDI) and segment/paragraph separators
// to the paragraph embedding level. This is critical for correct L2
// reordering — without it, trailing spaces in RTL context participate in
// L2 reversals, changing the visual order of preceding content.
func applyL1(levels []int, runes []rune, paraLevel int) {
	n := len(runes)

	isL1Whitespace := func(r rune) bool {
		props, _ := xbidi.LookupRune(r)
		cls := props.Class()
		switch cls {
		case xbidi.WS, xbidi.FSI, xbidi.LRI, xbidi.RLI, xbidi.PDI:
			return true
		}
		return isIgnoredByBidi(cls)
	}

	// L1 clauses 1-3: Reset levels for B, S types and preceding whitespace.
	for i := 0; i < n; i++ {
		props, _ := xbidi.LookupRune(runes[i])
		cls := props.Class()
		if cls == xbidi.B || cls == xbidi.S {
			levels[i] = paraLevel
			// Reset preceding whitespace.
			for j := i - 1; j >= 0; j-- {
				if isL1Whitespace(runes[j]) {
					levels[j] = paraLevel
				} else {
					break
				}
			}
		}
	}

	// L1 clause 4: Reset trailing whitespace at end of paragraph.
	for i := n - 1; i >= 0; i-- {
		if isL1Whitespace(runes[i]) {
			levels[i] = paraLevel
		} else {
			break
		}
	}
}

// computeEmbeddingLevels tracks explicit bidi control characters in the text
// to compute per-rune embedding levels per UAX#9 rules X1-X8, X5a-X5c, X6a.
// It also applies rule X6: when an override is active, non-control characters
// have their bidi class forced to L (for LRO) or R (for RLO).
// The classes array is modified in-place for overridden characters.
func computeEmbeddingLevels(runes []rune, baseLevel int, classes []xbidi.Class) []int {
	levels := make([]int, len(runes))

	const maxDepth = 125

	// Override status: 0 = neutral, 1 = LTR (force L), 2 = RTL (force R)
	type dirEntry struct {
		level    int
		override int // 0=neutral, 1=LTR, 2=RTL
		isolate  bool
	}

	stack := make([]dirEntry, 1, 64)
	stack[0] = dirEntry{level: baseLevel}

	for i, r := range runes {
		cur := stack[len(stack)-1]

		switch r {
		case '\u202A': // LRE — next even level, neutral override
			levels[i] = cur.level
			newLevel := (cur.level | 1) + 1
			if newLevel <= maxDepth && len(stack) < maxDepth+2 {
				stack = append(stack, dirEntry{level: newLevel, override: 0})
			}

		case '\u202B': // RLE — next odd level, neutral override
			levels[i] = cur.level
			newLevel := (cur.level + 1) | 1
			if newLevel <= maxDepth && len(stack) < maxDepth+2 {
				stack = append(stack, dirEntry{level: newLevel, override: 0})
			}

		case '\u202D': // LRO — next even level, LTR override
			levels[i] = cur.level
			newLevel := (cur.level | 1) + 1
			if newLevel <= maxDepth && len(stack) < maxDepth+2 {
				stack = append(stack, dirEntry{level: newLevel, override: 1})
			}

		case '\u202E': // RLO — next odd level, RTL override
			levels[i] = cur.level
			newLevel := (cur.level + 1) | 1
			if newLevel <= maxDepth && len(stack) < maxDepth+2 {
				stack = append(stack, dirEntry{level: newLevel, override: 2})
			}

		case '\u202C': // PDF — pop one non-isolate entry
			levels[i] = cur.level
			if len(stack) > 1 && !cur.isolate {
				stack = stack[:len(stack)-1]
			}

		case leftToRightIsolate: // LRI — next even level, isolate
			levels[i] = cur.level
			newLevel := (cur.level | 1) + 1
			if newLevel <= maxDepth && len(stack) < maxDepth+2 {
				stack = append(stack, dirEntry{level: newLevel, isolate: true})
			}

		case rightToLeftIsolate: // RLI — next odd level, isolate
			levels[i] = cur.level
			newLevel := (cur.level + 1) | 1
			if newLevel <= maxDepth && len(stack) < maxDepth+2 {
				stack = append(stack, dirEntry{level: newLevel, isolate: true})
			}

		case firstStrongIsolate:
			levels[i] = cur.level
			dir := determineFSIDirection(runes[i+1:])
			var newLevel int
			if dir == 1 {
				newLevel = (cur.level + 1) | 1
			} else {
				newLevel = (cur.level | 1) + 1
			}
			if newLevel <= maxDepth && len(stack) < maxDepth+2 {
				stack = append(stack, dirEntry{level: newLevel, isolate: true})
			}

		case popDirectionalIsolate:
			for len(stack) > 1 {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if top.isolate {
					break
				}
			}
			levels[i] = stack[len(stack)-1].level

		default:
			levels[i] = cur.level
			// X6: apply override if active.
			if cur.override == 1 {
				classes[i] = xbidi.L
			} else if cur.override == 2 {
				classes[i] = xbidi.R
			}
		}
	}

	return levels
}

// determineFSIDirection implements UAX#9 P2/P3 for FSI.
func determineFSIDirection(runes []rune) int {
	isolateDepth := 0
	for _, r := range runes {
		switch r {
		case leftToRightIsolate, rightToLeftIsolate, firstStrongIsolate:
			isolateDepth++
		case popDirectionalIsolate:
			if isolateDepth > 0 {
				isolateDepth--
			} else {
				return 0
			}
		default:
			if isolateDepth == 0 {
				props, _ := xbidi.LookupRune(r)
				cls := props.Class()
				if cls == xbidi.L {
					return 0
				}
				if cls == xbidi.R || cls == xbidi.AL {
					return 1
				}
			}
		}
	}
	return 0
}

// isBidiControlChar returns true for Unicode bidi formatting characters.
func isBidiControlChar(r rune) bool {
	return (r >= '\u202A' && r <= '\u202E') || // LRE, RLE, PDF, LRO, RLO
		(r >= leftToRightIsolate && r <= popDirectionalIsolate) // LRI, RLI, FSI, PDI
}

// StripBidiControls removes bidi control characters from TextContent,
// remaps all item byte offsets, and strips RuneLevels entries. The controls
// that belong to no item are recorded on the item before them.
func StripBidiControls(itemsData *InlineItemsData) {
	text := itemsData.TextContent
	if len(text) == 0 {
		return
	}

	hasBidiControls := false
	for _, r := range text {
		if isBidiControlChar(r) {
			hasBidiControls = true
			break
		}
	}
	if !hasBidiControls {
		return
	}

	offsetMap := make([]int, len(text)+1)
	var stripped strings.Builder
	stripped.Grow(len(text))
	var strippedLevels []int
	if itemsData.RuneLevels != nil {
		strippedLevels = make([]int, 0, len(itemsData.RuneLevels))
	}
	var strippedParaLevels []int
	if itemsData.ParagraphLevels != nil {
		strippedParaLevels = make([]int, 0, len(itemsData.ParagraphLevels))
	}
	newOff := 0
	runeIdx := 0

	for oldOff, r := range text {
		offsetMap[oldOff] = newOff
		if !isBidiControlChar(r) {
			stripped.WriteRune(r)
			newOff += utf8.RuneLen(r)
			if itemsData.RuneLevels != nil && runeIdx < len(itemsData.RuneLevels) {
				strippedLevels = append(strippedLevels, itemsData.RuneLevels[runeIdx])
			}
			if itemsData.ParagraphLevels != nil && runeIdx < len(itemsData.ParagraphLevels) {
				strippedParaLevels = append(strippedParaLevels, itemsData.ParagraphLevels[runeIdx])
			}
		}
		runeIdx++
	}
	offsetMap[len(text)] = newOff

	for i, item := range itemsData.Items {
		item.bidiControlAfter = itemsData.startOfItem(i+1) > item.EndOffset
	}
	setBidiControlLevels(itemsData)
	setBidiControlNext(itemsData)

	itemsData.TextContent = stripped.String()
	itemsData.RuneLevels = strippedLevels
	itemsData.ParagraphLevels = strippedParaLevels

	for _, item := range itemsData.Items {
		item.StartOffset = offsetMap[item.StartOffset]
		item.EndOffset = offsetMap[item.EndOffset]
	}
}

// startOfItem returns the offset item i starts at, the end of the text after the
// last one.
func (d *InlineItemsData) startOfItem(i int) int {
	if i < len(d.Items) {
		return d.Items[i].StartOffset
	}
	return len(d.TextContent)
}

// opensAnnotatedColumn reports whether item i opens a ruby column with
// ruby-text.
func (d *InlineItemsData) opensAnnotatedColumn(i int) bool {
	return i < len(d.Items) && d.Items[i].Type == InlineItemOpenRubyColumn && ParseRubyInInlineItems(d.Items, i).HasAnnotation()
}

// setBidiControlLevels sets bidiControlOnLine and bidiControlLevel on the
// items, whose offsets still count the controls. The control that opens a ruby
// column with an annotation is not on Blink's line, which has the column's base
// and annotation there; the one that closes it is, as both are of a column
// without an annotation (LogicalLineBuilder::PlaceRubyColumn and CreateLine,
// core/layout/inline/logical_line_builder.cc:550-635, :337-338 @ a9f50e52,
// :555-640, :342-343 @ feb46ee8).
func setBidiControlLevels(itemsData *InlineItemsData) {
	if itemsData.RuneLevels == nil {
		return
	}
	items := itemsData.Items
	runeAtByte := runeIndexByByte(itemsData.TextContent)
	// holder is the last item with a result on the line being built. A column
	// with an annotation has one result, of the item that opens it.
	var holder *InlineItem
	var columns []*InlineItem // the open columns, nil without an annotation
	for i, item := range items {
		switch item.Type {
		case InlineItemOpenRubyColumn:
			var column *InlineItem
			if itemsData.opensAnnotatedColumn(i) {
				column = item
			}
			columns = append(columns, column)
		case InlineItemRubyLinePlaceholder:
			// The base and the annotation are lines of their own.
			if n := len(columns); n > 0 && columns[n-1] != nil {
				holder = nil
			}
		case InlineItemCloseRubyColumn:
			if n := len(columns); n > 0 {
				if columns[n-1] != nil {
					holder = columns[n-1]
				}
				columns = columns[:n-1]
			}
		default:
			holder = item
		}
		first, end := runeAtByte[item.EndOffset], runeAtByte[itemsData.startOfItem(i+1)]
		if first < end && itemsData.opensAnnotatedColumn(i+1) {
			end--
		}
		if holder == nil || first >= end {
			continue
		}
		level := slices.Min(itemsData.RuneLevels[first:end])
		if holder.bidiControlOnLine {
			level = min(level, holder.bidiControlLevel)
		}
		holder.bidiControlOnLine, holder.bidiControlLevel = true, level
	}
}

// setBidiControlNext sets bidiControlNext on the items, whose offsets still
// count the controls.
func setBidiControlNext(itemsData *InlineItemsData) {
	items := itemsData.Items
	next, controlNext := len(itemsData.TextContent), false
	for i := len(items) - 1; i >= 0; i-- {
		item := items[i]
		if item.EndOffset < next {
			// The control before a ruby column, and the one after it, are part
			// of the column's own items in Blink (kOpenRubyColumn and
			// kCloseRubyColumn, core/layout/inline/inline_items_builder.cc:1624
			// and :1669 @ a9f50e52, :1620 and :1665 @ feb46ee8).
			start, end := item.EndOffset, next
			if item.Type == InlineItemCloseRubyColumn {
				_, size := utf8.DecodeRuneInString(itemsData.TextContent[start:])
				start += size
			}
			if i+1 < len(items) && items[i+1].Type == InlineItemOpenRubyColumn {
				_, size := utf8.DecodeLastRuneInString(itemsData.TextContent[:end])
				end -= size
			}
			controlNext = start < end
		}
		item.bidiControlNext = controlNext
		if item.StartOffset < item.EndOffset || item.Type == InlineItemOpenRubyColumn || item.Type == InlineItemCloseRubyColumn {
			controlNext = false
		}
		next = item.StartOffset
	}
}

// SplitItemsAtLevelBoundaries splits text items where bidi levels change.
func SplitItemsAtLevelBoundaries(itemsData *InlineItemsData) {
	if len(itemsData.RuneLevels) == 0 {
		return
	}

	text := itemsData.TextContent

	runeAtByte := runeIndexByByte(text)
	byteAtRune := byteOffsetByRune(text)

	var newItems []*InlineItem

	for _, item := range itemsData.Items {
		if item.Type != InlineItemText {
			// Non-text items other than floats and out-of-flow items (which
			// keep their neutral's level, resolveBidiParagraphs): update the
			// level from RuneLevels. Other than close tags, items at the end
			// of the text have no rune there and keep the level already
			// assigned by ResolveBidiLevels (the paragraph embedding level).
			if !isBidiNeutralObject(item) {
				rIdx := runeAtByte[item.StartOffset]
				if item.Type == InlineItemCloseTag && rIdx > 0 {
					// CloseTag: use the level of the rune BEFORE the offset
					// (the last rune of the content being closed). This ensures
					// the close tag stays with its content during L2 reordering,
					// as Blink gives trailing close tags the level of the
					// previous item (InlineItem::SetBidiLevel,
					// core/layout/inline/inline_item.cc:238-251 @
					// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, the same
					// lines @ feb46ee808abee961e9321277b70b55697d3f8ad).
					if rIdx-1 < len(itemsData.RuneLevels) {
						item.BidiLevel = itemsData.RuneLevels[rIdx-1]
					}
				} else if rIdx < len(itemsData.RuneLevels) {
					item.BidiLevel = itemsData.RuneLevels[rIdx]
				}
			}
			newItems = append(newItems, item)
			continue
		}

		startRune := runeAtByte[item.StartOffset]
		endRune := runeAtByte[item.EndOffset]

		if startRune >= endRune || startRune >= len(itemsData.RuneLevels) {
			item.BidiLevel = 0
			if startRune < len(itemsData.RuneLevels) {
				item.BidiLevel = itemsData.RuneLevels[startRune]
			}
			newItems = append(newItems, item)
			continue
		}

		currentLevel := itemsData.RuneLevels[startRune]
		runStart := startRune

		for r := startRune + 1; r < endRune && r < len(itemsData.RuneLevels); r++ {
			lvl := itemsData.RuneLevels[r]
			if lvl != currentLevel {
				newItems = append(newItems, splitTextItem(item, byteAtRune[runStart], byteAtRune[r], currentLevel))
				currentLevel = lvl
				runStart = r
			}
		}

		newItems = append(newItems, splitTextItem(item, byteAtRune[runStart], byteAtRune[endRune], currentLevel))
	}

	itemsData.Items = newItems
}

// splitTextItem returns a copy of the text item covering [start, end) at
// bidi level. Copying the whole struct carries every collection-time
// annotation (EnclosingPaintGroup, inAnonymousInline, ...) to the pieces;
// a bidi control or a collapsed text after the item comes after its last piece
// only.
func splitTextItem(item *InlineItem, start, end, level int) *InlineItem {
	piece := *item
	piece.StartOffset = start
	piece.EndOffset = end
	piece.BidiLevel = level
	piece.bidiControlAfter = item.bidiControlAfter && end == item.EndOffset
	piece.bidiControlOnLine = item.bidiControlOnLine && end == item.EndOffset
	piece.bidiControlNext = item.bidiControlNext && end == item.EndOffset
	piece.collapsedTextAfter = item.collapsedTextAfter && end == item.EndOffset
	return &piece
}

// isBidiTrailingSpace reports whether UAX#9 L1 resets c at the end of a line:
// bidi class WS (IsBidiTrailingSpace, core/layout/inline/line_breaker.cc:202-204
// @ a9f50e52, :203-205 @ feb46ee8).
func isBidiTrailingSpace(c rune) bool {
	props, _ := xbidi.LookupRune(c)
	return c == '\t' || props.Class() == xbidi.WS
}

// level is the bidi embedding level of text in direction d in a paragraph of
// that direction: DirectionFromLevel(d.level()) == d.
func (d Direction) level() int {
	if d == DirectionRTL {
		return 1
	}
	return 0
}

// opaqueBidiLevel marks the items of a line that are opaque to reordering
// (kOpaqueBidiLevel, core/layout/inline/logical_line_builder.cc:703
// @ a9f50e52, :708 @ feb46ee8).
const opaqueBidiLevel = 0xff

// isOpaqueToBidiReordering reports whether r is an inline box's tag, or a text
// without characters, which has no place on Blink's line
// (LogicalLineItem::IsOpaqueToBidiReordering, core/layout/inline/
// logical_line_item.h:181-195 @ a9f50e52; LogicalLineBuilder::
// HandleItemResults, logical_line_builder.cc:219-227 @ feb46ee8).
func (r *InlineItemResult) isOpaqueToBidiReordering() bool {
	return r.isInlineBoxTag() || r.isEmptyText()
}

// isInlineBoxTag reports whether r is the open or close tag of an inline box.
func (r *InlineItemResult) isInlineBoxTag() bool {
	return r.Item.Type == InlineItemOpenTag || r.Item.Type == InlineItemCloseTag
}

// isRTLInlineBox reports whether r is a tag of an inline box whose own direction
// is RTL.
func (r *InlineItemResult) isRTLInlineBox() bool {
	return r.isInlineBoxTag() && r.Item.Style != nil && inlineBoxWritingDirection(r.Item.Style, WritingModeHorizontalTB).IsRTL()
}

// isEmptyText reports whether r is a text without characters, or whose
// characters all collapsed.
func (r *InlineItemResult) isEmptyText() bool {
	return r.Item.Type == InlineItemText && r.TextEnd <= r.TextStart
}

// reorderRubyBases reorders the base lines of the line's ruby columns to visual
// order. Blink reorders their items with the line's, which they are items of
// (LogicalLineBuilder::PlaceRubyColumn, core/layout/inline/
// logical_line_builder.cc:550-635 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :555-640 @ feb46ee808abee961e9321277b70b55697d3f8ad). A base line with an
// inline box keeps its order: subLineEmitter reads a box as what is between its
// tags.
func (line *LineInfo) reorderRubyBases() {
	for i := range line.Results {
		column := line.Results[i].RubyColumn
		if column == nil {
			continue
		}
		base := column.BaseLine
		if slices.ContainsFunc(base.Results, func(r InlineItemResult) bool { return r.isInlineBoxTag() }) {
			exchangeRTLBoxEdges(base.Results)
		} else {
			ReorderLineVisual(base.Results, base.BaseDirection.level())
		}
		base.reorderRubyBases()
	}
}

// exchangeRTLBoxEdges gives the open tag of each inline box whose own direction
// is RTL, which starts the box on a line in logical order, the room of the
// box's line-left edge, and its close tag that of the line-right one
// (placeInlineBoxEdges).
func exchangeRTLBoxEdges(results []InlineItemResult) {
	var open []*InlineItemResult
	for i := range results {
		r := &results[i]
		switch r.Item.Type {
		case InlineItemOpenTag:
			open = append(open, r)
		case InlineItemCloseTag:
			n := len(open)
			if n == 0 {
				continue
			}
			tag := open[n-1]
			open = open[:n-1]
			if tag.isRTLInlineBox() {
				tag.InlineSize, r.InlineSize = r.InlineSize, tag.InlineSize
				tag.Margins.InlineStart, r.Margins.InlineEnd = r.Margins.InlineEnd, tag.Margins.InlineStart
			}
		}
	}
}

// ReorderLineVisual reorders a line's InlineItemResults from logical order
// to visual order using the UAX#9 L2 algorithm. paragraphLevel is the
// paragraph embedding level (0 for LTR, 1 for RTL).
//
// Following ICU's ubidi_reorderVisual, when the paragraph level is odd
// (RTL), minOdd is forced to 1 so that L2 reverses at the paragraph level
// even when all items have even embedding levels (e.g., LRO-overridden
// text in an RTL paragraph).
func ReorderLineVisual(results []InlineItemResult, paragraphLevel int) {
	if len(results) == 0 {
		return
	}

	// The bidi controls the builder wrote are items of the line too, without
	// room, and keep what is on either side of them apart
	// (LogicalLineBuilder::CreateLine, core/layout/inline/
	// logical_line_builder.cc:337-338 @ a9f50e52, :342-343 @ feb46ee8).
	const control = -1
	type reorderedItem struct{ result, level int }
	items := make([]reorderedItem, 0, len(results))
	for i := range results {
		r := &results[i]
		level := r.Item.BidiLevel
		switch {
		case r.isOpaqueToBidiReordering():
			level = opaqueBidiLevel
		case r.hasOnlyBidiTrailingSpaces:
			level = paragraphLevel
		}
		items = append(items, reorderedItem{i, level})
		if r.Item.bidiControlOnLine && (r.Item.Type != InlineItemText || r.TextEnd == r.Item.EndOffset) {
			items = append(items, reorderedItem{control, r.Item.bidiControlLevel})
		}
	}
	// Opaque items take the level of what comes next, and the paragraph's at
	// the end of the line (LogicalLineBuilder::BidiReorder, core/layout/inline/
	// logical_line_builder.cc:738-750 @ feb46ee8).
	maxLevel := 0
	minOdd := 256
	nextLevel := paragraphLevel
	for i := range slices.Backward(items) {
		if items[i].level == opaqueBidiLevel {
			items[i].level = nextLevel
		}
		nextLevel = items[i].level
		maxLevel = max(maxLevel, nextLevel)
		if nextLevel%2 == 1 {
			minOdd = min(minOdd, nextLevel)
		}
	}

	// ICU's approach: force minOdd to include the paragraph level.
	// This ensures RTL paragraphs get reversed even when all items
	// are at even levels (e.g., LRO override in RTL context).
	if paragraphLevel%2 == 1 && paragraphLevel < minOdd {
		minOdd = paragraphLevel
	}

	if maxLevel == 0 || minOdd == 256 {
		return
	}

	for lvl := maxLevel; lvl >= minOdd; lvl-- {
		for i := 0; i < len(items); {
			if items[i].level >= lvl {
				j := i + 1
				for j < len(items) && items[j].level >= lvl {
					j++
				}
				slices.Reverse(items[i:j])
				i = j
			} else {
				i++
			}
		}
	}
	logical := slices.Clone(results)
	place := 0
	for _, item := range items {
		if item.result != control {
			results[place] = logical[item.result]
			results[place].logicalIndex = item.result
			place++
		}
	}
}

// lineInlineBox is an inline box of a line: the logical places of its tags on
// the line, -1 for one that is on another line, and of its contents, [start,
// end).
type lineInlineBox struct {
	openTag, closeTag int
	start, end        int
}

// lineInlineBoxes returns the inline boxes of a line in the order they open:
// first the entering boxes still open from earlier lines, outermost first.
// order is the line's logicalOrder.
func lineInlineBoxes(results []InlineItemResult, order []int, entering int) []lineInlineBox {
	boxes := make([]lineInlineBox, entering)
	open := make([]int, entering)
	for i := range boxes {
		boxes[i] = lineInlineBox{openTag: -1, closeTag: -1, end: len(results)}
		open[i] = i
	}
	for li, i := range order {
		switch results[i].Item.Type {
		case InlineItemOpenTag:
			open = append(open, len(boxes))
			boxes = append(boxes, lineInlineBox{openTag: li, closeTag: -1, start: li + 1, end: len(results)})
		case InlineItemCloseTag:
			if n := len(open); n > 0 {
				box := &boxes[open[n-1]]
				box.closeTag, box.end = li, li
				open = open[:n-1]
			}
		}
	}
	return boxes
}

// placeInlineBoxEdges puts the tags of a line in visual order at the ends of
// their inline boxes: for a box whose own direction is LTR the open tag, which
// holds the box's line-left margin, border and padding, before the leftmost of
// the box's contents and the close tag after the rightmost, and the other way
// round for an RTL one. entering is the number of boxes open from earlier
// lines.
//
// Blink reorders no tags: it gives a box its line-left and line-right edges
// by the direction of the box's style, whatever the line's
// (InlineLayoutStateStack::AddBoxData, core/layout/inline/
// inline_box_state.cc:595-600 @ feb46ee8) and, where the reordering splits
// it, moves the line-right edge to its last fragment
// (BoxData::UpdateFragmentEdges, the same file :837-853 @ feb46ee8).
func placeInlineBoxEdges(results []InlineItemResult, entering int) {
	order := logicalOrder(results)
	if slices.IsSorted(order) && !slices.ContainsFunc(results, func(r InlineItemResult) bool { return r.isRTLInlineBox() }) {
		return
	}
	// before and after hold the tags that go around each place of the line;
	// content is false for a tag that is put elsewhere.
	before := make([][]int, len(results))
	after := make([][]int, len(results))
	content := make([]bool, len(results))
	for i := range results {
		content[i] = !results[i].isOpaqueToBidiReordering()
	}
	boxes := lineInlineBoxes(results, order, entering)
	for _, box := range slices.Backward(boxes) {
		left, right := box.openTag, box.closeTag
		if left < 0 && right < 0 {
			continue
		}
		if results[order[max(left, right)]].isRTLInlineBox() {
			left, right = right, left
		}
		first, last := len(results), -1
		for _, i := range order[box.start:box.end] {
			if content[i] {
				first, last = min(first, i), max(last, i)
			}
		}
		if last < 0 {
			// An empty box takes the place of its open tag. One without
			// edges is nothing to the boxes around it: Blink has no
			// placeholder for it on the line (InlineLayoutStateStack::
			// OnOpenTag, core/layout/inline/inline_box_state.cc:385-387
			// @ a9f50e52).
			first = order[max(box.openTag, 0)]
			if box.openTag < 0 {
				first = order[box.closeTag]
			}
			last = first
			hasEdge := func(tag int) bool { return tag >= 0 && results[order[tag]].InlineSize != 0 }
			content[first] = hasEdge(left) || hasEdge(right)
		}
		if left >= 0 {
			before[first] = append(before[first], order[left])
		}
		if right >= 0 {
			after[last] = append(after[last], order[right])
		}
	}
	placed := make([]InlineItemResult, 0, len(results))
	place := func(i int) {
		placed = append(placed, results[i])
	}
	for li, i := range order {
		results[i].logicalIndex = li
	}
	for i := range results {
		for _, tag := range slices.Backward(before[i]) {
			place(tag)
		}
		if !results[i].isInlineBoxTag() {
			place(i)
		}
		for _, tag := range after[i] {
			place(tag)
		}
	}
	if len(placed) == len(results) {
		copy(results, placed)
	}
}

// logicalOrder returns the indices of a line's item results in logical
// order: results[order[0]] is the line's first item. ReorderLineVisual
// records each result's logical place before it reorders a line; a line it
// left alone is already in logical order.
//
// no Blink analog: Blink places a line's items in logical order and reorders
// the placed items afterwards (LogicalLineBuilder::CreateLine's BidiReorder,
// core/layout/inline/logical_line_builder.cc:183-186 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 reorders the item
// results first, so the inline box state stack, which needs each box's open
// tag before its content and close tag, walks them through this.
func logicalOrder(results []InlineItemResult) []int {
	order := make([]int, len(results))
	seen := make([]bool, len(results))
	for i := range results {
		li := results[i].logicalIndex
		if li < 0 || li >= len(results) || seen[li] {
			// Not a reordered line.
			for j := range order {
				order[j] = j
			}
			return order
		}
		seen[li] = true
		order[li] = i
	}
	return order
}

// runeIndexByByte maps each byte offset of text (and len(text)) to the index
// of the rune starting there.
func runeIndexByByte(text string) []int {
	runeAtByte := make([]int, len(text)+1)
	ri := 0
	for bi := range text {
		runeAtByte[bi] = ri
		ri++
	}
	runeAtByte[len(text)] = ri
	return runeAtByte
}

// byteOffsetByRune maps each rune index of text, and its rune count, to the
// rune's byte offset (len(text) for the count): runeIndexByByte's inverse.
func byteOffsetByRune(text string) []int {
	byteAtRune := make([]int, 0, len(text)+1)
	for bi := range text {
		byteAtRune = append(byteAtRune, bi)
	}
	return append(byteAtRune, len(text))
}

// isBidiNeutralObject reports whether an item is a float or out-of-flow
// item, which takes no room in TextContent and is resolved for bidi as a
// U+FFFC neutral (resolveBidiParagraphs).
func isBidiNeutralObject(item *InlineItem) bool {
	return (item.Type == InlineItemFloat || item.Type == InlineItemOutOfFlow) && item.StartOffset == item.EndOffset
}
