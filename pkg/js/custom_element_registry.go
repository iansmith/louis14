package js

import (
	"errors"
	"reflect"
	"slices"

	"louis14/pkg/html"

	"github.com/dop251/goja"
)

// Autonomous custom elements. Every Blink reference in this file is under
// third_party/blink/renderer/ @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
//
// Of the reactions only the upgrade is ported. Not ported: connectedCallback
// and the other callbacks, whenDefined, customized built-in elements and
// scoped registries. A custom element extends HTMLElement; the interfaces of
// the built-in elements have no constructor here.

// customElementDefinition mirrors CustomElementDefinition
// (core/html/custom/custom_element_definition.h).
type customElementDefinition struct {
	name        string
	constructor *goja.Object
	// constructionStack holds the elements being upgraded with this
	// definition, nil for one that a super() has constructed already.
	constructionStack []*html.Node
}

// customElementRegistry is window.customElements. Mirrors
// CustomElementRegistry (core/html/custom/custom_element_registry.h).
type customElementRegistry struct {
	ctx           *domContext
	byName        map[string]*customElementDefinition
	byConstructor map[*goja.Object]*customElementDefinition
	// defining is true while define runs (element_definition_is_running_).
	defining bool
	// upgraded holds the elements whose upgrade has begun, whether it failed
	// or not: their CustomElementState is kFailed or kCustom.
	upgraded map[*html.Node]bool
	// currentScope is the CEReactionsScope that reactions wait in, nil when
	// there is none (CEReactionsScope::Current).
	currentScope  *ceReactionsScope
	reactionStack customElementReactionStack
	// htmlElementPrototype is HTMLElement.prototype, where the prototype
	// chain of a custom element's class ends. A lookup that gets to it finds
	// the built-in members of the element it is for (builtInMember), as
	// `super.focus()` in a class that has its own focus does. That is for
	// a read only: `super.id = v` makes a property of the element's own.
	htmlElementPrototype *goja.Object
	hasOwnProperty       goja.Callable // Object.prototype.hasOwnProperty
}

// registerCustomElements installs window.customElements and the HTMLElement
// constructor.
func registerCustomElements(ctx *domContext) {
	r := &customElementRegistry{
		ctx:           ctx,
		byName:        map[string]*customElementDefinition{},
		byConstructor: map[*goja.Object]*customElementDefinition{},
		upgraded:      map[*html.Node]bool{},
	}
	ctx.customElements = r
	registry := ctx.vm.NewObject()
	registry.Set("define", r.define)
	registry.Set("get", func(name string) goja.Value {
		if definition := r.byName[name]; definition != nil {
			return definition.constructor
		}
		return goja.Undefined()
	})
	ctx.vm.Set("customElements", registry)
	htmlElement := ctx.vm.ToValue(r.htmlConstructor).ToObject(ctx.vm)
	ctx.vm.Set("HTMLElement", htmlElement)
	prototype := htmlElement.Get("prototype").ToObject(ctx.vm)
	r.htmlElementPrototype = ctx.vm.ToValue(ctx.vm.NewProxy(prototype, &goja.ProxyTrapConfig{Get: r.builtInMember})).ToObject(ctx.vm)
	htmlElement.Set("prototype", r.htmlElementPrototype)
	r.hasOwnProperty, _ = goja.AssertFunction(ctx.vm.Get("Object").ToObject(ctx.vm).Get("prototype").ToObject(ctx.vm).Get("hasOwnProperty"))
}

// builtInMember is the lookup of key on HTMLElement.prototype for receiver:
// the built-in member of that name of the element receiver wraps. In Blink
// the built-in members are properties of HTMLElement.prototype and of its
// prototypes; here they are the wrapper's, which a member of the class hides
// (classHasMember).
func (r *customElementRegistry) builtInMember(target *goja.Object, key string, receiver goja.Value) goja.Value {
	// A wrapper exports its elementAccessor; ExportType, unlike Export, does
	// not walk the properties of another object.
	if receiver != nil && receiver.ExportType() == reflect.TypeFor[*elementAccessor]() {
		if member := receiver.Export().(*elementAccessor).builtInMember(key); member != nil {
			return member
		}
	}
	if own := target.Get(key); own != nil {
		return own
	}
	return goja.Undefined()
}

