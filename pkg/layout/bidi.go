package layout

import (
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	textpkg "louis14/pkg/text"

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
// RuneLevels stay per TextContent rune. A text that without them has one
// direction, its base direction ltr, has no neutrals added and every level 0:
// SegmentBidiRuns disables bidi for it before it adds them
// (inline_node.cc:1355-1359 @ a9f50e52, 1345-1349 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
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
		runes = append(runes, textpkg.ObjectReplacementCharacter)
	}
	if len(neutrals) > 0 {
		runes = append(runes, original[next:]...)
		paras, direction := resolveExplicitLevels(original, bidiClasses(original), baseLevelFn)
		if direction != bidiMixed && paras[0].level == 0 {
			runes, neutrals = original, nil
		}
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
// levels, each paragraph independently (UAX#9 P1). In a text of one direction
// every character, trailing white space and bidi controls included, is at the
// first paragraph's level: ubidi_setPara's cases UBIDI_LTR and UBIDI_RTL
// resolve nothing more, L1 included (third_party/icu/source/common/ubidi.cpp:
// 2686-2693 @ d3c612f4414600bd06a68db89944df130b5bc248), and ICU reports that
// level for every character, as ICU 74's ubidi_getLogicalRun does.
func resolveBidiRunes(runes []rune, baseLevelFn func(content []rune) int) (allLevels, paraLevels []int) {
	allClasses := bidiClasses(runes)
	paras, direction := resolveExplicitLevels(runes, allClasses, baseLevelFn)

	paraLevels = make([]int, len(runes))
	for _, para := range paras {
		for i := para.start; i < para.limit; i++ {
			paraLevels[i] = para.level
		}
	}
	allLevels = make([]int, len(runes))
	if direction != bidiMixed {
		for i := range allLevels {
			allLevels[i] = paras[0].level
		}
		return allLevels, paraLevels
	}
	for _, para := range paras {
		paraStart, paraEnd, baseLevel := para.start, para.limit, para.level
		// Resolve this paragraph: weak and neutral types (W1-W7, N1-N2) and
		// implicit levels (I1-I2) from what X1-X8 gave, then L1.
		paraRunes := runes[paraStart:paraEnd]
		paraClasses, embLevels := para.classes, para.levels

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
	}
	return allLevels, paraLevels
}

// bidiClasses returns each rune's bidi class.
func bidiClasses(runes []rune) []xbidi.Class {
	classes := make([]xbidi.Class, len(runes))
	for i, r := range runes {
		props, _ := xbidi.LookupRune(r)
		classes[i] = props.Class()
	}
	return classes
}

// bidiDirection is ICU's UBiDiDirection.
type bidiDirection int

const (
	bidiLTR   bidiDirection = iota // UBIDI_LTR
	bidiRTL                        // UBIDI_RTL
	bidiMixed                      // UBIDI_MIXED
)

// dirPropFlags is ICU's Flags: a bit for each bidi class a text holds.
type dirPropFlags uint32

// dirPropFlag is ICU's DIRPROP_FLAG.
func dirPropFlag(class xbidi.Class) dirPropFlags { return 1 << class }

// dirPropFlagLR is ICU's DIRPROP_FLAG_LR, the strong class of a level.
func dirPropFlagLR(level int) dirPropFlags { return dirPropFlag(typeForLvl(level)) }

// dirPropFlagE is ICU's DIRPROP_FLAG_E, the embedding code of a level. Its
// DIRPROP_FLAG_O, the override code, is in the same masks.
func dirPropFlagE(level int) dirPropFlags {
	if level&1 == 1 {
		return dirPropFlag(xbidi.RLE)
	}
	return dirPropFlag(xbidi.LRE)
}

// ICU's masks over dirPropFlags (third_party/icu/source/common/ubidiimp.h:
// 78-112 @ d3c612f4414600bd06a68db89944df130b5bc248).
const (
	maskLTR dirPropFlags = 1<<xbidi.L | 1<<xbidi.EN | 1<<xbidi.AN |
		1<<xbidi.LRE | 1<<xbidi.LRO | 1<<xbidi.LRI
	maskRTL dirPropFlags = 1<<xbidi.R | 1<<xbidi.AL |
		1<<xbidi.RLE | 1<<xbidi.RLO | 1<<xbidi.RLI
	maskExplicit dirPropFlags = 1<<xbidi.LRE | 1<<xbidi.LRO |
		1<<xbidi.RLE | 1<<xbidi.RLO | 1<<xbidi.PDF
	maskISO dirPropFlags = 1<<xbidi.LRI | 1<<xbidi.RLI |
		1<<xbidi.FSI | 1<<xbidi.PDI
	maskPossibleN dirPropFlags = 1<<xbidi.ON | 1<<xbidi.CS | 1<<xbidi.ES |
		1<<xbidi.ET | 1<<xbidi.B | 1<<xbidi.S | 1<<xbidi.WS | 1<<xbidi.BN |
		maskExplicit | maskISO
	maskEmbedding = 1<<xbidi.NSM | maskPossibleN
)

// directionFromFlags mirrors ICU's (ubidi.cpp:1007-1018 @ d3c612f4). An
// Arabic number beside a character that may turn neutral counts as
// right-to-left, as that character may.
func directionFromFlags(flags dirPropFlags) bidiDirection {
	switch {
	case flags&maskRTL == 0 && (flags&dirPropFlag(xbidi.AN) == 0 || flags&maskPossibleN == 0):
		return bidiLTR
	case flags&maskLTR == 0:
		return bidiRTL
	}
	return bidiMixed
}

// bidiPara is a paragraph of a text, as ICU's Para: its runes from start to
// before limit and its base level, with what X1-X8 give its characters in a
// text of two directions.
type bidiPara struct {
	start, limit, level int
	classes             []xbidi.Class // after X6
	levels              []int         // after X1-X8
}

// resolveExplicitLevels splits runes into paragraphs at class-B characters,
// each kept with the paragraph it ends, and finds the direction of the whole
// text: first from the classes of its characters, as ICU's getDirProps does,
// and then, for a text with embeddings or isolates that looks mixed, from
// what X1-X8 leave of them, as resolveExplicitLevels does (ubidi.cpp:427-640,
// 1074-1330 @ d3c612f4).
func resolveExplicitLevels(runes []rune, classes []xbidi.Class, baseLevelFn func(content []rune) int) ([]bidiPara, bidiDirection) {
	var paras []bidiPara
	var flags dirPropFlags
	// An empty text is one empty paragraph.
	for start := 0; start < len(runes) || len(paras) == 0; {
		limit := start
		for limit < len(runes) && classes[limit] != xbidi.B {
			limit++
		}
		// The base level is that of the content, the separator excluded.
		para := bidiPara{start: start, level: baseLevelFn(runes[start:limit])}
		para.limit = min(limit+1, len(runes))
		paras = append(paras, para)

		flags |= dirPropFlagLR(para.level)
		for i := start; i < para.limit; i++ {
			flags |= dirPropFlag(classes[i])
			if runes[i] > 0xFFFF {
				// ICU reads UTF-16: the lead surrogate is a BN.
				flags |= dirPropFlag(xbidi.BN)
			}
			if classes[i] == xbidi.FSI {
				// getDirProps flags an undecided one still open at the
				// text's end, not one still open at a separator.
				dir := determineFirstStrongDirection(runes[i+1:para.limit], true)
				if dir == 1 {
					flags |= dirPropFlag(xbidi.RLI)
				} else if dir == 0 || para.limit == len(runes) {
					flags |= dirPropFlag(xbidi.LRI)
				}
			}
		}
		start = para.limit
	}

	direction := directionFromFlags(flags)
	if direction != bidiMixed {
		return paras, direction
	}
	var explicit dirPropFlags
	for k := range paras {
		para := &paras[k]
		para.classes = slices.Clone(classes[para.start:para.limit])
		levels, paraFlags := computeEmbeddingLevels(runes[para.start:para.limit], para.level, para.classes)
		para.levels = levels
		explicit |= paraFlags
	}
	if flags&(maskExplicit|maskISO) != 0 {
		if explicit&maskEmbedding != 0 {
			explicit |= dirPropFlagLR(paras[0].level)
		}
		direction = directionFromFlags(explicit)
	}
	return paras, direction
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
		if determineFirstStrongDirection(content, false) == 1 {
			return 1
		}
		return 0
	})
}

