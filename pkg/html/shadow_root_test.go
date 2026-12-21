package html

import (
	"slices"
	"testing"
)

const (
	errAttachUnsupported  = "This element does not support attachShadow"
	errAttachAlreadyHosts = "Shadow root cannot be created on a host which already hosts a shadow tree."
)

// attachOpenShadow attaches an open shadow root to host as script would.
func attachOpenShadow(t testing.TB, doc *Document, host *Node) *ShadowRoot {
	t.Helper()
	root, msg := doc.AttachShadow(host, ShadowRootInit{Mode: "open"})
	if root == nil {
		t.Fatalf("AttachShadow(<%s>) failed: %q", host.TagName, msg)
	}
	return root
}

// attachDeclarativeShadow attaches a declarative shadow root of the given
// shadowrootmode to host, as the parser would for a <template>.
func attachDeclarativeShadow(doc *Document, host *Node, mode string) bool {
	return doc.AttachDeclarativeShadowRoot(host, mode, false, SlotAssignmentModeNamed, false, false)
}

// appendElement appends a new <tag id=id> to parent, which may be a shadow
// root's node.
func appendElement(parent *Node, tag, id string) *Node {
	e := &Node{Type: ElementNode, TagName: tag, Attributes: map[string]string{"id": id}}
	parent.AddChild(e)
	return e
}

// Element::attachShadow succeeds on a valid shadow host name and on a valid
// custom element name (Element::CanAttachShadowRoot, core/dom/element.cc:
// 7505-7518 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The root is a node
// of its own tree scope: its parent is null and it is not one of the host's
// children (ShadowRoot, core/dom/shadow_root.h:59-84 @ the same SHA).
func TestAttachShadowOnValidHost(t *testing.T) {
	doc := editingTestDoc(t, `<div id=h>a<b>b</b></div><span id=h2></span><x-foo id=h3></x-foo>`)
	for _, id := range []string{"h", "h2", "h3"} {
		host := doc.Root.ElementByID(id)
		children := slices.Clone(host.Children)
		root, msg := doc.AttachShadow(host, ShadowRootInit{Mode: "open"})
		if root == nil || msg != "" {
			t.Fatalf("#%s: AttachShadow = %v, %q; want a root and no error", id, root, msg)
		}
		if host.GetShadowRoot() != root || root.Host() != host {
			t.Errorf("#%s: host.GetShadowRoot() = %p, root.Host() = %p; want %p and %p", id, host.GetShadowRoot(), root.Host(), root, host)
		}
		node := root.RootNode()
		if node == nil || node.Type != ShadowRootNode || !node.IsShadowRoot() || node.AsShadowRoot() != root {
			t.Fatalf("#%s: root.RootNode() = %+v, want the ShadowRootNode of the root", id, node)
		}
		if !node.IsDocumentFragment() {
			t.Errorf("#%s: a shadow root is a DocumentFragment", id)
		}
		if node.Parent != nil {
			t.Errorf("#%s: the shadow root's parent is %v, want nil", id, node.Parent)
		}
		if !slices.Equal(host.Children, children) {
			t.Errorf("#%s: attaching changed host.Children", id)
		}
		if host.AsShadowRoot() != nil || node.GetShadowRoot() != nil {
			t.Errorf("#%s: the host is not a shadow root and the root is not a host", id)
		}
		if !root.IsOpen() || root.GetMode() != ShadowRootModeOpen || root.IsUserAgent() {
			t.Errorf("#%s: mode = %v, want open", id, root.GetMode())
		}
		if !root.IsNamedSlotting() || root.IsManualSlotting() || root.GetSlotAssignmentMode() != SlotAssignmentModeNamed {
			t.Errorf("#%s: slot assignment mode = %v, want named", id, root.GetSlotAssignmentMode())
		}
		if root.IsDeclarativeShadowRoot() || root.DelegatesFocus() || root.Serializable() || root.Clonable() {
			t.Errorf("#%s: a default root is not declarative, focus delegating, serializable or clonable", id)
		}
		if host.OpenShadowRoot() != root || host.AuthorShadowRoot() != root {
			t.Errorf("#%s: OpenShadowRoot / AuthorShadowRoot do not return the open root", id)
		}
	}
}

// The ShadowRootInit members reach the root (Element::attachShadow,
// core/dom/element.cc:7585-7609, and AttachShadowRootInternal, :7779-7799 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and a closed root is not the
// element's open root (Element::OpenShadowRoot, :7829-7832 @ the same SHA).
func TestAttachShadowInit(t *testing.T) {
	doc := editingTestDoc(t, `<div id=h></div>`)
	host := doc.Root.ElementByID("h")
	root, msg := doc.AttachShadow(host, ShadowRootInit{
		Mode: "closed", DelegatesFocus: true, SlotAssignment: SlotAssignmentModeManual, Serializable: true, Clonable: true,
	})
	if root == nil {
		t.Fatalf("AttachShadow failed: %q", msg)
	}
	if root.GetMode() != ShadowRootModeClosed || root.IsOpen() {
		t.Errorf("mode = %v, want closed", root.GetMode())
	}
	if !root.IsManualSlotting() || root.IsNamedSlotting() {
		t.Error("slot assignment mode is not manual")
	}
	if !root.DelegatesFocus() || !root.Serializable() || !root.Clonable() {
		t.Error("delegatesFocus, serializable and clonable did not reach the root")
	}
	if host.OpenShadowRoot() != nil {
		t.Error("OpenShadowRoot() returns a closed root")
	}
	if host.AuthorShadowRoot() != root || host.GetShadowRoot() != root {
		t.Error("AuthorShadowRoot / GetShadowRoot do not return the closed root")
	}
}

