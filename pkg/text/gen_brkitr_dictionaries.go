//go:build ignore

// This program makes the files of brkitr/, the dictionaries of ICU's line
// breaking, from the word lists Chromium builds its ICU data from. The lists
// are those of chromium/deps/icu @ d578f2e8b7bd5938e21cfb6bf15c079e0aa5b738,
// source/data/brkitr/dictionaries/; Chromium's Khmer and Lao lists are
// shorter than ICU's own (README.chromium). In a directory with thaidict.txt,
// laodict.txt, khmerdict.txt and burmesedict.txt of that revision, <lists>:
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
package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

func main() {
	lists, out := os.Args[1], os.Args[2]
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
