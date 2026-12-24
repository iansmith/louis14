//go:build ignore

// This program makes unicode_data.go from the Unicode Character Database
// files of Unicode 17.0.0, the version of the ICU that Chromium 159 ships
// (ICU 78, third_party/icu @ d3c612f4414600bd06a68db89944df130b5bc248 in the
// DEPS of chromium feb46ee808abee961e9321277b70b55697d3f8ad):
//
//	for f in UnicodeData SpecialCasing DerivedCoreProperties PropList \
//	    LineBreak Scripts; do
//	  curl -O https://www.unicode.org/Public/17.0.0/ucd/$f.txt
//	done
//	curl -O https://www.unicode.org/Public/17.0.0/ucd/auxiliary/WordBreakProperty.txt
//	curl -O https://www.unicode.org/Public/17.0.0/ucd/auxiliary/GraphemeBreakProperty.txt
//	curl -O https://www.unicode.org/Public/17.0.0/ucd/emoji/emoji-data.txt
//	go run gen_unicode_data.go <directory of those files>
//
// Go's own unicode package is not used for these tables: it holds an older
// Unicode version than ICU's.
//
// With -untailored the Word_Break classes are those of UAX #29 without
// the changes of ICU's root word rules, and the program writes only that
// table, to the file named after the flag. It is for a check by hand of
// the word-break rules against WordBreakTest.txt, whose expectations are
// those of the untailored classes: no test of the repository reads it.
//
// With -greek, which names ICU's source/common/ustrcase.cpp, the program
// writes only greek_upper_data.go, from the tables of that file:
//
//	go run gen_unicode_data.go -greek <icu>/source/common/ustrcase.cpp
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/format"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const maxCodePoint = 0x10ffff

func parseCodePoint(s string) int {
	v, err := strconv.ParseUint(strings.TrimSpace(s), 16, 32)
	if err != nil {
		log.Fatal(err)
	}
	return int(v)
}

func parseRange(codes string) (lo, hi int) {
	first, last, isRange := strings.Cut(strings.TrimSpace(codes), "..")
	if !isRange {
		last = first
	}
	return parseCodePoint(first), parseCodePoint(last)
}

func readLines(dir, name string) []string {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		log.Fatal(err)
	}
	return strings.Split(string(data), "\n")
}

// readProperty reads a file of "codes ; value" lines into a value per code
// point. Only the lines whose value keep answers true are stored.
func readProperty(dir, name string, keep func(value string) bool) []string {
	values := make([]string, maxCodePoint+1)
	for _, line := range readLines(dir, name) {
		line, _, _ = strings.Cut(line, "#")
		codes, value, ok := strings.Cut(line, ";")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if !keep(value) {
			continue
		}
		lo, hi := parseRange(codes)
		for cp := lo; cp <= hi; cp++ {
			values[cp] = value
		}
	}
	return values
}

func is(want ...string) func(string) bool {
	return func(value string) bool { return slices.Contains(want, value) }
}

func everyValue(string) bool { return true }

// writeRanges writes one {lo, hi} line for every run of code points for
// which in answers true.
func writeRanges(out *bytes.Buffer, name, comment string, in func(cp int) bool) {
	fmt.Fprintf(out, "// %s\nvar %s = []codePointRange{\n", comment, name)
	for lo := 0; lo <= maxCodePoint; lo++ {
		if !in(lo) {
			continue
		}
		hi := lo
		for hi+1 <= maxCodePoint && in(hi+1) {
			hi++
		}
		fmt.Fprintf(out, "{%#04x, %#04x},\n", lo, hi)
		lo = hi
	}
	fmt.Fprintf(out, "}\n\n")
}

// writeClassRanges writes one {lo, hi, class} line for every run of code
// points of one class other than the empty one.
func writeClassRanges(out *bytes.Buffer, name, typeName, comment string, classes []string) {
	fmt.Fprintf(out, "// %s\nvar %s = []%s{\n", comment, name, typeName)
	for lo := 0; lo <= maxCodePoint; lo++ {
		class := classes[lo]
		if class == "" {
			continue
		}
		hi := lo
		for hi+1 <= maxCodePoint && classes[hi+1] == class {
			hi++
		}
		fmt.Fprintf(out, "{%#04x, %#04x, %s},\n", lo, hi, class)
		lo = hi
	}
	fmt.Fprintf(out, "}\n\n")
}