// attachShadow throws NotSupportedError with Blink's message on an element
// that is neither a valid shadow host name nor a valid custom element name
// (Element::ErrorMessageForAttachShadow, core/dom/element.cc:7520-7583 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestAttachShadowOnInvalidHost(t *testing.T) {
	doc := editingTestDoc(t, `<img id=i><select id=s></select><a id=a></a><font-face id=f></font-face>`)
	for _, id := range []string{"i", "s", "a", "f"} {
		host := doc.Root.ElementByID(id)
		root, msg := doc.AttachShadow(host, ShadowRootInit{Mode: "open"})
		if root != nil || msg != errAttachUnsupported {
			t.Errorf("#%s: AttachShadow = %v, %q; want nil, %q", id, root, msg, errAttachUnsupported)
		}
		if host.GetShadowRoot() != nil {
			t.Errorf("#%s: a failed attach left a shadow root", id)
		}
		if host.CanAttachShadowRoot() {
			t.Errorf("#%s: CanAttachShadowRoot() = true", id)
		}
	}
}

func TestIsValidShadowHostName(t *testing.T) {
	valid := []string{"article", "aside", "blockquote", "body", "div", "footer", "h1", "h2", "h3", "h4", "h5",
		"h6", "header", "nav", "main", "p", "section", "span"}
	for _, name := range valid {
		if !IsValidShadowHostName(name) {
			t.Errorf("IsValidShadowHostName(%q) = false", name)
		}
	}
	for _, name := range []string{"img", "a", "select", "ul", "table", "html", "DIV", ""} {
		if IsValidShadowHostName(name) {
			t.Errorf("IsValidShadowHostName(%q) = true", name)
		}
	}
}

// A valid custom element name can host a shadow root only in the HTML
// namespace, where the element is a custom element (CustomElement::
// ShouldCreateCustomElement, core/html/custom/custom_element.cc:91-94 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A valid shadow host name is not
// namespace checked: ShadowRootNamespaceCheck is off at that SHA
// (Element::CanAttachShadowRoot, core/dom/element.cc:7505-7518 @ the same
// SHA). Only an element can host one at all.
func TestCanAttachShadowRootNamespace(t *testing.T) {
	custom := &Node{Type: ElementNode, TagName: "x-foo"}
	if !custom.CanAttachShadowRoot() {
		t.Error("an HTML <x-foo> cannot attach a shadow root")
	}
	custom.SetNamespaceURI(SVGNamespaceURI)
	if custom.CanAttachShadowRoot() {
		t.Error("an SVG <x-foo> can attach a shadow root")
	}
	div := &Node{Type: ElementNode, TagName: "div"}
	div.SetNamespaceURI(SVGNamespaceURI)
	if !div.CanAttachShadowRoot() {
		t.Error("an SVG <div> cannot attach a shadow root")
	}
	if (&Node{Type: DocumentFragmentNode, TagName: "div"}).CanAttachShadowRoot() {
		t.Error("a node that is not an element can attach a shadow root")
	}
}

// A second attachShadow fails (Element::ErrorMessageForAttachShadow,
// core/dom/element.cc:7566-7581 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestAttachShadowTwiceFails(t *testing.T) {
	doc := editingTestDoc(t, `<div id=h></div>`)
	host := doc.Root.ElementByID("h")
	first := attachOpenShadow(t, doc, host)
	for _, mode := range []string{"open", "closed"} {
		root, msg := doc.AttachShadow(host, ShadowRootInit{Mode: mode})
		if root != nil || msg != errAttachAlreadyHosts {
			t.Errorf("second AttachShadow(%s) = %v, %q; want nil, %q", mode, root, msg, errAttachAlreadyHosts)
		}
	}
	if host.GetShadowRoot() != first {
		t.Error("a failed attach replaced the shadow root")
	}
}

