package js

import (
	"fmt"
	"slices"
	"strings"

	"louis14/pkg/js/bindings"

	"github.com/dop251/goja"
	"github.com/iansmith/catherine/jsbinding"
)

// Every Blink reference in this file is at Chromium
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; "dom_token_list.cc" is
// third_party/blink/renderer/core/dom/dom_token_list.cc.

// domTokenList is blink::DOMTokenList
// (third_party/blink/renderer/core/dom/dom_token_list.h) for the class
// attribute, what Element.classList returns. Script reaches it through the
// generated binding of bindings.DOMTokenList, which converts the arguments.
//
// Blink keeps the token set and parses the attribute again when something
// else changes it (DidUpdateAttributeValue, dom_token_list.cc:270); this
// parses it when it is asked.
type domTokenList struct {
	// The list keeps its wrapper, as a blink::ScriptWrappable does, so that
	// the two are collected with the element.
	jsbinding.WrapperCache
	// element is blink::DOMTokenList::element_.
	element *elementAccessor
}

var _ bindings.DOMTokenList = (*domTokenList)(nil)

// classListWrapper is Element.classList, one object for an element
// ([SameObject]).
func (e *elementAccessor) classListWrapper() goja.Value {
	if e.classList == nil {
		e.classList = &domTokenList{element: e}
	}
	return jsbinding.WrapAs[bindings.DOMTokenList](e.ctx.bindings, e.classList)
}

// InterfaceName makes a domTokenList a jsbinding.ScriptWrappable.
func (l *domTokenList) InterfaceName() string { return "DOMTokenList" }

// appendTokens appends to the token set set those of tokens it does not have.
func appendTokens(set, tokens []string) []string {
	for _, token := range tokens {
		if !slices.Contains(set, token) {
			set = append(set, token)
		}
	}
	return set
}

// tokens is token_set_, in a slice of the caller's own.
func (l *domTokenList) tokens() []string { return appendTokens(nil, l.element.node.ClassNames()) }

// update runs the update steps (UpdateWithTokenSet, dom_token_list.cc:256).
func (l *domTokenList) update(tokens []string) {
	l.SetValueAttr(strings.Join(tokens, " "))
}

// checkNotEmpty and checkNoSpaces are CheckEmptyToken and
// CheckTokenWithWhitespace (dom_token_list.cc:37, :45), of each of tokens for
// the operation method.
func (l *domTokenList) checkNotEmpty(method string, tokens ...string) {
	if slices.Contains(tokens, "") {
		l.element.ctx.throwNamedError("SyntaxError", failedToExecute(method, "DOMTokenList")+"The token provided must not be empty.")
	}
}

func (l *domTokenList) checkNoSpaces(method string, tokens ...string) {
	for _, token := range tokens {
		if strings.ContainsAny(token, htmlSpaces) {
			l.element.ctx.throwNamedError("InvalidCharacterError", fmt.Sprintf(
				"%sThe token provided ('%s') contains HTML space characters, which are not valid in tokens.",
				failedToExecute(method, "DOMTokenList"), token))
		}
	}
}

// checkSyntax is CheckTokensSyntax (dom_token_list.cc:72): the first token
// that is not valid says which exception is thrown.
func (l *domTokenList) checkSyntax(method string, tokens ...string) {
	for _, token := range tokens {
		l.checkNotEmpty(method, token)
		l.checkNoSpaces(method, token)
	}
}

func (l *domTokenList) LengthAttr() uint32 { return uint32(len(l.tokens())) }

// Index is item, and the object's indexed properties (dom_token_list.cc:278).
func (l *domTokenList) Index(index uint32) *string {
	if tokens := l.tokens(); uint64(index) < uint64(len(tokens)) {
		return &tokens[index]
	}
	return nil
}

// domTokens is tokens, of script, as the DOM has them: its strings are UTF-8,
// which has no surrogate that is not half of a pair, and Blink's are UTF-16.
func domTokens(tokens []string) []string {
	converted := make([]string, len(tokens))
	for i, token := range tokens {
		converted[i] = jsbinding.USVString(token)
	}
	return converted
}

func (l *domTokenList) Contains(token string) bool {
	return slices.Contains(l.tokens(), jsbinding.USVString(token))
}

// Add is dom_token_list.cc:109.
func (l *domTokenList) Add(tokens ...string) {
	l.checkSyntax("add", tokens...)
	l.update(appendTokens(l.tokens(), domTokens(tokens)))
}

// Remove is dom_token_list.cc:123: an element with no class attribute is not
// given one.
func (l *domTokenList) Remove(tokens ...string) {
	l.checkSyntax("remove", tokens...)
	if _, has := l.element.node.GetAttribute("class"); has {
		l.remove(domTokens(tokens))
	}
}

// remove is RemoveTokens (dom_token_list.cc:247).
func (l *domTokenList) remove(tokens []string) {
	l.update(slices.DeleteFunc(l.tokens(), func(token string) bool { return slices.Contains(tokens, token) }))
}

// Toggle is both of blink::DOMTokenList's toggle (dom_token_list.cc:136,
// :155): force is nil where script gave none.
func (l *domTokenList) Toggle(token string, force *bool) bool {
	l.checkSyntax("toggle", token)
	token = jsbinding.USVString(token)
	has := l.Contains(token)
	want := !has
	if force != nil {
		want = *force
	}
	switch {
	case want && !has:
		l.update(append(l.tokens(), token))
	case has && !want:
		l.remove([]string{token})
	}
	return want
}

// Replace is dom_token_list.cc:178: the first of the two in the set becomes
// newToken, and the other goes.
func (l *domTokenList) Replace(token, newToken string) bool {
	l.checkNotEmpty("replace", token, newToken)
	l.checkNoSpaces("replace", token, newToken)
	token, newToken = jsbinding.USVString(token), jsbinding.USVString(newToken)
	tokens := l.tokens()
	if !slices.Contains(tokens, token) {
		return false
	}
	for i := range tokens {
		if tokens[i] == token {
			tokens[i] = newToken
		}
	}
	l.update(appendTokens(nil, tokens))
	return true
}

// Supports is dom_token_list.cc:232: class has no supported tokens
// (ValidateTokenValue, :91).
func (l *domTokenList) Supports(string) bool {
	throwTypeError(l.element.ctx.vm, failedToExecute("supports", "DOMTokenList")+"DOMTokenList has no supported tokens.")
	return false
}

// ValueAttr is dom_token_list.cc:261, and SetValueAttr :265.
func (l *domTokenList) ValueAttr() string {
	value, _ := l.element.node.GetAttribute("class")
	return value
}

func (l *domTokenList) SetValueAttr(value string) {
	l.element.setAttribute("class", jsbinding.USVString(value))
}

func (l *domTokenList) String() string { return l.ValueAttr() }