// generalCategoryClass gives the class this package asks about for a
// General_Category value: ustrcase_isLNS, u_isalpha and the mark test of
// the Dutch IJ rule need no more.
func generalCategoryClass(gc string) string {
	switch gc {
	case "Lu", "Ll", "Lt", "Lo":
		return "gcLetter"
	case "Lm":
		return "gcModifierLetter"
	case "Nd", "Nl", "No":
		return "gcNumber"
	case "Sm", "Sc", "Sk", "So":
		return "gcSymbol"
	case "Co":
		return "gcPrivateUse"
	case "Mn", "Mc", "Me":
		return "gcMark"
	}
	return ""
}

// wordBreakClasses gives the word-break class of every code point. Tailored,
// it follows the set definitions of ICU's root word rules
// (icu4c/source/data/brkitr/rules/word.txt @ ICU 78); untailored, UAX #29.
func wordBreakClasses(dir string, tailored bool) []string {
	wb := readProperty(dir, "WordBreakProperty.txt", everyValue)
	script := readProperty(dir, "Scripts.txt", is("Han", "Hiragana"))
	complexContext := readProperty(dir, "LineBreak.txt", is("SA"))
	control := readProperty(dir, "GraphemeBreakProperty.txt", is("Control"))
	classes := make([]string, maxCodePoint+1)
	for cp := 0; cp <= maxCodePoint; cp++ {
		class := wb[cp]
		if !tailored {
			if class != "" {
				classes[cp] = "wb" + strings.ReplaceAll(class, "_", "")
			}
			continue
		}
		kanaKanji := script[cp] != ""
		hangulSyllable := cp >= 0xac00 && cp <= 0xd7a3
		// $Extend = [\p{Word_Break = Extend}-$Han]
		if class == "Extend" && script[cp] == "Han" {
			class = ""
		}
		switch class {
		case "MidNumLet":
			// $MidNumLet loses the full stops and $MidNum gets them.
			if cp == 0x2e || cp == 0xff0e {
				class = "MidNum"
			}
		case "MidLetter":
			// $MidLetter loses the colons.
			if cp == 0x3a || cp == 0xfe55 || cp == 0xff1a {
				class = ""
			}
		case "ALetter":
			// $ALetterPlus has no character of $dictionaryCJK.
			if kanaKanji || hangulSyllable {
				class = ""
			}
		case "":
			// $ALetterPlus has [$ComplexContext-$Extend-$Control].
			if complexContext[cp] != "" && control[cp] == "" {
				class = "ALetter"
			}
		}
		switch {
		case hangulSyllable:
			if class != "" {
				log.Fatalf("U+%04X: Hangul syllable of class %s", cp, class)
			}
			class = "HangulSyllable"
		case kanaKanji:
			// A character of $Katakana keeps that class: the rules for
			// $KanaKanji take it as well.
			if class != "" && class != "Katakana" {
				log.Fatalf("U+%04X: %s character of class %s", cp, script[cp], class)
			}
			if class == "" {
				class = "KanaKanji"
			}
		}
		if class != "" {
			classes[cp] = "wb" + strings.ReplaceAll(class, "_", "")
		}
	}
	return classes
}

func writeWordBreakClasses(out *bytes.Buffer, classes []string, comment string) {
	writeClassRanges(out, "wordBreakRanges", "wordBreakRange", comment, classes)
}

// greekUpperFlags gives the name in case_map_icu.go of each flag of the
// tables of ICU's GreekUpper.
var greekUpperFlags = map[string]string{
	"HAS_VOWEL":         "greekHasVowel",
	"HAS_YPOGEGRAMMENI": "greekHasYpogegrammeni",
	"HAS_ACCENT":        "greekHasAccent",
	"HAS_DIALYTIKA":     "greekHasDialytika",
}

// writeGreekUpperTable writes the table that follows the line declaration
// in ICU's ustrcase.cpp, one "0x0391 | HAS_VOWEL," line for a code point.
func writeGreekUpperTable(out *bytes.Buffer, lines []string, declaration, name, comment string) {
	start := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == declaration {
			start = i + 1
			break
		}
	}
	if start < 0 {
		log.Fatalf("no line %q", declaration)
	}
	fmt.Fprintf(out, "// %s\nvar %s = [...]uint16{\n", comment, name)
	for _, line := range lines[start:] {
		line = strings.TrimSpace(line)
		if line == "};" {
			fmt.Fprintf(out, "}\n\n")
			return
		}
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		terms := strings.Split(strings.TrimSuffix(line, ","), "|")
		for i, term := range terms {
			term = strings.TrimSpace(term)
			if i > 0 {
				flagName, ok := greekUpperFlags[term]
				if !ok {
					log.Fatalf("unknown flag %q", term)
				}
				term = flagName
			} else if _, err := strconv.ParseUint(term, 0, 16); err != nil {
				log.Fatal(err)
			}
			terms[i] = term
		}
		fmt.Fprintf(out, "%s,\n", strings.Join(terms, " | "))
	}
	log.Fatalf("the table after %q has no end", declaration)
}