// attachShadow over a declarative shadow root of the same mode removes the
// root's children and returns that root, no longer declarative, so a third
// call fails (Element::AttachShadowRootInternal, core/dom/element.cc:
// 7770-7777, and Element::attachShadow, :7649-7674 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestAttachShadowOverDeclarativeRoot(t *testing.T) {
	doc := editingTestDoc(t, `<div id=h>light</div>`)
	host := doc.Root.ElementByID("h")
	if !attachDeclarativeShadow(doc, host, "open") {
		t.Fatal("AttachDeclarativeShadowRoot failed")
	}
	declarative := host.GetShadowRoot()
	if declarative == nil || !declarative.IsDeclarativeShadowRoot() || !declarative.IsOpen() {
		t.Fatalf("declarative root = %+v, want an open declarative root", declarative)
	}
	child := appendElement(declarative.RootNode(), "p", "in-shadow")
	light := slices.Clone(host.Children)

	// A second declarative root is refused.
	if attachDeclarativeShadow(doc, host, "open") {
		t.Error("a second declarative shadow root attached")
	}
	const second = "A second declarative shadow root cannot be created on a host."
	if _, msg := host.ErrorMessageForAttachShadow("open", true); msg != second {
		t.Errorf("ErrorMessageForAttachShadow(open, declarative) = %q, want %q", msg, second)
	}

	root, msg := doc.AttachShadow(host, ShadowRootInit{Mode: "open"})
	if root != declarative || msg != "" {
		t.Fatalf("AttachShadow over a declarative root = %p, %q; want the same root %p", root, msg, declarative)
	}
	if len(root.RootNode().Children) != 0 || child.Parent != nil {
		t.Errorf("the declarative root keeps %d children; its old child's parent is %v", len(root.RootNode().Children), child.Parent)
	}
	if root.IsDeclarativeShadowRoot() {
		t.Error("the root is still declarative after attachShadow")
	}
	if !slices.Equal(host.Children, light) {
		t.Error("attachShadow over a declarative root changed host.Children")
	}
	if again, msg := doc.AttachShadow(host, ShadowRootInit{Mode: "open"}); again != nil || msg != errAttachAlreadyHosts {
		t.Errorf("third AttachShadow = %v, %q; want nil, %q", again, msg, errAttachAlreadyHosts)
	}
}

// attachShadow over a declarative shadow root of another mode fails and
// leaves the root alone (Element::attachShadow, core/dom/element.cc:
// 7649-7661 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestAttachShadowModeMismatch(t *testing.T) {
	doc := editingTestDoc(t, `<div id=h></div>`)
	host := doc.Root.ElementByID("h")
	if !attachDeclarativeShadow(doc, host, "closed") {
		t.Fatal("AttachDeclarativeShadowRoot failed")
	}
	declarative := host.GetShadowRoot()
	if declarative == nil {
		t.Fatal("no declarative root")
	}
	child := appendElement(declarative.RootNode(), "p", "in-shadow")

	const want = "The requested mode does not match the existing declarative shadow root's mode"
	root, msg := doc.AttachShadow(host, ShadowRootInit{Mode: "open"})
	if root != nil || msg != want {
		t.Errorf("AttachShadow(open) over a closed declarative root = %v, %q; want nil, %q", root, msg, want)
	}
	if host.GetShadowRoot() != declarative || !declarative.IsDeclarativeShadowRoot() || child.Parent != declarative.RootNode() {
		t.Error("the failed attach changed the declarative root")
	}
}

// The shadowrootmode attribute's value compares ASCII case-insensitively, an
// invalid one is refused, and so is a declarative attach on an element that
// cannot host a root (Element::ErrorMessageForAttachShadow,
// core/dom/element.cc:7538-7564 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// attachShadow's mode is an IDL enum, so Blink CHECKs that an invalid mode is
// declarative; AttachShadow reports the same message.
func TestErrorMessageForAttachShadowMode(t *testing.T) {
	const invalid = `Invalid declarative shadowrootmode attribute value. Valid values are "open" and "closed".`
	for mode, want := range map[string]ShadowRootMode{"open": ShadowRootModeOpen, "OPEN": ShadowRootModeOpen,
		"closed": ShadowRootModeClosed, "Closed": ShadowRootModeClosed} {
		doc := editingTestDoc(t, `<div id=h></div>`)
		host := doc.Root.ElementByID("h")
		if !attachDeclarativeShadow(doc, host, mode) || host.GetShadowRoot() == nil || host.GetShadowRoot().GetMode() != want {
			t.Errorf("shadowrootmode=%q: root = %+v, want one of mode %v", mode, host.GetShadowRoot(), want)
		}
	}

	doc := editingTestDoc(t, `<div id=h></div><img id=i>`)
	host := doc.Root.ElementByID("h")
	// U+017F folds to "s" under Unicode case folding, not under ASCII's.
	for _, mode := range []string{"bogus", "", "clo\u017fed"} {
		if _, msg := host.ErrorMessageForAttachShadow(mode, true); msg != invalid {
			t.Errorf("ErrorMessageForAttachShadow(%q, declarative) = %q, want %q", mode, msg, invalid)
		}
		if attachDeclarativeShadow(doc, host, mode) || host.GetShadowRoot() != nil {
			t.Errorf("a declarative shadow root with shadowrootmode=%q attached", mode)
		}
		if root, msg := doc.AttachShadow(host, ShadowRootInit{Mode: mode}); root != nil || msg != invalid {
			t.Errorf("AttachShadow(mode %q) = %v, %q; want nil, %q", mode, root, msg, invalid)
		}
	}
	img := doc.Root.ElementByID("i")
	if attachDeclarativeShadow(doc, img, "open") || img.GetShadowRoot() != nil {
		t.Error("a declarative shadow root attached to <img>")
	}
}