// classHasMember reports whether the class of a custom element, or a class
// it extends, has a member named key: a property of a prototype of the
// element's wrapper that comes before HTMLElement.prototype. Such a member
// hides the built-in one of that name, which in Blink is on
// HTMLElement.prototype or behind it (V8HTMLConstructor::HtmlConstructor
// gives the wrapper new.target's prototype, bindings/core/v8/
// v8_html_constructor.cc:150-170 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A wrapper without
// HTMLElement.prototype behind it has no such class: its constructor failed
// before HTMLElement's ran.
func (r *customElementRegistry) classHasMember(element *html.Node, key string) bool {
	if r == nil || !r.upgraded[element] {
		return false
	}
	wrapper, _ := r.ctx.cache[element].(*goja.Object)
	if wrapper == nil {
		return false
	}
	name := r.ctx.vm.ToValue(key)
	// The walk goes on to HTMLElement.prototype after a hit: a chain that
	// ends without it has no class.
	found := false
	for prototype := wrapper.Prototype(); prototype != r.htmlElementPrototype; prototype = prototype.Prototype() {
		if prototype == nil {
			return false
		}
		if !found {
			has, err := r.hasOwnProperty(prototype, name)
			found = err == nil && has.ToBoolean()
		}
	}
	return found
}

// define mirrors CustomElementRegistry::DefineInternal
// (core/html/custom/custom_element_registry.cc:141-262).
func (r *customElementRegistry) define(call goja.FunctionCall) goja.Value {
	const prefix = "Failed to execute 'define' on 'CustomElementRegistry': "
	name := call.Argument(0).String()
	constructor, _ := call.Argument(1).(*goja.Object)
	if _, ok := goja.AssertConstructor(call.Argument(1)); !ok {
		panic(r.ctx.vm.NewTypeError(prefix + "parameter 2 is not a constructor."))
	}
	if !html.CustomElementIsValidName(name) {
		r.ctx.throwNamedError("SyntaxError", prefix+`"`+name+`" is not a valid custom element name`)
	}
	if r.byName[name] != nil {
		r.ctx.throwNamedError("NotSupportedError", prefix+`the name "`+name+`" has already been used with this registry`)
	}
	if r.byConstructor[constructor] != nil {
		r.ctx.throwNamedError("NotSupportedError", prefix+"this constructor has already been used with this registry")
	}
	if r.defining {
		r.ctx.throwNamedError("NotSupportedError", prefix+"an element definition is already being processed")
	}
	func() {
		r.defining = true
		defer func() { r.defining = false }()
		// ScriptCustomElementDefinitionBuilder::RememberOriginalProperties
		// (bindings/core/v8/script_custom_element_definition_builder.cc:60).
		if _, ok := constructor.Get("prototype").(*goja.Object); !ok {
			panic(r.ctx.vm.NewTypeError(prefix + "constructor prototype is not an object"))
		}
	}()
	definition := &customElementDefinition{name: name, constructor: constructor}
	r.byName[name] = definition
	r.byConstructor[constructor] = definition
	r.upgradeCandidates(r.ctx.doc.Root)
	return goja.Undefined()
}

// upgradeInserted upgrades the custom elements in nodes, which have just been
// inserted, when that has put them in the document (Element::InsertedInto →
// CustomElement::TryToUpgrade, core/dom/element.cc:4302). A context with no
// window has no registry.
func (r *customElementRegistry) upgradeInserted(nodes []*html.Node) {
	if r == nil || len(r.byName) == 0 {
		return
	}
	r.upgradeCandidates(slices.DeleteFunc(slices.Clone(nodes), func(node *html.Node) bool {
		return !r.ctx.doc.Root.IsShadowIncludingInclusiveAncestorOf(node)
	})...)
}

// upgradeClone upgrades the custom elements in a clone, unless it is of
// another document: a frame's, or the inert one of a <template>'s contents.
func (r *customElementRegistry) upgradeClone(clone *html.Node) {
	if document := clone.NodeDocument(); document == nil || document == r.ctx.doc.Root {
		r.upgradeCandidates(clone)
	}
}

