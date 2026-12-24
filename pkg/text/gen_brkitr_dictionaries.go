//go:build ignore

// This program makes the files of brkitr/, the dictionaries and the model of
// ICU's line breaking, from the sources Chromium builds its ICU data from:
// those of chromium/deps/icu @ d578f2e8b7bd5938e21cfb6bf15c079e0aa5b738. The
// word lists are in source/data/brkitr/dictionaries/; Chromium's Khmer and
// Lao lists are shorter than ICU's own (README.chromium). The model of the
// Japanese phrases is source/data/brkitr/adaboost/jaml.txt. In a directory
// with thaidict.txt, laodict.txt, khmerdict.txt, burmesedict.txt and jaml.txt
// of that revision, <lists>:
//
//	go run gen_brkitr_dictionaries.go <lists> brkitr
//
// It stands for gendict (source/tools/gendict/gendict.cpp @ d578f2e8), which
// makes the .dict files as a serialized BytesTrie. Here a file is the trie
// of the words node by node, breadth first, two bytes a node: the character
// (transformed as gendict's --transform has it) and twice the number of
// children, plus one when a word ends at the node. The children of the nodes
// follow each other in the order of the nodes, so their places need not be
// stored. The first node is the root; in place of a character it has the
// offset of the transform, divided by 0x80.
//
// jaml.model has the tables of jaml.txt, which genrb makes a resource bundle
// of, in the order MlBreakEngine::loadMLModel reads them (source/common/
// mlbe.cpp:220-232 @ d578f2e8). A table is the number of characters of its
// keys in a byte and the number of its entries in two, then the entries in
// the order of jaml.txt: the characters of the key in UTF-8 and the score in
// two bytes. The numbers of two bytes have the high byte first.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// dictionaries are the lists and the offsets of their transforms
// (source/data/BUILDRULES.py:241-250 @ d578f2e8).
var dictionaries = []struct {
	name   string
	offset rune
}{
	{"thaidict", 0x0E00},
	{"laodict", 0x0E80},
	{"khmerdict", 0x1780},
	{"burmesedict", 0x1000},
}

// transform is DataDictionary's (gendict.cpp:149-164 @ d578f2e8): the
// character as a byte.
func transform(c, offset rune) (byte, error) {
	switch c {
	case 0x200D:
		return 0xFF, nil
	case 0x200C:
		return 0xFE, nil
	}
	if delta := c - offset; delta >= 0 && delta <= 0xFD {
		return byte(delta), nil
	}
	return 0, fmt.Errorf("%U is out of range for offset %U", c, offset)
}

type node struct {
	char     byte
	isWord   bool
	children []*node
}

func (n *node) child(char byte) *node {
	i, ok := slices.BinarySearchFunc(n.children, char, func(c *node, char byte) int {
		return int(c.char) - int(char)
	})
	if !ok {
		n.children = slices.Insert(n.children, i, &node{char: char})
	}
	return n.children[i]
}

// modelTables are the tables of jaml.txt and the number of characters of
// their keys: BudouX's features, of one, two and three characters. The file
// has the number, for the reader.
var modelTables = []struct {
	name      string
	keyLength int
}{
	{"UW1", 1}, {"UW2", 1}, {"UW3", 1}, {"UW4", 1}, {"UW5", 1}, {"UW6", 1},
	{"BW1", 2}, {"BW2", 2}, {"BW3", 2},
	{"TW1", 3}, {"TW2", 3}, {"TW3", 3}, {"TW4", 3},
}

// resource returns what is between the braces of the resource name of the
// bundle in data, which has no brace inside a resource.
func resource(data, name string) string {
	_, rest, found := strings.Cut(data, " "+name+" {")
	body, _, closed := strings.Cut(rest, "}")
	if !found || !closed {
		log.Fatalf("jaml: no resource %s", name)
	}
	return body
}

var (
	modelKey   = regexp.MustCompile(`"([^"\\]+)"`)
	modelValue = regexp.MustCompile(`-?[0-9]+`)
)

func writeModel(lists, out string) {
	data, err := os.ReadFile(filepath.Join(lists, "jaml.txt"))
	if err != nil {
		log.Fatal(err)
	}
	var model []byte
	entries := 0
	for _, table := range modelTables {
		keys := modelKey.FindAllStringSubmatch(resource(string(data), table.name+"Keys"), -1)
		values := modelValue.FindAllString(resource(string(data), table.name+"Values:intvector"), -1)
		if len(keys) != len(values) || len(keys) > 0xFFFF {
			log.Fatalf("jaml: %s has %d keys and %d values", table.name, len(keys), len(values))
		}
		model = append(model, byte(table.keyLength))
		model = binary.BigEndian.AppendUint16(model, uint16(len(keys)))
		for i, key := range keys {
			if utf8.RuneCountInString(key[1]) != table.keyLength || strings.ContainsRune(key[1], utf8.RuneError) {
				log.Fatalf("jaml: %s: key %q is not of %d characters", table.name, key[1], table.keyLength)
			}
			value, err := strconv.ParseInt(values[i], 10, 16)
			if err != nil {
				log.Fatalf("jaml: %s: %v", table.name, err)
			}
			model = append(model, key[1]...)
			model = binary.BigEndian.AppendUint16(model, uint16(value))
		}
		entries += len(keys)
	}
	if err := os.WriteFile(filepath.Join(out, "jaml.model"), model, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("jaml: %d tables, %d entries\n", len(modelTables), entries)
}

func main() {
	lists, out := os.Args[1], os.Args[2]
	writeModel(lists, out)
	for _, dictionary := range dictionaries {
		data, err := os.ReadFile(filepath.Join(lists, dictionary.name+".txt"))
		if err != nil {
			log.Fatal(err)
		}
		root := &node{char: byte(dictionary.offset >> 7)}
		if rune(root.char)<<7 != dictionary.offset {
			log.Fatalf("%s: offset %U does not fit a byte", dictionary.name, dictionary.offset)
		}
		words := 0
		for _, line := range strings.Split(strings.TrimPrefix(string(data), "\uFEFF"), "\n") {
			line, _, _ = strings.Cut(line, "#")
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			n := root
			for _, c := range line {
				char, err := transform(c, dictionary.offset)
				if err != nil {
					log.Fatalf("%s: %q: %v", dictionary.name, line, err)
				}
				n = n.child(char)
			}
			n.isWord = true
			words++
		}

		var trie bytes.Buffer
		nodes := []*node{root}
		for i := 0; i < len(nodes); i++ {
			n := nodes[i]
			if len(n.children) > 0x7F {
				log.Fatalf("%s: a node with %d children", dictionary.name, len(n.children))
			}
			packed := byte(len(n.children) << 1)
			if n.isWord {
				packed |= 1
			}
			trie.Write([]byte{n.char, packed})
			nodes = append(nodes, n.children...)
		}
		if err := os.WriteFile(filepath.Join(out, dictionary.name+".dict"), trie.Bytes(), 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s: %d words, %d nodes\n", dictionary.name, words, len(nodes))
	}
}