// A user-agent shadow root attaches to any element, once
// (Element::EnsureUserAgentShadowRoot, core/dom/element.cc:7856-7865, and
// the accessors at :7829-7854 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// Node::IsInUserAgentShadowRoot, core/dom/shadow_root.h:264-266 @ the same
// SHA).
func TestEnsureUserAgentShadowRoot(t *testing.T) {
	doc := editingTestDoc(t, `<img id=i>`)
	img := doc.Root.ElementByID("i")
	root := doc.EnsureUserAgentShadowRoot(img, SlotAssignmentModeNamed)
	if root == nil {
		t.Fatal("EnsureUserAgentShadowRoot returned nil")
	}
	if !root.IsUserAgent() || root.GetMode() != ShadowRootModeUserAgent || root.IsOpen() {
		t.Errorf("mode = %v, want user-agent", root.GetMode())
	}
	if again := doc.EnsureUserAgentShadowRoot(img, SlotAssignmentModeNamed); again != root {
		t.Error("a second EnsureUserAgentShadowRoot made another root")
	}
	if img.UserAgentShadowRoot() != root || img.GetShadowRoot() != root {
		t.Error("UserAgentShadowRoot / GetShadowRoot do not return the root")
	}
	if img.AuthorShadowRoot() != nil || img.OpenShadowRoot() != nil {
		t.Error("a user-agent root is reported as an author or open root")
	}
	inside := appendElement(root.RootNode(), "span", "alt")
	if !inside.IsInUserAgentShadowRoot() {
		t.Error("IsInUserAgentShadowRoot() = false inside a user-agent shadow tree")
	}
	if img.IsInUserAgentShadowRoot() {
		t.Error("IsInUserAgentShadowRoot() = true for the host")
	}

	// Element::CreateUserAgentShadowRoot (core/dom/element.cc:7738-7742 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) is what an element that
	// always has a root calls, as SVGUseElement's constructor does.
	use := appendElement(img.Parent, "use", "u")
	if created := doc.CreateUserAgentShadowRoot(use, SlotAssignmentModeManual); created == nil ||
		!created.IsUserAgent() || !created.IsManualSlotting() || use.UserAgentShadowRoot() != created {
		t.Errorf("CreateUserAgentShadowRoot = %+v, want the element's manual-slotting user-agent root", created)
	}

	// A host that has a root keeps it: Blink asserts there is none
	// (DCHECK(!GetShadowRoot()), core/dom/element.cc:7739 and :6626 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	div := appendElement(img.Parent, "div", "author")
	author := attachOpenShadow(t, doc, div)
	kept := appendElement(author.RootNode(), "p", "kept")
	if got := doc.EnsureUserAgentShadowRoot(div, SlotAssignmentModeNamed); got != nil {
		t.Errorf("EnsureUserAgentShadowRoot on a host with an author root = %+v, want nil", got)
	}
	if got := doc.CreateUserAgentShadowRoot(div, SlotAssignmentModeNamed); got != nil {
		t.Errorf("CreateUserAgentShadowRoot on a host with a root = %+v, want nil", got)
	}
	if div.GetShadowRoot() != author || kept.Parent != author.RootNode() {
		t.Error("a user-agent attach replaced or emptied the author's shadow root")
	}

	// Only an element hosts a shadow root: these are Element's methods in
	// Blink. A shadow root's node in particular keeps being its own root.
	kept.AppendText("text")
	for _, node := range []*Node{author.RootNode(), kept.Children[0]} {
		if got := doc.CreateUserAgentShadowRoot(node, SlotAssignmentModeNamed); got != nil {
			t.Errorf("CreateUserAgentShadowRoot on a node of type %v = %+v, want nil", node.Type, got)
		}
		if got := doc.EnsureUserAgentShadowRoot(node, SlotAssignmentModeNamed); got != nil {
			t.Errorf("EnsureUserAgentShadowRoot on a node of type %v = %+v, want nil", node.Type, got)
		}
	}
	if author.RootNode().AsShadowRoot() != author {
		t.Error("a user-agent attach on a shadow root's node replaced the shadow root it is")
	}
}

// nestedShadowDocument builds
//
//	<div id=outer> light: <i id=light>
//	  #shadow-root: <div id=inner> light: <b id=inner-light>
//	                  #shadow-root: <p id=deep>
//	                <span id=sibling>
type nestedShadowDocument struct {
	doc                                            *Document
	outer, light, inner, innerLight, deep, sibling *Node
	outerRoot, innerRoot                           *ShadowRoot
}

func newNestedShadowDocument(t *testing.T) *nestedShadowDocument {
	t.Helper()
	d := &nestedShadowDocument{doc: editingTestDoc(t, `<div id=outer><i id=light></i></div>`)}
	d.outer = d.doc.Root.ElementByID("outer")
	d.light = d.doc.Root.ElementByID("light")
	d.outerRoot = attachOpenShadow(t, d.doc, d.outer)
	d.inner = appendElement(d.outerRoot.RootNode(), "div", "inner")
	d.sibling = appendElement(d.outerRoot.RootNode(), "span", "sibling")
	d.innerLight = appendElement(d.inner, "b", "inner-light")
	d.innerRoot = attachOpenShadow(t, d.doc, d.inner)
	d.deep = appendElement(d.innerRoot.RootNode(), "p", "deep")
	return d
}

