package text

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
)

// decodeWebFont turns fetched @font-face data into SFNT bytes (decodeFontFile)
// and leaves out the tables Chrome drops from a web font
// (dropUnsupportedTables). Mirrors DecodeFontWithIft (platform/fonts/
// web_font_decoder.cc:189 @ feb46ee808abee961e9321277b70b55697d3f8ad), without
// OTS's checks of the tables it keeps.
func decodeWebFont(data []byte) ([]byte, error) {
	sfnt, err := decodeFontFile(data)
	if err != nil {
		return nil, err
	}
	return dropUnsupportedTables(sfnt), nil
}

// decodeFontFile turns the bytes of a font file into SFNT bytes, choosing the
// decoder by the data's signature rather than the declared format(), as
// DecodeFontWithIft does. Raw SFNT data passes through.
func decodeFontFile(data []byte) ([]byte, error) {
	switch {
	case isWOFF2(data):
		sfnt, err := convertWOFF2ToTTF(data)
		if err != nil {
			return nil, fmt.Errorf("converting WOFF2: %w", err)
		}
		return sfnt, nil
	case isWOFF1(data):
		sfnt, err := decompressWOFF1(data)
		if err != nil {
			return nil, fmt.Errorf("decompressing WOFF1: %w", err)
		}
		return sfnt, nil
	}
	return data, nil
}

// webFontKeepsTable reports whether a web font keeps the table tag: whether
// BlinkOTSContext::GetTableAction passes it through (platform/fonts/
// web_font_decoder.cc:125-179 @ feb46ee808abee961e9321277b70b55697d3f8ad) or
// it is one of OTS's supported_tables (GetTableAction and supported_tables,
// src/ots.cc:553-571 and :115-165, OTS @
// 46bea9879127d0ff1c6601b078e2ce98e83fcd33, which Chrome builds without
// OTS_GRAPHITE).
func webFontKeepsTable(tag string) bool {
	switch tag {
	// OTS's.
	case "maxp", "head", "OS/2", "cmap", "hhea", "hmtx", "name", "post",
		"loca", "glyf", "CFF ", "VDMX", "hdmx", "gasp", "cvt ", "fpgm", "prep", "LTSH", "VORG", "kern",
		"fvar", "avar", "cvar", "gvar", "HVAR", "MVAR", "STAT", "VVAR", "CFF2",
		"GDEF", "GPOS", "GSUB", "vhea", "vmtx", "MATH":
		return true
	// Only Blink's.
	case "CBDT", "CBLC", "COLR", "CPAL", "sbix", "BASE":
		return true
	}
	return false
}

// dropUnsupportedTables returns sfnt, a font or a collection, without the
// tables webFontKeepsTable rejects: a copy without their records in the table
// directory, or sfnt itself when there is none, or when a directory is cut
// off, which no reader opens.
func dropUnsupportedTables(sfnt []byte) []byte {
	fonts := []int{0}
	if len(sfnt) >= sfntHeaderSize && binary.BigEndian.Uint32(sfnt) == ttcFontFlavor {
		n := int(binary.BigEndian.Uint32(sfnt[8:]))
		if n > (len(sfnt)-sfntHeaderSize)/4 {
			return sfnt
		}
		fonts = make([]int, n)
		for i := range fonts {
			fonts[i] = int(binary.BigEndian.Uint32(sfnt[sfntHeaderSize+4*i:]))
		}
	}
	out, cloned := sfnt, false
	for _, font := range fonts {
		if font > len(sfnt)-sfntHeaderSize {
			return sfnt
		}
		numTables := int(binary.BigEndian.Uint16(sfnt[font+4:]))
		directory := sfnt[font+sfntHeaderSize:]
		if numTables > len(directory)/sfntEntrySize {
			return sfnt
		}
		var records []byte
		for record := range slices.Chunk(directory[:numTables*sfntEntrySize], sfntEntrySize) {
			if webFontKeepsTable(string(record[:4])) {
				records = append(records, record...)
			}
		}
		kept := len(records) / sfntEntrySize
		if kept == numTables {
			continue
		}
		if !cloned {
			out, cloned = bytes.Clone(sfnt), true
		}
		putOffsetTable(out[font:], binary.BigEndian.Uint32(out[font:]), kept)
		copy(out[font+sfntHeaderSize:], records)
	}
	return out
}