// upgradeCandidates enqueues the upgrade of the elements of the roots'
// subtrees that have a definition, in shadow-including tree order
// (CollectCandidates, core/html/custom/custom_element_registry.cc:381-408).
// They are collected first, as a constructor may change the tree.
func (r *customElementRegistry) upgradeCandidates(roots ...*html.Node) {
	if len(r.byName) == 0 {
		return
	}
	var candidates []*html.Node
	var collect func(*html.Node)
	collect = func(node *html.Node) {
		if r.definitionFor(node) != nil {
			candidates = append(candidates, node)
		}
		node.ForEachShadowIncludingChild(collect)
	}
	for _, root := range roots {
		collect(root)
	}
	for _, element := range candidates {
		r.enqueueUpgradeReaction(element)
	}
}

// enqueueUpgradeReaction upgrades element when the current CEReactionsScope
// closes, or now when there is none (CustomElementDefinition::
// EnqueueUpgradeReaction, core/html/custom/custom_element_definition.cc:
// 271-274 @ feb46ee808abee961e9321277b70b55697d3f8ad and :270-273 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, through CustomElement::Enqueue,
// custom_element.cc:208-224 and :216-232). Blink's backup element queue is
// not ported.
func (r *customElementRegistry) enqueueUpgradeReaction(element *html.Node) {
	if r.currentScope != nil {
		r.currentScope.enqueueToCurrentQueue(element)
		return
	}
	r.upgrade(element)
}

// ceReactionsScope is open for the length of a [CEReactions] operation, whose
// reactions wait until it closes. Only Range.surroundContents opens one.
// Mirrors CEReactionsScope (core/html/custom/ce_reactions_scope.cc:18-49 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ceReactionsScope struct {
	registry *customElementRegistry
	prev     *ceReactionsScope
	// enqueued reports that the scope has pushed an element queue.
	enqueued bool
}

// openCEReactionsScope makes a scope the current one, until its close.
func (r *customElementRegistry) openCEReactionsScope() *ceReactionsScope {
	r.currentScope = &ceReactionsScope{registry: r, prev: r.currentScope}
	return r.currentScope
}

func (s *ceReactionsScope) enqueueToCurrentQueue(element *html.Node) {
	if !s.enqueued {
		s.registry.reactionStack.push()
		s.enqueued = true
	}
	s.registry.reactionStack.enqueueToCurrentQueue(element)
}

// close runs the reactions that wait in the scope, as ~CEReactionsScope does
// when the operation returns or throws, so the caller defers it.
func (s *ceReactionsScope) close() {
	r := s.registry
	// In Blink each [CEReactions] method that a constructor calls opens a
	// scope of its own, so its reactions run before it returns. Most open
	// none here: no scope is current while the reactions run.
	r.currentScope = nil
	if s.enqueued {
		r.reactionStack.popInvokingReactions(r.upgrade)
	}
	r.currentScope = s.prev
}

// customElementReactionStack is the stack of element queues
// (CustomElementReactionStack, core/html/custom/
// custom_element_reaction_stack.cc:38-66 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The one reaction ported is the
// upgrade, which runs at most once, so a queue holds its elements alone.
type customElementReactionStack [][]*html.Node

func (s *customElementReactionStack) push() {
	*s = append(*s, nil)
}

func (s *customElementReactionStack) enqueueToCurrentQueue(element *html.Node) {
	top := len(*s) - 1
	(*s)[top] = append((*s)[top], element)
}

// popInvokingReactions calls invoke for each element of the current queue and
// removes the queue. A queue that invoke pushes is popped before it returns.
func (s *customElementReactionStack) popInvokingReactions(invoke func(*html.Node)) {
	top := len(*s) - 1
	for _, element := range (*s)[top] {
		invoke(element)
	}
	*s = (*s)[:top]
}

// definitionFor returns the definition for an element's name.
func (r *customElementRegistry) definitionFor(node *html.Node) *customElementDefinition {
	if node.Type != html.ElementNode || node.NamespaceURI() != html.XHTMLNamespaceURI {
		return nil
	}
	return r.byName[node.TagName]
}

// upgrade runs the constructor of element's definition on it, unless that has
// been done. Mirrors CustomElementDefinition::Upgrade
// (core/html/custom/custom_element_definition.cc:202-259).
func (r *customElementRegistry) upgrade(element *html.Node) {
	if r.upgraded[element] {
		return
	}
	r.upgraded[element] = true
	definition := r.definitionFor(element)
	definition.constructionStack = append(definition.constructionStack, element)
	depth := len(definition.constructionStack)
	defer func() { definition.constructionStack = definition.constructionStack[:depth-1] }()
	r.runConstructor(definition, r.ctx.elementProxy(element))
}