// Node::ContainingShadowRoot, OwnerShadowHost, ParentElementShadowRoot,
// IsChildOfShadowHost and ParentOrShadowHostElement over nested shadow trees
// (core/dom/node.cc:2109-2163 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A
// shadow root's child has the host as its parent-or-host element, and the
// document element has none: the document is not an element.
func TestShadowTreeNavigation(t *testing.T) {
	d := newNestedShadowDocument(t)
	body := d.outer.Parent
	html := body.Parent
	if html.TagName != "html" || html.Parent != d.doc.Root {
		t.Fatalf("unexpected document shape: <%s> under <%s>", html.TagName, html.Parent.TagName)
	}
	for _, c := range []struct {
		name                string
		node                *Node
		containing          *ShadowRoot
		host                *Node
		parentOrHost        *Node
		parentOrHostElement *Node
		parentRoot          *ShadowRoot
	}{
		{"html", html, nil, nil, d.doc.Root, nil, nil},
		{"outer", d.outer, nil, nil, body, body, nil},
		{"light", d.light, nil, nil, d.outer, d.outer, d.outerRoot},
		{"outer root", d.outerRoot.RootNode(), d.outerRoot, d.outer, d.outer, d.outer, nil},
		{"inner", d.inner, d.outerRoot, d.outer, d.outerRoot.RootNode(), d.outer, nil},
		{"sibling", d.sibling, d.outerRoot, d.outer, d.outerRoot.RootNode(), d.outer, nil},
		{"inner light", d.innerLight, d.outerRoot, d.outer, d.inner, d.inner, d.innerRoot},
		{"inner root", d.innerRoot.RootNode(), d.innerRoot, d.inner, d.inner, d.inner, nil},
		{"deep", d.deep, d.innerRoot, d.inner, d.innerRoot.RootNode(), d.inner, nil},
	} {
		if got := c.node.ContainingShadowRoot(); got != c.containing {
			t.Errorf("%s: ContainingShadowRoot() = %p, want %p", c.name, got, c.containing)
		}
		if got := c.node.OwnerShadowHost(); got != c.host {
			t.Errorf("%s: OwnerShadowHost() = %v, want %v", c.name, got, c.host)
		}
		if got := c.node.IsInShadowTree(); got != (c.containing != nil) {
			t.Errorf("%s: IsInShadowTree() = %v", c.name, got)
		}
		if got := c.node.ParentOrShadowHostNode(); got != c.parentOrHost {
			t.Errorf("%s: ParentOrShadowHostNode() = %v, want %v", c.name, got, c.parentOrHost)
		}
		if got := c.node.ParentOrShadowHostElement(); got != c.parentOrHostElement {
			t.Errorf("%s: ParentOrShadowHostElement() = %v, want %v", c.name, got, c.parentOrHostElement)
		}
		if got := c.node.ParentElementShadowRoot(); got != c.parentRoot {
			t.Errorf("%s: ParentElementShadowRoot() = %p, want %p", c.name, got, c.parentRoot)
		}
		if got := c.node.IsChildOfShadowHost(); got != (c.parentRoot != nil) {
			t.Errorf("%s: IsChildOfShadowHost() = %v", c.name, got)
		}
		if c.node.IsInUserAgentShadowRoot() {
			t.Errorf("%s: IsInUserAgentShadowRoot() = true in an author tree", c.name)
		}
	}
}

// Node::IsShadowIncludingInclusiveAncestorOf crosses shadow boundaries, which
// Node::contains does not (core/dom/node.cc:1841-1868 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestIsShadowIncludingInclusiveAncestorOf(t *testing.T) {
	d := newNestedShadowDocument(t)
	for _, c := range []struct {
		name            string
		ancestor, other *Node
		want            bool
	}{
		{"self", d.deep, d.deep, true},
		{"host of the tree", d.inner, d.deep, true},
		{"host two trees up", d.outer, d.deep, true},
		{"document", d.doc.Root, d.deep, true},
		{"shadow root of the tree", d.innerRoot.RootNode(), d.deep, true},
		{"outer shadow root", d.outerRoot.RootNode(), d.deep, true},
		{"light child", d.outer, d.light, true},
		{"sibling in the shadow tree", d.sibling, d.deep, false},
		{"host's light child", d.light, d.inner, false},
		{"descendant", d.deep, d.outer, false},
	} {
		if got := c.ancestor.IsShadowIncludingInclusiveAncestorOf(c.other); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	if d.outer.Contains(d.deep) {
		t.Error("Contains crosses a shadow boundary")
	}
}

