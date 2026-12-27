package layout

import (
	"math"
	"slices"

	"louis14/pkg/geometry/layoutunit"
)

// scoreLineBreaker finds the places to break the lines of a paragraph at that
// make them most alike: it breaks the lines greedily, scores every place a line
// may end at by the space that lines ending there leave, and takes the places
// of the best score. Mirrors Blink's ScoreLineBreaker
// (core/layout/inline/score_line_breaker.{h,cc}; the citations below are of
// score_line_breaker.cc @ feb46ee808abee961e9321277b70b55697d3f8ad) for
// text-wrap-style: balance.
//
// Not ported: is_balanced_ off (:145-149, :358-362), which is text-wrap-style:
// pretty.
type scoreLineBreaker struct {
	// lb is the breaker of the paragraph's lines, at their start. It is not
	// moved.
	lb         *LineBreaker
	lineWidths lineWidths
	// linesUntilClamp is as in paragraphLineBreaker.
	linesUntilClamp int
}

// lineBreakScore is the best way to end a line at a candidate: lines is the
// number of lines up to it, and previous the candidate the last of them starts
// at. Mirrors LineBreakScore (score_line_breaker.h:80-84 @ feb46ee8).
type lineBreakScore struct {
	score    float32
	previous int
	lines    int
}

// lineScorer is what a line is scored by (the parameters of ScoreLineBreaker::
// SetupParameters and ComputeLineWidths, :275-307).
type lineScorer struct {
	lineWidths      lineWidths
	firstLineIndent layoutunit.LayoutUnit
	hyphenPenalty   float32
	linePenalty     float32
}

// scoreOverfull is the score of a line that does not fit, and scoreInfinity is
// above every score (kScoreOverfull and kScoreInfinity, score_line_breaker.h:
// 108-109 @ feb46ee8).
const (
	scoreOverfull = float32(1e12)
	scoreInfinity = float32(math.MaxFloat32)
)

// balanceBreakPoints returns where the lines of the paragraph end, or none if
// they can not be scored (BalanceBreakPoints and OptimalBreakPoints, :59-174).
// areGreedy is whether they are those of greedyBreakPoints.
func (s scoreLineBreaker) balanceBreakPoints() (points []lineBreakPoint, areGreedy bool) {
	lb := s.lb.probe()
	lb.isScoring = true
	var width float64
	lb.floatContext = &inlineFloatContext{
		// The line widths are without the room that the floats take.
		shouldPush:  func(*InlineItem, float64) bool { return false },
		position:    func(*InlineItem) (*ExclusionSpace, bool) { return lb.space.ExclusionSpace, true },
		rewind:      func(*ExclusionSpace, *InlineItem) {},
		available:   func() float64 { return width - lb.appliedTextIndent },
		floatOffset: func() float64 { return 0 },
	}
	var lines []brokenLine
	for {
		width = s.lineWidths.at(len(lines)).Float64()
		// A line after one of only floats is past the first line for the breaker
		// that broke both (PrepareNextLine, inline/line_breaker.cc:836-839 @ feb46ee8).
		lb.setLineOpportunity(width, len(lines) == 0)
		line := brokenLine{width: width, textIndent: lb.appliedTextIndent}
		if !lb.NextLine(&line.LineInfo) {
			break
		}
		line.next = InlineItemTextIndex{lb.currentItemIndex, lb.currentTextOffset}
		lines = append(lines, line)
		if lb.disableScoreLineBreak {
			return s.greedyBreakPoints(lines), true
		}
		if line.IsLastLine || line.HasForcedBreak || len(lines) == s.linesUntilClamp {
			break
		}
		if len(lines) == maxLinesForBalance {
			return s.greedyBreakPoints(lines), true
		}
	}
	if len(lines) > 1 {
		points = s.optimize(lb, lines)
	}
	if points == nil {
		return s.greedyBreakPoints(lines), true
	}
	return points, false
}

// brokenLine is a line that was broken greedily, with the inline size it was
// broken for, the text-indent on it and where the next one starts.
type brokenLine struct {
	LineInfo
	width, textIndent float64
	next              InlineItemTextIndex
}

// breakPoint returns the point that breaks the line again as it is.
func (l *brokenLine) breakPoint() lineBreakPoint {
	point := lineBreakPoint{offset: l.next, end: l.next, isGreedy: true, greedyWidth: l.width, overflows: l.HasOverflow}
	for _, r := range slices.Backward(l.Results) {
		if isNonVisibleInlineItem(r.Item) {
			continue
		}
		if r.Item.Type == InlineItemText {
			point.end = InlineItemTextIndex{r.ItemIndex, r.TextEnd}
			point.hyphenated = r.hyphen.added
		}
		break
	}
	return point
}

// greedyBreakPoints returns the ends of the greedy lines that are used although
// they are not scored, up to and including one that overflows. Blink keeps them
// (ScoreLineBreakContext::GetLineInfoList), and they need not be those of the
// layout where their widths are estimates.
func (s scoreLineBreaker) greedyBreakPoints(lines []brokenLine) (points []lineBreakPoint) {
	for i := range lines {
		points = append(points, lines[i].breakPoint())
		if lines[i].HasOverflow {
			break
		}
	}
	return points
}