// isIsolateInitiator reports whether a class is LRI, RLI or FSI.
func isIsolateInitiator(class xbidi.Class) bool {
	return class == xbidi.LRI || class == xbidi.RLI || class == xbidi.FSI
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
		if isIsolateInitiator(cls) {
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
			if !isIsolateInitiator(classes[lastPos]) {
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
		// X10: an isolate initiator that ends its sequence has no PDI.
		succLevel := paraLevel
		if lastRun.end < n && !isIsolateInitiator(classes[lastRun.end-1]) {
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
//
// flags is what resolveExplicitLevels collects anew from the characters the
// rules leave: the codes of embeddings and overrides count as BN, an
// embedding or override only by the characters at its level, and an
// overridden character by the override's direction, but S, WS and ON by their
// own class (ubidi.cpp:1145-1322 and bracketProcessChar, :949-956, @
// d3c612f4).
func computeEmbeddingLevels(runes []rune, baseLevel int, classes []xbidi.Class) (levels []int, flags dirPropFlags) {
	levels = make([]int, len(runes))
	// The level of the last character or isolate code.
	previousLevel := baseLevel

	const maxDepth = 125

	// Override status: 0 = neutral, 1 = LTR (force L), 2 = RTL (force R)
	type dirEntry struct {
		level    int
		override int // 0=neutral, 1=LTR, 2=RTL
		isolate  bool
	}

	stack := make([]dirEntry, 1, 64)
	stack[0] = dirEntry{level: baseLevel}
	// The isolates on the stack.
	validIsolateCount := 0

	for i, r := range runes {
		cur := stack[len(stack)-1]
		if isIgnoredByBidi(classes[i]) {
			flags |= dirPropFlag(xbidi.BN)
		}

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

		// X5a, X5b, X5c: an isolate's initiator stays at the level before it.
		case leftToRightIsolate, rightToLeftIsolate, firstStrongIsolate:
			newLevel, class := (cur.level|1)+1, xbidi.LRI // next even level
			if r == rightToLeftIsolate || r == firstStrongIsolate && determineFirstStrongDirection(runes[i+1:], true) == 1 {
				newLevel, class = (cur.level+1)|1, xbidi.RLI // next odd level
			}
			levels[i] = cur.level
			flags |= dirPropFlag(xbidi.ON) | dirPropFlagLR(cur.level)
			previousLevel = cur.level
			if newLevel <= maxDepth && len(stack) < maxDepth+2 {
				flags |= dirPropFlag(class)
				stack = append(stack, dirEntry{level: newLevel, isolate: true})
				validIsolateCount++
			}

		// X6a: a PDI that matches no isolate pops nothing.
		case popDirectionalIsolate:
			if validIsolateCount > 0 {
				flags |= dirPropFlag(xbidi.PDI)
				for !stack[len(stack)-1].isolate {
					stack = stack[:len(stack)-1]
				}
				stack = stack[:len(stack)-1]
				validIsolateCount--
			}
			level := stack[len(stack)-1].level
			levels[i] = level
			flags |= dirPropFlag(xbidi.ON) | dirPropFlagLR(level)
			previousLevel = level

		default:
			levels[i] = cur.level
			class := classes[i]
			// X6: apply override if active.
			if cur.override == 1 {
				classes[i] = xbidi.L
			} else if cur.override == 2 {
				classes[i] = xbidi.R
			}
			if r > 0xFFFF {
				flags |= dirPropFlag(xbidi.BN)
			}
			if class != xbidi.B && class != xbidi.BN {
				if cur.level != previousLevel {
					flags |= dirPropFlagE(cur.level)
					previousLevel = cur.level
				}
				if class != xbidi.S && class != xbidi.WS && class != xbidi.ON {
					class = classes[i]
				}
			}
			flags |= dirPropFlag(class)
		}
	}

	return levels, flags
}

// determineFirstStrongDirection implements UAX#9 P2/P3: 1 for a first strong
// character that is right-to-left, 0 for a left-to-right one, -1 when runes
// end with neither. Characters inside isolates do not count.
//
// forFSI means the search is for a first-strong isolate, and runes starts
// with its content: the isolate's own PDI ends the search, with 0. A
// paragraph's search ignores a PDI that matches no isolate (getDirProps,
// third_party/icu/source/common/ubidi.cpp:553-567 @
// d3c612f4414600bd06a68db89944df130b5bc248).
func determineFirstStrongDirection(runes []rune, forFSI bool) int {
	isolateDepth := 0
	for _, r := range runes {
		switch r {
		case leftToRightIsolate, rightToLeftIsolate, firstStrongIsolate:
			isolateDepth++
		case popDirectionalIsolate:
			if isolateDepth > 0 {
				isolateDepth--
			} else if forFSI {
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
	return -1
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

	controls := &strippedBidiControls{text: text}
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

	for _, r := range text {
		if !isBidiControlChar(r) {
			stripped.WriteRune(r)
			newOff += utf8.RuneLen(r)
			if itemsData.RuneLevels != nil && runeIdx < len(itemsData.RuneLevels) {
				strippedLevels = append(strippedLevels, itemsData.RuneLevels[runeIdx])
			}
			if itemsData.ParagraphLevels != nil && runeIdx < len(itemsData.ParagraphLevels) {
				strippedParaLevels = append(strippedParaLevels, itemsData.ParagraphLevels[runeIdx])
			}
		} else {
			controls.offsets = append(controls.offsets, newOff)
		}
		runeIdx++
	}

	for i, item := range itemsData.Items {
		item.bidiControlAfter = itemsData.hasBidiControlAfter(i)
		if item.Type == InlineItemText {
			first, _ := utf8.DecodeRuneInString(strings.TrimLeft(text[item.StartOffset:item.EndOffset], " "))
			item.startsWithBidiControl = isBidiControlChar(first)
		}
	}
	setBidiControlLevels(itemsData)
	setBidiControlNext(itemsData)

	itemsData.TextContent = stripped.String()
	itemsData.strippedControls = controls
	itemsData.RuneLevels = strippedLevels
	itemsData.ParagraphLevels = strippedParaLevels

	for _, item := range itemsData.Items {
		item.StartOffset = controls.offsetWithoutControls(item.StartOffset)
		item.EndOffset = controls.offsetWithoutControls(item.EndOffset)
	}
}

// strippedBidiControls is what StripBidiControls removed from a text. No Blink
// analog: its text keeps the controls.
type strippedBidiControls struct {
	// text is the text with the controls.
	text string
	// offsets is where the controls were, in the text without them, in order.
	offsets []int
}

// bidiControlSize is the size of each of the bidi controls (isBidiControlChar).
const bidiControlSize = len(string(firstStrongIsolate))

// offsetWithControls returns the offset, in the text with the controls, of the
// character at offset in the text without them.
func (c *strippedBidiControls) offsetWithControls(offset int) int {
	return offset + sort.SearchInts(c.offsets, offset+1)*bidiControlSize
}

// offsetWithoutControls returns the offset, in the text without the controls,
// of the character at offset in the text with them, or of the next if that is a
// control.
func (c *strippedBidiControls) offsetWithoutControls(offset int) int {
	before := sort.Search(len(c.offsets), func(i int) bool { return c.offsets[i]+i*bidiControlSize >= offset })
	return offset - before*bidiControlSize
}

// hasBidiControlAfter reports whether the builder wrote a bidi control right
// after item i, before or after StripBidiControls took it out of the text.
func (d *InlineItemsData) hasBidiControlAfter(i int) bool {
	return d.Items[i].bidiControlAfter || d.startOfItem(i+1) > d.Items[i].EndOffset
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

// setBidiControlLevels sets bidiControlOnLine, bidiControlLevel and
// rubyLinePlaceholderLevel on the items, whose offsets and levels still count
// the controls. The control that opens a ruby column with an annotation is not
// on Blink's line, which has the column's base and annotation there; the one
// that closes it is, as both are of a column without an annotation
// (LogicalLineBuilder::PlaceRubyColumn and CreateLine, core/layout/inline/
// logical_line_builder.cc:550-635, :337-338 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :555-640, :342-343 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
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
			if idx := ParseRubyInInlineItems(items, i); idx.HasAnnotation() {
				column = item
				item.rubyLinePlaceholderLevel = items[idx.AnnotationStart].BidiLevel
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
	piece.startsWithBidiControl = item.startsWithBidiControl && start == item.StartOffset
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

// hasLineItem reports whether r makes the ruby annotation it is on not empty
// (isEmptyAnnotation). A text without characters does not, and a tag does by its
// edge, also one whose margin takes back its border and padding.
func (r *InlineItemResult) hasLineItem() bool {
	switch {
	case r.InlineSize != 0 || !r.isOpaqueToBidiReordering():
		return true
	case r.Item.Type == InlineItemOpenTag:
		return r.Margins.InlineStart != 0
	default:
		return r.Margins.InlineEnd != 0
	}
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

// hasOnlyBidiControls reports whether r is a text that is empty here, but has
// bidi control characters in Blink.
func (r *InlineItemResult) hasOnlyBidiControls() bool {
	return r.isEmptyText() && r.Item.startsWithBidiControl && r.TextStart == r.Item.StartOffset
}

// hasOnlyBidiControls is InlineItemResult.hasOnlyBidiControls for an item that
// the line breaker made no result for.
func (data *InlineItemsData) hasOnlyBidiControls(item *InlineItem) bool {
	return item.startsWithBidiControl && data.isCollapsedText(item)
}

// isCollapsedText reports whether item is a text of nothing but collapsible
// spaces, or without characters. There are several spaces where bidi control
// characters were between them.
func (data *InlineItemsData) isCollapsedText(item *InlineItem) bool {
	content := data.TextContent[item.StartOffset:item.EndOffset]
	return item.Type == InlineItemText && (content == "" || isCSSWhitespaceOnly(content) && !cssPreservesWhitespace(item.Style))
}

// isBeforeBidiControl reports whether bidi controls that the builder wrote come
// right after r on Blink's line.
func (r *InlineItemResult) isBeforeBidiControl() bool {
	return r.Item.bidiControlOnLine && (!r.Item.hasTextFragment() || r.TextEnd == r.Item.EndOffset)
}

// reorderRubyBases reorders the base lines of the line's ruby columns to visual
// order. Blink reorders their items with the line's, which they are items of
// (LogicalLineBuilder::PlaceRubyColumn, core/layout/inline/
// logical_line_builder.cc:550-635 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :555-640 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (line *LineInfo) reorderRubyBases() {
	for i := range line.Results {
		if column := line.Results[i].RubyColumn; column != nil {
			column.BaseLine.reorderRubyLine(line.Results[i].Item.rubyLinePlaceholderLevel)
		}
	}
}

// reorderRubyLine reorders a ruby base or annotation line, and the bases of the
// ruby columns in it, to visual order. Blink reorders an annotation as a line of
// its own (LogicalLineBuilder::PlaceRubyAnnotation calling CreateLine, core/
// layout/inline/logical_line_builder.cc:665-666, whose BidiReorder is :183-186 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :670-671 and :187-192 @
// feb46ee808abee961e9321277b70b55697d3f8ad). endLevel is the bidi level of what
// comes after the line's results: the placeholder that ends a base
// (rubyLinePlaceholderLevel), or the paragraph's after an annotation.
//
// Each box has its open tag at its line-left end and its close tag at its
// line-right one, whatever its direction: expandEmptyBoxLine finds an empty box
// by an open tag before its close tag.
func (line *LineInfo) reorderRubyLine(endLevel int) {
	exchangeRTLBoxEdges(line.Results)
	reorderLineVisual(line.Results, line.BaseDirection.level(), endLevel, true)
	line.reorderRubyBases()
}

// exchangeRTLBoxEdges gives the open tag of each inline box whose own direction
// is RTL, which starts the box on a line in logical order, the room of the
// box's line-left edge, and its close tag that of the line-right one.
func exchangeRTLBoxEdges(results []InlineItemResult) {
	for _, box := range lineInlineBoxes(results, identityOrder(len(results)), 0) {
		if box.closeTag < 0 || !results[box.openTag].isRTLInlineBox() {
			continue
		}
		open, end := &results[box.openTag], &results[box.closeTag]
		open.InlineSize, end.InlineSize = end.InlineSize, open.InlineSize
		open.Margins.InlineStart, end.Margins.InlineEnd = end.Margins.InlineEnd, open.Margins.InlineStart
	}
}

// ReorderLineVisual reorders a line's InlineItemResults from logical order
// to visual order using the UAX#9 L2 algorithm. paragraphLevel is the
// paragraph embedding level (0 for LTR, 1 for RTL).
//
// The open tag of an inline box whose own direction is LTR, which holds the
// box's line-left margin, border and padding, goes to the line-left end of the
// box and the close tag to the line-right one, and the other way round for an
// RTL box, whatever the direction of the line (InlineLayoutStateStack::
// AddBoxData, core/layout/inline/inline_box_state.cc:595-600 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func ReorderLineVisual(results []InlineItemResult, paragraphLevel int) {
	reorderLineVisual(results, paragraphLevel, paragraphLevel, false)
}

// reorderLineVisual is ReorderLineVisual with endLevel, the bidi level of what
// follows the results, and openIsLeft: then the open tag is at the line-left end
// of an RTL box too.
//
// It reorders the items Blink has on the line (bidiLineItems), and then puts the
// tags and the texts without characters around them.
func reorderLineVisual(results []InlineItemResult, paragraphLevel, endLevel int, openIsLeft bool) {
	openIsRight := func(tag *InlineItemResult) bool { return !openIsLeft && tag.isRTLInlineBox() }
	if len(results) < 2 || paragraphLevel%2 == 0 && endLevel%2 == 0 && !slices.ContainsFunc(results, func(r InlineItemResult) bool {
		return r.Item.BidiLevel%2 == 1 && !r.isOpaqueToBidiReordering() || r.Item.bidiControlOnLine && r.Item.bidiControlLevel%2 == 1 || openIsRight(&r)
	}) {
		return
	}
	entering := enteringBoxesClosed(results)
	items, itemsBefore := bidiLineItems(results, entering, paragraphLevel, endLevel)
	if len(items) == 0 {
		return
	}
	// places is where each item goes, and at the results at each place from left
	// to right.
	places := visualPlaces(items)
	at := make([][]int, len(items))
	for i, item := range items {
		if item.result != noLineResult {
			at[places[i]] = []int{item.result}
		}
	}
	for i := range results {
		if results[i].isEmptyText() {
			place := places[max(itemsBefore[i]-1, 0)]
			at[place] = append(at[place], i)
		}
	}
	// Inner boxes come first, so that the tags of the outer ones go around theirs.
	for k, box := range slices.Backward(lineInlineBoxes(results, identityOrder(len(results)), entering)) {
		// The items of the box are its placeholder and those of its contents.
		// Its edges are at the ends of its first and its last fragment
		// (BoxData::UpdateFragmentEdges, core/layout/inline/
		// inline_box_state.cc:837-853 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		start := k
		if box.openTag >= 0 {
			start = itemsBefore[box.openTag]
		}
		boxPlaces := places[start:itemsBefore[box.end]]
		first, last := slices.Min(boxPlaces), slices.Max(boxPlaces)
		left, right := box.openTag, box.closeTag
		if openIsRight(&results[max(left, right)]) {
			left, right = right, left
		}
		if left >= 0 {
			at[first] = slices.Insert(at[first], 0, left)
		}
		if right >= 0 {
			at[last] = append(at[last], right)
		}
	}
	logical := slices.Clone(results)
	for next, i := range slices.Concat(at...) {
		results[next] = logical[i]
		results[next].logicalIndex = i
	}
}

// bidiLineItem is an item of a line as Blink reorders it: the index of its
// result and its bidi level.
type bidiLineItem struct{ result, level int }

// noLineResult is the result of a placeholder or a bidi control.
const noLineResult = -1

// bidiLineItems returns the items Blink has on a line, in logical order: the
// placeholders of the inline boxes, the bidi controls the builder wrote, which
// have no room but keep what is on either side of them apart, and what is in the
// boxes, but no close tag and no text without characters
// (LogicalLineBuilder::HandleItemResults, core/layout/inline/
// logical_line_builder.cc:210-354 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// InlineLayoutStateStack::OnOpenTag, inline_box_state.cc:375-389 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The placeholders of the entering
// boxes, which are open from earlier lines, come first (InlineLayoutStateStack::
// OnBeginPlaceItems, the same file :311-319). Blink has none for a box it gives no
// fragment. Such a box is not empty, so its placeholder is always next to its
// contents and changes nothing.
//
// itemsBefore is how many of the items are before each result, and before the
// end of the line.
func bidiLineItems(results []InlineItemResult, entering, paragraphLevel, endLevel int) (items []bidiLineItem, itemsBefore []int) {
	items = make([]bidiLineItem, 0, entering+len(results))
	add := func(result, level int) { items = append(items, bidiLineItem{result, level}) }
	for range entering {
		add(noLineResult, opaqueBidiLevel)
	}
	itemsBefore = make([]int, len(results)+1)
	for i := range results {
		r := &results[i]
		itemsBefore[i] = len(items)
		switch {
		case r.isEmptyText() || r.Item.Type == InlineItemCloseTag:
		case r.Item.Type == InlineItemOpenTag:
			add(noLineResult, opaqueBidiLevel)
		case r.hasOnlyBidiTrailingSpaces:
			add(i, paragraphLevel)
		default:
			add(i, r.Item.BidiLevel)
		}
		if r.isBeforeBidiControl() {
			add(noLineResult, r.Item.bidiControlLevel)
		}
	}
	itemsBefore[len(results)] = len(items)
	// Opaque items take the level of what comes next, endLevel after the last
	// (LogicalLineBuilder::BidiReorder, core/layout/inline/
	// logical_line_builder.cc:738-750 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	nextLevel := endLevel
	for i := range slices.Backward(items) {
		if items[i].level == opaqueBidiLevel {
			items[i].level = nextLevel
		}
		nextLevel = items[i].level
	}
	return items, itemsBefore
}

// visualPlaces returns the place of each item of a line in visual order
// (BidiParagraph::IndicesInVisualOrder).
func visualPlaces(items []bidiLineItem) []int {
	levels := make([]int, len(items))
	for i, item := range items {
		levels[i] = item.level
	}
	places := make([]int, len(items))
	next := 0
	for _, run := range visualBidiRuns(levels) {
		for i := run.start; i < run.end; i++ {
			places[i] = next + i - run.start
			if run.level%2 == 1 {
				places[i] = next + run.end - 1 - i
			}
		}
		next += run.end - run.start
	}
	return places
}

// identityOrder returns the indices below n in order.
func identityOrder(n int) []int {
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	return order
}

// enteringBoxesClosed returns how many of the inline boxes open from earlier
// lines end on a line in logical order.
func enteringBoxesClosed(results []InlineItemResult) int {
	closed, open := 0, 0
	for i := range results {
		switch results[i].Item.Type {
		case InlineItemOpenTag:
			open++
		case InlineItemCloseTag:
			open--
			closed = max(closed, -open)
		}
	}
	return closed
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

// inlineBoxRun is a contiguous stretch of a line in visual order that is in one
// inline box: one of the box's fragments.
type inlineBoxRun struct {
	// place is the index of the run's leftmost result.
	place int
	// hasOpenTag and hasCloseTag report whether the run has the edge of the
	// box that its open and its close tag stand for.
	hasOpenTag, hasCloseTag bool
	// left and right are the line-left and line-right sides of the run's
	// border box.
	left, right float64
}

// visualRuns returns the runs of the box from left to right: more than one where
// the bidi reordering split it (InlineLayoutStateStack::
// UpdateBoxDataFragmentRange and BoxData::UpdateFragmentEdges, core/layout/
// inline/inline_box_state.cc:736-792, :837-853 @
// feb46ee808abee961e9321277b70b55697d3f8ad). order is the line's logicalOrder,
// and positions[i] is where results[i] starts and the result before it ends.
// openIsLeft tells whether the box's open tag is at its line-left end
// (reorderLineVisual). A text without characters is no item of the line: it
// neither makes a run nor ends one.
func (box lineInlineBox) visualRuns(results []InlineItemResult, order []int, positions []float64, openIsLeft bool) []inlineBoxRun {
	places := slices.Clone(order[max(box.openTag, 0):min(box.end+1, len(order))])
	places = slices.DeleteFunc(places, func(i int) bool { return results[i].isEmptyText() })
	slices.Sort(places)
	isItem := func(r InlineItemResult) bool { return !r.isEmptyText() }
	var runs []inlineBoxRun
	for len(places) > 0 {
		n := 1
		for n < len(places) && !slices.ContainsFunc(results[places[n-1]+1:places[n]], isItem) {
			n++
		}
		first, last := places[0], places[n-1]
		places = places[n:]
		openEnd, closeEnd := first, last
		if !openIsLeft {
			openEnd, closeEnd = last, first
		}
		run := inlineBoxRun{
			place:       first,
			hasOpenTag:  box.openTag >= 0 && order[box.openTag] == openEnd,
			hasCloseTag: box.closeTag >= 0 && order[box.closeTag] == closeEnd,
			left:        positions[first],
			right:       positions[last+1],
		}
		var leftMargin, rightMargin float64
		if run.hasOpenTag {
			leftMargin = results[openEnd].Margins.InlineStart
		}
		if run.hasCloseTag {
			rightMargin = results[closeEnd].Margins.InlineEnd
		}
		if !openIsLeft {
			leftMargin, rightMargin = rightMargin, leftMargin
		}
		run.left += leftMargin
		run.right -= rightMargin
		runs = append(runs, run)
	}
	return runs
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
	if len(results) > 1 && results[0].logicalIndex == results[1].logicalIndex {
		return identityOrder(len(results))
	}
	order := make([]int, len(results))
	seen := make([]bool, len(results))
	for i := range results {
		li := results[i].logicalIndex
		if li < 0 || li >= len(results) || seen[li] {
			// Not a reordered line.
			return identityOrder(len(results))
		}
		seen[li] = true
		order[li] = i
	}
	return order
}

// firstResultInText returns the result of the first item of a ruby base or
// annotation line in the order of its text, wherever the reordering took it, or
// nil for a line without results. The placeholders of ruby-align are no items of
// the text. On a line that was not reordered every logicalIndex is 0, and the
// first result is the first in the text.
func (line *LineInfo) firstResultInText() *InlineItemResult {
	for i := range line.Results {
		if r := &line.Results[i]; r.logicalIndex == 0 && r.Item.Type != InlineItemRubyLinePlaceholder {
			return r
		}
	}
	return nil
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