// Document.ShadowRoots lists the connected shadow roots in shadow-including
// tree order: a host's root comes before the roots in its shadow tree, and
// those before the roots under its light children. No Blink analog: Blink
// reaches a shadow root that needs work through dirty bits.
func TestDocumentShadowRoots(t *testing.T) {
	doc := editingTestDoc(t, `<div></div>`)
	if got := doc.ShadowRoots(); len(got) != 0 {
		t.Errorf("a document without shadow roots reports %d", len(got))
	}
	detached := &Node{Type: ElementNode, TagName: "div"}
	detachedRoot := attachOpenShadow(t, doc, detached)
	if got := doc.ShadowRoots(); len(got) != 0 {
		t.Errorf("a detached host's root is listed: %d roots", len(got))
	}
	// A host moved into the document, whichever document it was attached
	// through, is listed there.
	other := editingTestDoc(t, `<div id=d></div>`)
	other.Root.ElementByID("d").AddChild(detached)
	if got := other.ShadowRoots(); !slices.Equal(got, []*ShadowRoot{detachedRoot}) {
		t.Errorf("after inserting the host: ShadowRoots() = %v, want its root", got)
	}
	if got := detachedRoot.GetDocument(); got != other {
		t.Errorf("after inserting the host: the root's document = %p, want the document it is in", got)
	}

	d := newNestedShadowDocument(t)
	lightRoot := attachOpenShadow(t, d.doc, appendElement(d.light, "span", "light-host"))
	got := d.doc.ShadowRoots()
	want := []*ShadowRoot{d.outerRoot, d.innerRoot, lightRoot}
	if !slices.Equal(got, want) {
		t.Errorf("ShadowRoots() = %v, want %v", got, want)
	}

	d.outer.Parent.RemoveChild(d.outer)
	if got := d.doc.ShadowRoots(); len(got) != 0 {
		t.Errorf("after removing the host: %d connected roots, want 0", len(got))
	}
}

// Attaching a shadow root takes the host's children out of the flat tree,
// which cancels their running CSS animations (Element::
// CreateAndAttachShadowRoot calls RemovedFromFlatTree on every child of a
// host in an active document, core/dom/element.cc:6630-6640 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The host keeps its own.
func TestAttachShadowCancelsHostChildAnimations(t *testing.T) {
	d := newModelDocument()
	child := appendElement(d.div, "span", "child")
	grandchild := appendElement(child, "b", "grandchild")
	onHost := d.runningOn(d.div, "host")
	onChild := d.runningOn(child, "child")
	onGrandchild := d.runningOn(grandchild, "grandchild")
	child.HasDisplayedStyle = true
	d.frame(1)

	root := attachOpenShadow(t, d.Document, d.div)
	for _, a := range []*CSSAnimation{onChild, onGrandchild} {
		wantPlayState(t, &a.Animation, AnimationPlayStateIdle)
	}
	wantPlayState(t, &onHost.Animation, AnimationPlayStateRunning)
	if child.HasDisplayedStyle {
		t.Error("the host's child keeps its displayed style")
	}
	if got := child.GetAnimations(); len(got) != 0 {
		t.Errorf("the host's child keeps %d animations", len(got))
	}

	// A host inside a shadow tree is in the document too.
	inner := appendElement(root.RootNode(), "div", "inner")
	innerChild := appendElement(inner, "span", "inner-child")
	onInnerChild := d.runningOn(innerChild, "inner-child")
	attachOpenShadow(t, d.Document, inner)
	wantPlayState(t, &onInnerChild.Animation, AnimationPlayStateIdle)
}

// document.getAnimations() lists the animations of the document's own tree
// scope: a shadow tree's element is connected but in another scope
// (DocumentAnimations::GetAnimationsTargetingTreeScope,
// core/animation/document_animations.cc:419-422 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestDocumentGetAnimationsSkipsShadowTrees(t *testing.T) {
	d := newModelDocument()
	root := attachOpenShadow(t, d.Document, d.div)
	inShadow := appendElement(root.RootNode(), "span", "in-shadow")
	onHost := d.runningOn(d.div, "host")
	d.runningOn(inShadow, "shadow")
	d.frame(1)

	got := d.GetAnimations()
	if len(got) != 1 || got[0] != &onHost.Animation {
		t.Errorf("Document.GetAnimations() returned %d animations, want the host's only", len(got))
	}
	if got := inShadow.GetAnimations(); len(got) != 1 {
		t.Errorf("the shadow tree element's GetAnimations() returned %d animations, want 1", len(got))
	}
}

// A document without a root has no connected element, so it lists no
// animation: a detached target is in no tree scope, and neither is the
// document.
func TestDocumentGetAnimationsWithoutRoot(t *testing.T) {
	d := newModelDocument()
	d.runningOn(&Node{Type: ElementNode, TagName: "div"}, "detached")
	d.frame(1)
	if got := d.GetAnimations(); len(got) != 0 {
		t.Errorf("Document.GetAnimations() returned %d animations for a detached target, want 0", len(got))
	}
	d.Root = nil
	if got := d.GetAnimations(); len(got) != 0 {
		t.Errorf("a rootless document's GetAnimations() returned %d animations, want 0", len(got))
	}
}

// Removing a host runs the removal steps in its shadow tree too
// (ContainerNode::NotifyNodeRemoved recurses into each shadow root,
// core/dom/container_node.cc:1408-1424 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and so does forgetting the
// document's stored styles.
func TestRemovedHostCancelsShadowTreeAnimations(t *testing.T) {
	d := newModelDocument()
	root := attachOpenShadow(t, d.Document, d.div)
	inShadow := appendElement(root.RootNode(), "span", "in-shadow")
	inShadow.ComputedStyle = "style"
	animation := d.runningOn(inShadow, "a")
	d.frame(1)

	d.ForgetComputedStyles()
	if inShadow.ComputedStyle != nil {
		t.Error("ForgetComputedStyles keeps the style of a shadow tree's element")
	}

	inShadow.ComputedStyle = "style"
	d.Root.RemoveChild(d.div)
	wantPlayState(t, &animation.Animation, AnimationPlayStateIdle)
	if inShadow.ComputedStyle != nil {
		t.Error("the removed host's shadow tree keeps its stored style")
	}
}