// optimize returns the ends of the best lines, as many as the greedy lines that
// lb broke, or none (Optimize, :176-243).
func (s scoreLineBreaker) optimize(lb *LineBreaker, lines []brokenLine) []lineBreakPoint {
	scorer := s.newLineScorer(lines[0].textIndent)
	context := newLineBreakCandidateContext(lb, &lines[0].LineInfo, scorer.hyphenPenalty)
	for i := range lines {
		if !context.appendLine(lb, &lines[i].LineInfo, lines[i].next.TextOffset) {
			return nil
		}
	}
	candidates := context.candidates
	// "Optimization not needed if one or no break opportunities in the
	// paragraph", besides the sentinels and the end of the paragraph (:189-198).
	const minCandidates = 3
	if len(candidates) < minCandidates+2 {
		return nil
	}
	penalizeOrphans(candidates)
	points := computeBreakPoints(candidates, scorer.computeScores(candidates))
	if len(points) != len(lines) {
		return nil // "Fallback to greedy", :225-233.
	}
	// The greedy lines up to the first other one are kept (:158-166).
	data := lb.itemsData
	for i := range points {
		if data.placeInBlinkItems(points[i].offset) != data.placeInBlinkItems(lines[i].next) {
			break
		}
		points[i] = lines[i].breakPoint()
	}
	return points
}

// newLineScorer returns the parameters for the paragraph, "the same heuristic
// parameters as Minikin's computePenalties()" (SetupParameters, :285-307). An
// effective zoom is always 1 here.
func (s scoreLineBreaker) newLineScorer(firstLineIndent float64) lineScorer {
	style := s.lb.itemsData.ContainerStyle
	widthTimesFontSize := float32(max(s.lineWidths.defaultWidth.Float64(), 0)) * float32(style.GetUsedFontSize())
	scorer := lineScorer{lineWidths: s.lineWidths, firstLineIndent: layoutunit.FromFloat64Round(firstLineIndent)}
	if textAlign, _ := style.Get("text-align"); textAlign == "justify" {
		// "Make hyphenation more aggressive and no line penalty."
		scorer.hyphenPenalty = widthTimesFontSize / 2
	} else {
		scorer.hyphenPenalty = widthTimesFontSize * 2
		scorer.linePenalty = scorer.hyphenPenalty * 2
	}
	return scorer
}

// penalizeOrphans adds a penalty for a last line of one word, however many
// parts it can be hyphenated in (:200-212).
func penalizeOrphans(candidates []lineBreakCandidate) {
	const orphansPenalty = 10000
	for i := len(candidates) - 2; i > 0; i-- {
		candidates[i].penalty += orphansPenalty
		if !candidates[i].hyphenated {
			break
		}
	}
}

// availableWidthToFit is the width of the line at index, and what the last
// place it can end at may be past it (AvailableWidth, :267-273;
// AvailableWidthToFit, score_line_breaker.h:90-92 @ feb46ee8).
func (s *lineScorer) availableWidthToFit(index int) float32 {
	width := s.lineWidths.at(index)
	if index == 0 {
		width = width.Sub(s.firstLineIndent)
	}
	return float32(max(width.Float64(), 0) + layoutunit.Epsilon)
}

// computeScores returns the best score of the lines up to each of the
// candidates (ComputeScores, :309-386).
func (s *lineScorer) computeScores(candidates []lineBreakCandidate) []lineBreakScore {
	scores := make([]lineBreakScore, 1, len(candidates))
	active := 0 // The first candidate that a line up to end can start at.
	for end := 1; end < len(candidates); end++ {
		best := lineBreakScore{score: scoreInfinity}
		lineIndex := scores[active].lines
		available := s.availableWidthToFit(lineIndex)
		// bestHope is the least a line of this width can score that starts
		// after the ones seen.
		bestHope := float32(0)
		for start := active; start < end; start++ {
			if index := scores[start].lines; index != lineIndex {
				lineIndex = index
				if width := s.availableWidthToFit(index); width != available {
					available, bestHope = width, 0
				}
			}
			if scores[start].score+bestHope >= best.score {
				continue
			}
			// Mind the order: the sums are rounded.
			delta := candidates[start].posNoBreak - (candidates[end].posIfBreak - available)
			widthScore := delta * delta
			if delta < 0 {
				widthScore = scoreOverfull
				active = start + 1
			} else {
				bestHope = widthScore
			}
			if score := scores[start].score + widthScore; score <= best.score {
				best = lineBreakScore{score, start, 0}
			}
		}
		best.score += candidates[end].penalty + s.linePenalty
		best.lines = scores[best.previous].lines + 1
		scores = append(scores, best)
	}
	return scores
}

// computeBreakPoints returns the ends of the lines of the best score
// (ComputeBreakPoints, :388-419).
func computeBreakPoints(candidates []lineBreakCandidate, scores []lineBreakScore) (points []lineBreakPoint) {
	for i := len(scores) - 1; i > 0; i = scores[i].previous {
		points = append(points, candidates[i].lineBreakPoint)
	}
	slices.Reverse(points)
	return points
}
