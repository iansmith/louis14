package layout

import (
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"testing"
)

// TestMain compares the shape results of the items (InlineItemsData.shapeText)
// with what the line breaker measured, on every line that the tests of this
// package lay out and shapeTextDifference can compare: over a line, the widths
// of the text must have the same sum.
func TestMain(m *testing.M) {
	var agreement shapeTextAgreement
	lineBroken = func(bla *BlockLayoutAlgorithm, lb *LineBreaker, line *LineInfo) {
		bla.ensureItemsShaped(lb.itemsData)
		agreement.checkLine(lb, line)
	}
	code := m.Run()
	if len(agreement.differences) > 0 {
		fmt.Printf("FAIL: the shape results of the items and the line breaker differ on %d of %d lines:\n%s\n",
			len(agreement.differences), agreement.lines, strings.Join(agreement.differences, "\n"))
		code = max(code, 1)
	}
	os.Exit(code)
}

type shapeTextAgreement struct {
	mu          sync.Mutex
	lines       int
	differences []string
}

func (a *shapeTextAgreement) checkLine(lb *LineBreaker, line *LineInfo) {
	difference := shapeTextDifference(lb, line)
	a.mu.Lock()
	a.lines++
	if difference != "" {
		a.differences = append(a.differences, difference)
	}
	a.mu.Unlock()
	for i := range line.Results {
		if column := line.Results[i].RubyColumn; column != nil {
			a.checkLine(lb, column.BaseLine)
			for _, annotation := range column.AnnotationLines {
				a.checkLine(lb, annotation)
			}
		}
	}
}

// shapeTextDifference describes how the widths of the text of line differ, ""
// if they do not or are known to:
//
//   - Where a line starts or ends inside what HarfBuzz shapes as one, Blink
//     shapes the text at that edge again (ShapingLineBreaker) and the breaker
//     shapes the text of the line alone. The results of the items are of the
//     unbroken text. The breaker is right: Chrome 159 gives U+1038 a width of
//     its own on each line where every one is broken from the next, and none
//     to the later ones where they are on one line.
//   - The breaker shapes the items at a bidi level other than 0 each alone.
//     The items are right: in Chrome 159 Arabic letters join over a tag.
//   - The breaker has the text of the block also on a first line whose
//     text-transform makes another of it (LOU-1403).
//
// Not compared is text whose InlineSize is not of all of it: that of a line
// sized to min-content (InlineItemResult.keepsSize), and that which overflows
// and is not measured (noShapeResult).
func shapeTextDifference(lb *LineBreaker, line *LineInfo) string {
	data := lb.itemsData
	items := data
	if first := data.firstLineItems; lb.useFirstLineStyle && first != nil {
		if first.TextContent != data.TextContent {
			return ""
		}
		items = first
	}
	var ofItems, ofBreaker float64
	start, end := -1, -1
	for i := range line.Results {
		r := &line.Results[i]
		if r.Item.Type != InlineItemText || r.TextStart == r.TextEnd || r.keepsSize || r.noShapeResult {
			continue
		}
		result := items.Items[itemIndex(data.Items, r.Item)].TextShapeResult
		if result == nil {
			return fmt.Sprintf("%q: an item without a shape result", data.TextContent[r.TextStart:r.TextEnd])
		}
		result.EnsurePositionData()
		// Each edge of the text that is not inside the line has to be safe to
		// break at; so has each item that the breaker shapes alone.
		if start < 0 || r.Item.BidiLevel != 0 {
			if result.CachedNextSafeToBreakOffset(r.TextStart) != r.TextStart {
				return ""
			}
		}
		if start < 0 {
			start = r.TextStart
		}
		end = r.TextEnd
		ofItems += result.CachedWidth(r.TextStart, r.TextEnd).Float64()
		ofBreaker += measuredWithoutSpacing(lb, r)
	}
	if start < 0 || math.Abs(ofItems-ofBreaker) < 1e-6 || !safeToBreakAt(items, end) {
		return ""
	}
	return fmt.Sprintf("%q: %v wide by the items, %v by the breaker", data.TextContent[start:end], ofItems, ofBreaker)
}

// safeToBreakAt reports whether the text of data can be broken at offset
// without shaping it again.
func safeToBreakAt(data *InlineItemsData, offset int) bool {
	for _, item := range textItems(data) {
		if item.StartOffset <= offset && offset < item.EndOffset {
			return item.TextShapeResult.NextSafeToBreakOffset(offset) == offset
		}
	}
	return true
}

// measuredWithoutSpacing is the inline size lb gave r without the
// letter-spacing, the word-spacing and the hyphen in it, which the shape
// results of the items do not have.
func measuredWithoutSpacing(lb *LineBreaker, r *InlineItemResult) float64 {
	size := r.InlineSize - r.softHyphenSpacing - r.hyphen.advance() - lb.letterSpacingBeforeControl(r.Item, r.TextStart, r.TextEnd)
	if style := lb.measuringStyle(r.Item); style != nil {
		content := lb.itemsData.TextContent[r.TextStart:r.TextEnd]
		size -= style.GetWordSpacing() * float64(strings.Count(content, " "))
		size -= style.GetLetterSpacing() * float64(max(0, runeLen(shownText(content))-1))
	}
	return size
}