// A text control in a shadow tree is connected, so it can be focused and
// selected (Element::Focus returns for a node that is not connected,
// core/dom/element.cc:8305 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// Node::isConnected is shadow-including, core/dom/node.h:814 @ the same SHA).
func TestSelectTextControlInShadowTree(t *testing.T) {
	d := newNestedShadowDocument(t)
	textarea := appendElement(d.innerRoot.RootNode(), "textarea", "ta")
	textarea.AppendText("abc")
	d.doc.SelectTextControl(textarea)
	if d.doc.FocusedElement != textarea || d.doc.Selection == nil || d.doc.Selection.TextControl != textarea {
		t.Errorf("a <textarea> in a shadow tree was not focused and selected: focused %v, selection %+v",
			d.doc.FocusedElement, d.doc.Selection)
	}
	detached := &Node{Type: ElementNode, TagName: "textarea"}
	d.doc.SelectTextControl(detached)
	if d.doc.FocusedElement == detached {
		t.Error("a detached <textarea> was focused")
	}
}

// Removing a host clears the focus of an element in its shadow tree
// (Document::RemoveFocusedElementOfSubtree tests
// IsShadowIncludingInclusiveAncestorOf, core/dom/document.cc:5742 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestNotifyNodeDetachedClearsFocusInShadowTree(t *testing.T) {
	d := newNestedShadowDocument(t)
	d.doc.SetFocusedElement(d.deep)
	if d.doc.FocusedElement != d.deep {
		t.Fatal("could not focus an element in a shadow tree")
	}
	d.doc.NotifyNodeDetached(d.outer)
	if d.doc.FocusedElement != nil {
		t.Error("the focused element of a detached host's shadow tree keeps focus")
	}
}

// Removing a host takes a text control of its shadow tree out of the
// document, so the selection leaves that control's inner editor and
// collapses to where the host was, as it does for a control in the removed
// node's own tree. No Blink analog: there the selection is in the control's
// own user-agent shadow tree, which Range.TextControl stands for.
func TestNotifyNodeDetachedMovesSelectionOutOfTextControlInShadowTree(t *testing.T) {
	d := newNestedShadowDocument(t)
	textarea := appendElement(d.innerRoot.RootNode(), "textarea", "ta")
	d.doc.SelectTextControl(textarea)
	if d.doc.Selection == nil || d.doc.Selection.TextControl != textarea {
		t.Fatalf("could not select a <textarea> in a shadow tree: selection %+v", d.doc.Selection)
	}
	parent, index := d.outer.Parent, d.outer.IndexInParent()
	d.doc.NotifyNodeDetached(d.outer)
	sel := d.doc.Selection
	if sel.TextControl != nil {
		t.Errorf("the selection's text control after its host was removed = %v, want none", sel.TextControl)
	}
	if sel.StartContainer != parent || sel.StartOffset != index || sel.EndContainer != parent || sel.EndOffset != index {
		t.Errorf("the selection after its text control's host was removed = (%v, %d)-(%v, %d), want collapsed at (%v, %d)",
			sel.StartContainer, sel.StartOffset, sel.EndContainer, sel.EndOffset, parent, index)
	}
}

// A shadow root is never a child: InsertBeforeCommon asserts it
// (core/dom/container_node.cc:578 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Inserting one from script
// inserts its children, as for any DocumentFragment, which is the caller's
// job (CollectChildrenAndRemoveFromOldParent, :168-184 @ the same SHA).
func TestShadowRootIsNotInsertable(t *testing.T) {
	doc := editingTestDoc(t, `<div id=h></div><div id=p><i id=ref></i></div>`)
	root := attachOpenShadow(t, doc, doc.Root.ElementByID("h"))
	parent := doc.Root.ElementByID("p")
	ref := doc.Root.ElementByID("ref")

	parent.AddChild(root.RootNode())
	parent.InsertBefore(root.RootNode(), ref)
	parent.InsertBefore(root.RootNode(), nil)
	if len(parent.Children) != 1 || parent.Children[0] != ref {
		t.Errorf("a shadow root was inserted: parent has %d children", len(parent.Children))
	}
	if root.RootNode().Parent != nil {
		t.Error("the shadow root got a parent")
	}
}

