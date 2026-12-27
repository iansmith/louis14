package text

import (
	"bytes"
	"encoding/binary"
	"os"
	"slices"
	"testing"

	"louis14/pkg/css"

	"github.com/go-text/typesetting/font/opentype"
)

// tableTags returns the tags of ld's table directory, sorted.
func tableTags(ld *opentype.Loader) []string {
	var tags []string
	for _, tag := range ld.Tables() {
		tags = append(tags, tag.String())
	}
	return tags
}

// A web font has only the tables Chrome's decoder leaves in it: those of
// OTS's list and the ones Blink passes through
// (BlinkOTSContext::GetTableAction, platform/fonts/web_font_decoder.cc:125-179
// @ feb46ee808abee961e9321277b70b55697d3f8ad, and GetTableAction,
// src/ots.cc:553-571, OTS @ 46bea9879127d0ff1c6601b078e2ce98e83fcd33).
func TestDecodeWebFontDropsTables(t *testing.T) {
	head := headWithUnitsPerEm(1000)
	tables := map[uint32][]byte{tagHead: head}
	for i, tag := range []string{"BASE", "COLR", "GSUB", "SVG ", "Silf", "cvt ", "feat", "kerx", "mort", "morx", "sbix", "trak"} {
		tables[uint32(opentype.MustNewTag(tag))] = []byte{byte(i)}
	}
	font := sfntWith(tables)
	want := []string{"BASE", "COLR", "GSUB", "cvt ", "head", "sbix"}

	// The same font twice, the second one's offsets moved by the header.
	const headerSize = 12 + 2*4
	collection := binary.BigEndian.AppendUint32([]byte("ttcf\x00\x01\x00\x00"), 2)
	collection = binary.BigEndian.AppendUint32(collection, headerSize)
	collection = binary.BigEndian.AppendUint32(collection, uint32(headerSize+len(font)))
	for range 2 {
		base := uint32(len(collection))
		moved := bytes.Clone(font)
		for i := range len(tables) {
			offset := moved[sfntHeaderSize+sfntEntrySize*i+8:]
			binary.BigEndian.PutUint32(offset, binary.BigEndian.Uint32(offset)+base)
		}
		collection = append(collection, moved...)
	}

	for _, tc := range []struct {
		name  string
		data  []byte
		fonts int
	}{
		{"font", font, 1},
		{"collection", collection, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fetched := bytes.Clone(tc.data)
			decoded, err := decodeWebFont(fetched)
			if err != nil {
				t.Fatal(err)
			}
			fonts, err := opentype.NewLoaders(bytes.NewReader(decoded))
			if err != nil {
				t.Fatal(err)
			}
			if len(fonts) != tc.fonts {
				t.Fatalf("decoded %d fonts, want %d", len(fonts), tc.fonts)
			}
			for i, ld := range fonts {
				if got := tableTags(ld); !slices.Equal(got, want) {
					t.Errorf("font %d has the tables %q, want %q", i, got, want)
				}
				if got := copyOpenTypeTable(ld, tagHead); !bytes.Equal(got, head) {
					t.Errorf("font %d has another head table: %v", i, got)
				}
			}
			if !bytes.Equal(fetched, tc.data) {
				t.Error("the fetched bytes have changed")
			}
			if again, err := decodeWebFont(decoded); err != nil || !bytes.Equal(again, decoded) {
				t.Errorf("a decoded font changes when it is decoded again (%v)", err)
			}
		})
	}
}

// Compressed fonts lose the tables too: here DSIG and Graphite's, and webf.
func TestDecodeWebFontDropsTablesOfWOFF(t *testing.T) {
	for file, dropped := range map[string][]string{
		"GentiumPlus-R.woff":                     {"DSIG", "Feat", "Glat", "Gloc", "Silf", "Sill", "Silt"},
		"noto/NotoSansNko-regular-webfont.woff2": {"webf"},
	} {
		data, err := os.ReadFile("../visualtest/testdata/wpt-css3/fonts/" + file)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := decodeWebFont(data)
		if err != nil {
			t.Fatal(err)
		}
		ld, err := opentype.NewLoader(bytes.NewReader(decoded))
		if err != nil {
			t.Fatal(err)
		}
		got := tableTags(ld)
		if !slices.Contains(got, "GSUB") {
			t.Errorf("%s has no GSUB: %q", file, got)
		}
		for _, tag := range dropped {
			if slices.Contains(got, tag) {
				t.Errorf("%s still has %s", file, tag)
			}
		}
	}
}

// A font cut off in its table directory does not load.
func TestRegisterFontFaceTruncated(t *testing.T) {
	font := sfntWith(map[uint32][]byte{tagHead: headWithUnitsPerEm(1000), tagMorx: {1}})
	for _, data := range []string{"", string(font[:4]), string(font[:12]), string(font[:30]), "ttcf\x00\x01\x00\x00\xff\xff\xff\xff", "ttcf\x00\x01\x00\x00\x00\x00\x00\x01\xff\xff\xff\xf0"} {
		_, err := NewFontRegistry().RegisterFontFace(css.FontFaceRule{Family: "LOU1313-Truncated"}, "", func(string) ([]byte, error) { return []byte(data), nil })
		if err == nil {
			t.Errorf("the font %q loads", data)
		}
	}
}

// Exo has GSUB and morx, and Chrome 159 shapes it as a web font with GSUB. The
// widths are Chrome's at the font's own size.
func TestWebFontShapedWithGSUB(t *testing.T) {
	font := exoWebFont(t)
	for _, tc := range []struct {
		text, features string
		want           float64
	}{
		{"A", "", 684},
		{"AVAb", "", 2363},
		{"fi", "", 620},
		{"b", "smcp", 547},
		{"A", "c2scsmcp", 601},
		{"Ab", "c2scsmcp", 1148},
		{"AVAb", "c2scsmcp", 2113},
	} {
		if got := font.MeasureText(tc.text, 1000, tags(tc.features)).Float64(); got != tc.want {
			t.Errorf("%q with %q is %v wide, want %v", tc.text, tc.features, got, tc.want)
		}
	}
}