func main() {
	untailored := flag.String("untailored", "", "write only the UAX #29 Word_Break table, to this file")
	greek := flag.String("greek", "", "write only greek_upper_data.go, from this ustrcase.cpp of ICU")
	flag.Parse()
	dir := flag.Arg(0)

	var out bytes.Buffer
	if *greek != "" {
		source, err := os.ReadFile(*greek)
		if err != nil {
			log.Fatal(err)
		}
		lines := strings.Split(string(source), "\n")
		fmt.Fprintf(&out, `// Code generated by gen_unicode_data.go -greek from source/common/ustrcase.cpp of ICU 78 (third_party/icu @ d3c612f4414600bd06a68db89944df130b5bc248). DO NOT EDIT.
//
// The tables are ICU's: © 2016 and later: Unicode, Inc. and others.
// License & terms of use: http://www.unicode.org/copyright.html

package wtf

`)
		writeGreekUpperTable(&out, lines, "static const uint16_t data0370[] = {", "greekUpperData0370", "greekUpperData0370 is data0370 of ICU's GreekUpper: the capital letter\n// and the flags of U+0370..03FF; 0 is no Greek letter.")
		writeGreekUpperTable(&out, lines, "static const uint16_t data1F00[] = {", "greekUpperData1F00", "greekUpperData1F00 is data1F00 of ICU's GreekUpper, for U+1F00..1FFF.")
		writeFile("greek_upper_data.go", out.Bytes())
		return
	}
	if *untailored != "" {
		fmt.Fprintf(&out, "// Code generated by gen_unicode_data.go -untailored. DO NOT EDIT.\n\npackage wtf\n\n")
		writeWordBreakClasses(&out, wordBreakClasses(dir, false), "wordBreakRanges holds the Word_Break class (UAX #29) of every code point whose class is not Other.")
		writeFile(*untailored, out.Bytes())
		return
	}

	// UnicodeData.txt: General_Category, Canonical_Combining_Class and the
	// simple case mappings. A pair of <..., First> and <..., Last> lines
	// stands for a range.
	gc := make([]string, maxCodePoint+1)
	ccc := make([]int, maxCodePoint+1)
	type simple struct{ lower, upper, title int }
	simples := map[int]simple{}
	rangeStart := -1
	for _, line := range readLines(dir, "UnicodeData.txt") {
		fields := strings.Split(line, ";")
		if len(fields) < 15 {
			continue
		}
		cp := parseCodePoint(fields[0])
		lo := cp
		if strings.HasSuffix(fields[1], ", First>") {
			rangeStart = cp
			continue
		}
		if strings.HasSuffix(fields[1], ", Last>") {
			lo = rangeStart
		}
		class, err := strconv.Atoi(fields[3])
		if err != nil {
			log.Fatal(err)
		}
		for c := lo; c <= cp; c++ {
			gc[c] = generalCategoryClass(fields[2])
			ccc[c] = class
		}
		var s simple
		if fields[12] != "" {
			s.upper = parseCodePoint(fields[12])
		}
		if fields[13] != "" {
			s.lower = parseCodePoint(fields[13])
		}
		if fields[14] != "" {
			s.title = parseCodePoint(fields[14])
		}
		if s != (simple{}) {
			simples[cp] = s
		}
	}

	// SpecialCasing.txt: the full mappings that have no condition. The ones
	// with a condition are code in case_map_icu.go, as they are in ICU.
	type full struct{ lower, title, upper string }
	fulls := map[int]full{}
	for _, line := range readLines(dir, "SpecialCasing.txt") {
		line, _, _ = strings.Cut(line, "#")
		fields := strings.Split(line, ";")
		if len(fields) < 5 {
			continue
		}
		if len(fields) > 5 && strings.TrimSpace(fields[4]) != "" {
			continue // conditional
		}
		cp := parseCodePoint(fields[0])
		mapping := func(field string) string {
			var b strings.Builder
			for _, code := range strings.Fields(field) {
				b.WriteRune(rune(parseCodePoint(code)))
			}
			// A mapping to the character itself is no full mapping.
			if b.String() == string(rune(cp)) {
				return ""
			}
			return b.String()
		}
		fulls[cp] = full{mapping(fields[1]), mapping(fields[2]), mapping(fields[3])}
	}

	derived := readLines(dir, "DerivedCoreProperties.txt")
	fmt.Fprintf(&out, `// Code generated by gen_unicode_data.go from %s and the other files of that Unicode version. DO NOT EDIT.

package wtf

`, strings.TrimPrefix(derived[0], "# "))

	fmt.Fprintf(&out, "// simpleCaseMappings holds the simple case mappings of UnicodeData.txt, in\n// code point order. A mapping of 0 is none.\nvar simpleCaseMappings = []simpleCaseMapping{\n")
	for _, cp := range slices.Sorted(maps.Keys(simples)) {
		s := simples[cp]
		fmt.Fprintf(&out, "{%#04x, %#04x, %#04x, %#04x},\n", cp, s.lower, s.upper, s.title)
	}
	fmt.Fprintf(&out, "}\n\n")

	fmt.Fprintf(&out, "// fullCaseMappings holds the full case mappings of SpecialCasing.txt that\n// have no condition. An empty mapping is none.\nvar fullCaseMappings = map[rune]fullCaseMapping{\n")
	for _, cp := range slices.Sorted(maps.Keys(fulls)) {
		f := fulls[cp]
		fmt.Fprintf(&out, "%#04x: {%+q, %+q, %+q},\n", cp, f.lower, f.title, f.upper)
	}
	fmt.Fprintf(&out, "}\n\n")

	cased := readProperty(dir, "DerivedCoreProperties.txt", is("Cased"))
	writeRanges(&out, "casedRanges", "casedRanges holds the code points with the Cased property.", func(cp int) bool { return cased[cp] != "" })
	ignorable := readProperty(dir, "DerivedCoreProperties.txt", is("Case_Ignorable"))
	writeRanges(&out, "caseIgnorableRanges", "caseIgnorableRanges holds the code points with the Case_Ignorable property.", func(cp int) bool { return ignorable[cp] != "" })
	softDotted := readProperty(dir, "PropList.txt", is("Soft_Dotted"))
	writeRanges(&out, "softDottedRanges", "softDottedRanges holds the code points with the Soft_Dotted property.", func(cp int) bool { return softDotted[cp] != "" })
	writeRanges(&out, "combiningClassAboveRanges", "combiningClassAboveRanges holds the code points of\n// Canonical_Combining_Class 230 (Above).", func(cp int) bool { return ccc[cp] == 230 })
	writeRanges(&out, "combiningClassOtherRanges", "combiningClassOtherRanges holds the code points of a\n// Canonical_Combining_Class that is neither 0 nor 230.", func(cp int) bool { return ccc[cp] != 0 && ccc[cp] != 230 })
	pictographic := readProperty(dir, "emoji-data.txt", is("Extended_Pictographic"))
	writeRanges(&out, "extendedPictographicRanges", "extendedPictographicRanges holds the code points with the\n// Extended_Pictographic property.", func(cp int) bool { return pictographic[cp] != "" })
	writeClassRanges(&out, "generalCategoryRanges", "generalCategoryRange", "generalCategoryRanges holds the General_Category class of every code\n// point that has one of the classes of generalCategory.", gc)
	writeWordBreakClasses(&out, wordBreakClasses(dir, true), "wordBreakRanges holds the word-break class of every code point whose\n// class is not wbOther: the Word_Break property with the changes of ICU's\n// root word rules (see word_break_iterator.go).")
	aLetter := readProperty(dir, "WordBreakProperty.txt", is("ALetter"))
	writeRanges(&out, "supplementaryALetterRanges", "supplementaryALetterRanges holds the code points above U+FFFF whose\n// Word_Break property, without the changes of ICU's rules, is ALetter.", func(cp int) bool { return cp > 0xffff && aLetter[cp] != "" })
	writeFile("unicode_data.go", out.Bytes())
}

func writeFile(name string, source []byte) {
	formatted, err := format.Source(source)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(name, formatted, 0o644); err != nil {
		log.Fatal(err)
	}
}