// Cloning a host clones its shadow root only when the root is clonable: the
// copy then gets a root with the same mode and members and a deep clone of
// the shadow tree, whether or not the host's own children are cloned
// (Element::Clone step 6, core/dom/element.cc:1144-1213 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCloneNodeShadowRoot(t *testing.T) {
	d := newNestedShadowDocument(t)
	clone := d.outer.CloneNode(true)
	if clone.GetShadowRoot() != nil || clone.TreeScope() != nil {
		t.Error("the clone of a host with a root that is not clonable has a shadow root or a tree scope")
	}
	if len(clone.Children) != 1 || clone.Children[0].TagName != "i" {
		t.Errorf("the clone has %d children, want the host's one light child", len(clone.Children))
	}

	doc := editingTestDoc(t, `<div id=h><i></i></div>`)
	host := doc.Root.ElementByID("h")
	root, msg := doc.AttachShadow(host, ShadowRootInit{Mode: "closed", DelegatesFocus: true,
		SlotAssignment: SlotAssignmentModeManual, Serializable: true, Clonable: true})
	if root == nil {
		t.Fatalf("AttachShadow failed: %q", msg)
	}
	appendElement(appendElement(root.RootNode(), "p", "in-shadow"), "b", "deep")
	for _, deep := range []bool{true, false} {
		clone := host.CloneNode(deep)
		cloned := clone.GetShadowRoot()
		if cloned == nil || cloned == root || cloned.Host() != clone {
			t.Fatalf("deep=%v: the clone's shadow root = %p, want a new root on the clone", deep, cloned)
		}
		if cloned.GetMode() != ShadowRootModeClosed || !cloned.IsManualSlotting() || !cloned.DelegatesFocus() ||
			!cloned.Serializable() || !cloned.Clonable() || cloned.IsDeclarativeShadowRoot() {
			t.Errorf("deep=%v: the cloned root's members differ: %+v", deep, cloned)
		}
		if cloned.GetDocument() != nil {
			t.Errorf("deep=%v: the detached clone's root is in a document", deep)
		}
		tree := cloned.RootNode().Children
		if len(tree) != 1 || tree[0] == root.RootNode().Children[0] || tree[0].TagName != "p" ||
			tree[0].Parent != cloned.RootNode() || len(tree[0].Children) != 1 || tree[0].Children[0].TagName != "b" {
			t.Errorf("deep=%v: the cloned shadow tree is not a deep copy of the original", deep)
		}
		if want := map[bool]int{true: 1, false: 0}[deep]; len(clone.Children) != want {
			t.Errorf("deep=%v: the clone has %d light children, want %d", deep, len(clone.Children), want)
		}
	}

	// A declarative root's clone is declarative.
	doc = editingTestDoc(t, `<div id=h></div>`)
	host = doc.Root.ElementByID("h")
	if !doc.AttachDeclarativeShadowRoot(host, "open", false, SlotAssignmentModeNamed, false, true) {
		t.Fatal("AttachDeclarativeShadowRoot failed")
	}
	if cloned := host.CloneNode(false).GetShadowRoot(); cloned == nil || !cloned.IsDeclarativeShadowRoot() || !cloned.IsOpen() {
		t.Errorf("the clone of a declarative clonable root = %+v, want an open declarative root", cloned)
	}

	// A shadow root itself is not clonable: Node::cloneNode throws
	// NotSupportedError (core/dom/node.cc:1350-1358 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if clone := host.GetShadowRoot().RootNode().CloneNode(true); clone != nil {
		t.Errorf("CloneNode of a shadow root's node = %+v, want nil", clone)
	}
}

// XMLSerializer.serializeToString(shadowRoot) serializes the root's children:
// a shadow root is a DocumentFragment (MarkupAccumulator::
// SerializeNodesWithNamespaces, core/editing/serializers/
// markup_accumulator.cc:698-782 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// The host's serialization does not include its shadow tree.
func TestSerializeShadowRoot(t *testing.T) {
	doc := editingTestDoc(t, `<div id=h><i></i></div>`)
	host := doc.Root.ElementByID("h")
	root := attachOpenShadow(t, doc, host)
	appendElement(root.RootNode(), "p", "x").AppendText("a")

	const want = `<p xmlns="http://www.w3.org/1999/xhtml" id="x">a</p>`
	if got := root.RootNode().SerializeXML(); got != want {
		t.Errorf("SerializeXML(shadow root) = %q, want %q", got, want)
	}
	if got, want := root.RootNode().Serialize(), `<p id="x">a</p>`; got != want {
		t.Errorf("shadow root innerHTML = %q, want %q", got, want)
	}
	if got, want := host.Serialize(), `<i></i>`; got != want {
		t.Errorf("host innerHTML = %q, want %q", got, want)
	}
}

// Document.treeOrder numbers the nodes of shadow trees too, in
// shadow-including tree order (https://dom.spec.whatwg.org/
// #concept-shadow-including-tree-order): a host, then its shadow tree, then
// its children. An animation's composite order compares its owning element's
// position, and the owning element may be in a shadow tree
// (Animation::HasLowerCompositeOrdering, core/animation/animation.cc:975-981
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTreeOrderIsShadowIncluding(t *testing.T) {
	d := newNestedShadowDocument(t)
	order := d.doc.treeOrder()
	nodes := []*Node{d.outer, d.outerRoot.RootNode(), d.inner, d.innerRoot.RootNode(), d.deep, d.innerLight, d.sibling, d.light}
	for i, n := range nodes {
		index, ok := order[n]
		if !ok {
			t.Fatalf("node %d (%s) has no tree order index", i, nodeLabel(n))
		}
		if i > 0 && index <= order[nodes[i-1]] {
			t.Errorf("%s has index %d, not after %s at %d", nodeLabel(n), index, nodeLabel(nodes[i-1]), order[nodes[i-1]])
		}
	}
}