// runConstructor runs the definition's constructor, which must return want
// when that is not nil, and reports what it throws
// (ScriptCustomElementDefinition::RunConstructor and CallConstructor,
// bindings/core/v8/script_custom_element_definition.cc:122-200). It returns
// nil when it failed.
func (r *customElementRegistry) runConstructor(definition *customElementDefinition, want goja.Value) *goja.Object {
	// Not vm.New, which panics with a stack overflow: in Chrome that is a
	// RangeError, reported as any other.
	construct, _ := goja.AssertConstructor(definition.constructor)
	result, err := construct(nil)
	if err == nil && want != nil && !result.SameAs(want) {
		err = errors.New("TypeError: custom element constructors must call super() first and must not return a different object")
	}
	if err != nil {
		var interrupted *goja.InterruptedError
		if errors.As(err, &interrupted) {
			panic(interrupted)
		}
		r.reportException(err)
		return nil
	}
	return result
}

func (r *customElementRegistry) reportException(err error) {
	if r.ctx.engine != nil {
		r.ctx.engine.reportException(err)
	}
}

// constructorResultError is why createElement cannot return element, "" when
// it can. Mirrors CustomElementDefinition::CheckConstructorResult
// (core/html/custom/custom_element_definition.cc:49-100).
func (r *customElementRegistry) constructorResultError(definition *customElementDefinition, element *html.Node) string {
	switch {
	case element == nil || element.Type != html.ElementNode || element.NamespaceURI() != html.XHTMLNamespaceURI:
		return "TypeError: The result must implement HTMLElement interface"
	case len(element.Attributes) != 0:
		return "NotSupportedError: The result must not have attributes"
	case len(element.Children) != 0:
		return "NotSupportedError: The result must not have children"
	case element.Parent != nil:
		return "NotSupportedError: The result must not have a parent"
	case element.TagName != definition.name:
		return "NotSupportedError: The result must have the same localName"
	}
	return ""
}

// createElement returns a new element of a defined name, which its
// constructor makes; nil when tag has no definition. When the constructor
// fails it is an element that is not upgraded. Mirrors
// ScriptCustomElementDefinition::CreateAutonomousCustomElementSync
// (bindings/core/v8/script_custom_element_definition.cc:73-119).
func (r *customElementRegistry) createElement(tag string) goja.Value {
	definition := r.byName[tag]
	if definition == nil {
		return nil
	}
	if result := r.runConstructor(definition, nil); result != nil {
		message := r.constructorResultError(definition, r.ctx.unwrapNode(result))
		if message == "" {
			return result
		}
		r.reportException(errors.New(message))
	}
	failed := newElementNode(tag)
	r.upgraded[failed] = true
	return r.ctx.elementProxy(failed)
}

// htmlConstructor is the HTMLElement constructor, which works as the super()
// of a defined constructor only: it returns the element being upgraded, or
// makes one, with the prototype of that constructor. Mirrors
// V8HTMLConstructor::HtmlConstructor (bindings/core/v8/
// v8_html_constructor.cc:31-172).
func (r *customElementRegistry) htmlConstructor(call goja.ConstructorCall) *goja.Object {
	vm := r.ctx.vm
	definition := r.byConstructor[call.NewTarget]
	if call.NewTarget == nil || definition == nil {
		panic(vm.NewTypeError("Illegal constructor"))
	}
	var element *html.Node
	if top := len(definition.constructionStack) - 1; top < 0 {
		element = newElementNode(definition.name)
		r.upgraded[element] = true
	} else {
		element = definition.constructionStack[top]
		if element == nil {
			panic(vm.NewTypeError("This instance is already constructed"))
		}
		definition.constructionStack[top] = nil
	}
	wrapper := r.ctx.elementProxy(element).ToObject(vm)
	if prototype, ok := call.NewTarget.Get("prototype").(*goja.Object); ok {
		if err := wrapper.SetPrototype(prototype); err != nil {
			panic(err)
		}
	}
	return wrapper
}
