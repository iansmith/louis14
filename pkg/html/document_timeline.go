package html

import (
	"slices"
	"sort"
	"weak"
)

// DocumentTimeline is the document's default animation timeline: its time is
// the document's AnimationClock. Mirrors Blink DocumentTimeline over
// AnimationTimeline (core/animation/document_timeline.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// core/animation/animation_timeline.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The clock's zero is the
// timeline's zero, so there is no origin time. The document timeline is always
// active and monotonically increasing.
type DocumentTimeline struct {
	document *Document

	// animations is every animation attached to the timeline, in creation
	// order. Mirrors AnimationTimeline::animations_, a set of weak
	// references (core/animation/animation_timeline.h:174 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): an animation lives while its
	// element, script or animationsNeedingUpdate holds it.
	animations []weak.Pointer[Animation]

	// hasHadAnimations is whether an animation was ever attached.
	hasHadAnimations bool

	// animationsNeedingUpdate is the animations ServiceAnimations updates.
	// Mirrors AnimationTimeline::animations_needing_update_.
	animationsNeedingUpdate map[*Animation]struct{}

	// pendingAnimations mirrors Document::GetPendingAnimations().
	pendingAnimations PendingAnimations

	// executionContext is the one the document had when the timeline was
	// made (Document.GetExecutionContext): a document that gets another gets
	// another timeline with it.
	executionContext *ExecutionContext
}

// GetDocument mirrors AnimationTimeline::GetDocument
// (core/animation/animation_timeline.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (t *DocumentTimeline) GetDocument() *Document { return t.document }

// CurrentTime mirrors AnimationTimeline::CurrentTime for a DocumentTimeline:
// document->GetAnimationClock().CurrentTime()
// (core/animation/document_timeline.cc:170 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (t *DocumentTimeline) CurrentTime() AnimationTimeDelta {
	return AnimationTimeDelta(t.document.AnimationClock.CurrentTime().Seconds())
}

// AnimationAttached mirrors AnimationTimeline::AnimationAttached
// (core/animation/animation_timeline.cc:29-34 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (t *DocumentTimeline) AnimationAttached(animation *Animation) {
	t.animations = append(t.animations, weak.Make(animation))
	t.hasHadAnimations = true
	animation.attached = true
}

// AnimationDetached mirrors AnimationTimeline::AnimationDetached
// (core/animation/animation_timeline.cc:36-42 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (t *DocumentTimeline) AnimationDetached(animation *Animation) {
	if i := slices.Index(t.animations, weak.Make(animation)); i >= 0 {
		t.animations = slices.Delete(t.animations, i, i+1)
	}
	delete(t.animationsNeedingUpdate, animation)
	animation.attached = false
}

// SetOutdatedAnimation mirrors AnimationTimeline::SetOutdatedAnimation
// (core/animation/animation_timeline.cc:183-190 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the animation is serviced at the
// next frame. An animation detachUnreachableAnimations dropped is attached
// again.
func (t *DocumentTimeline) SetOutdatedAnimation(animation *Animation) {
	if !animation.attached {
		t.AnimationAttached(animation)
	}
	if t.animationsNeedingUpdate == nil {
		t.animationsNeedingUpdate = make(map[*Animation]struct{})
	}
	t.animationsNeedingUpdate[animation] = struct{}{}
}

// HasHadAnimations reports whether the document has or had an animation. It
// does not depend on when garbage is collected, as the number of
// GetAnimations does.
func (t *DocumentTimeline) HasHadAnimations() bool { return t.hasHadAnimations }

// GetAnimations mirrors AnimationTimeline::GetAnimations()
// (core/animation/animation_timeline.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// It forgets those that are gone.
func (t *DocumentTimeline) GetAnimations() []*Animation {
	animations := make([]*Animation, 0, len(t.animations))
	t.animations = slices.DeleteFunc(t.animations, func(reference weak.Pointer[Animation]) bool {
		animation := reference.Value()
		if animation == nil {
			return true
		}
		animations = append(animations, animation)
		return false
	})
	return animations
}

// ServiceAnimations mirrors AnimationTimeline::ServiceAnimations
// (core/animation/animation_timeline.cc:118-158 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): each animation needing an update
// is updated for reason, in composite order, and leaves the set when
// Animation::Update reports it needs no further servicing. Blink sorts with
// CompareAnimationsOrdering::kPointerOrder (CompareAnimations, :45-52),
// because the order of the owning elements does not affect the result, so no
// tree order is computed here either.
func (t *DocumentTimeline) ServiceAnimations(reason TimingUpdateReason) {
	if len(t.animations) == 0 {
		return
	}
	animations := make([]*Animation, 0, len(t.animationsNeedingUpdate))
	for animation := range t.animationsNeedingUpdate {
		animations = append(animations, animation)
	}
	sort.Slice(animations, func(i, j int) bool {
		return hasLowerCompositeOrdering(animations[i], animations[j], nil)
	})
	for _, animation := range animations {
		if !animation.Update(reason) {
			delete(t.animationsNeedingUpdate, animation)
		}
	}
	t.detachUnreachableAnimations()
}

// AnimationsNeedingUpdateCount mirrors
// AnimationTimeline::AnimationsNeedingUpdateCount
// (core/animation/animation_timeline.cc:86-98 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the animations a later frame
// will move, which leaves out the ones that are not playing.
func (t *DocumentTimeline) AnimationsNeedingUpdateCount() int {
	count := 0
	for animation := range t.animationsNeedingUpdate {
		if animation.PendingInternal() || animation.CalculateAnimationPlayState() == AnimationPlayStateRunning {
			count++
		}
	}
	return count
}

// detachUnreachableAnimations detaches the idle animations with no owning
// element: CSS animations style cancelled, which neither style nor
// getAnimations() can reach again. No Blink analog: there they go once script
// holds none. A script that does hold one and plays it attaches it again
// (SetOutdatedAnimation).
func (t *DocumentTimeline) detachUnreachableAnimations() {
	var unreachable []*Animation
	for _, animation := range t.GetAnimations() {
		if animation.owningElement == nil && animation.CalculateAnimationPlayState() == AnimationPlayStateIdle {
			unreachable = append(unreachable, animation)
		}
	}
	for _, animation := range unreachable {
		t.AnimationDetached(animation)
	}
}

// GetPendingAnimations mirrors Document::GetPendingAnimations()
// (core/dom/document.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (t *DocumentTimeline) GetPendingAnimations() *PendingAnimations {
	return &t.pendingAnimations
}

// enqueueMicrotask returns the document's microtask queue, nil without a
// script engine. A nil timeline has none.
func (t *DocumentTimeline) enqueueMicrotask() func(func()) {
	if t == nil {
		return nil
	}
	return t.document.EnqueueMicrotask
}

// PendingAnimations is the document's animations with a pending play or pause
// task. Mirrors Blink PendingAnimations (core/animation/pending_animations.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// core/animation/pending_animations.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), without the compositor start-time
// synchronization louis14 has no use for.
type PendingAnimations struct {
	pending []*Animation
}

// Add mirrors PendingAnimations::Add
// (core/animation/pending_animations.cc:41-59 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *PendingAnimations) Add(animation *Animation) {
	for _, a := range p.pending {
		if a == animation {
			return
		}
	}
	p.pending = append(p.pending, animation)
}

// Update mirrors PendingAnimations::Update
// (core/animation/pending_animations.cc:62-185 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for animations that do not start
// on a compositor: every pending animation is notified ready at its timeline's
// current time, which commits its pending play or pause task and resolves its
// ready promise. Blink runs it at the end of a frame's lifecycle update;
// louis14's pipelines and script engine call it at their frame boundaries.
func (p *PendingAnimations) Update() {
	animations := p.pending
	p.pending = nil
	for _, animation := range animations {
		if animation.timeline == nil {
			continue
		}
		if animation.PendingInternal() {
			animation.NotifyReady(animation.timeline.CurrentTime())
		}
	}
}

// Timeline mirrors Document::Timeline() (core/dom/document.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the
// document's default timeline.
func (d *Document) Timeline() *DocumentTimeline {
	if d.timeline == nil {
		d.timeline = &DocumentTimeline{document: d, executionContext: &ExecutionContext{}}
	}
	return d.timeline
}

// GetAnimations mirrors DocumentAnimations::getAnimations for the document's
// tree scope, after the caller has updated style
// (core/animation/document_animations.cc:277-291 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :404-426 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the timeline's animations whose
// effect is current or in effect and targets a connected element of the
// document's own tree scope, in composite order. An element of a shadow tree
// is connected but in another scope (:419-422 @ the same SHA); here a node's
// scope is the document's only when the node is connected (Node.TreeScope),
// so the one test covers both of Blink's. A document without a root has no
// scope and no connected element, so it lists nothing.
func (d *Document) GetAnimations() []*Animation {
	scope := d.TreeScope()
	if scope == nil {
		return nil
	}
	var animations []*Animation
	for _, animation := range d.Timeline().GetAnimations() {
		if !animation.effectIsCurrentOrInEffect() {
			continue
		}
		target := animation.owningElement
		if target == nil || target.TreeScope() != scope {
			continue
		}
		animations = append(animations, animation)
	}
	if len(animations) < 2 {
		return animations
	}
	order := d.treeOrder()
	sort.SliceStable(animations, func(i, j int) bool {
		return hasLowerCompositeOrdering(animations[i], animations[j], order)
	})
	return animations
}

// GetAnimations mirrors Element::getAnimations with no subtree option, after
// the caller has updated style (Element::GetAnimationsInternal,
// core/dom/element.cc:774-813 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// the animations targeting the element whose effect is current or in effect,
// in composite order. Blink filters the document's animations by target;
// louis14's only animation objects are the element's CSS transitions and
// animations, so it reads those. A pseudo-element's animations belong to the
// pseudo-element and are not the element's.
func (n *Node) GetAnimations() []*Animation {
	if n.ElementAnimations == nil {
		return nil
	}
	var animations []*Animation
	for _, running := range n.ElementAnimations.Transitions {
		animation := &running.Animation.Animation
		if animation.effectIsCurrentOrInEffect() {
			animations = append(animations, animation)
		}
	}
	for _, running := range n.ElementAnimations.CSSAnimations {
		animation := &running.Animation.Animation
		if animation.effectIsCurrentOrInEffect() {
			animations = append(animations, animation)
		}
	}
	sort.SliceStable(animations, func(i, j int) bool {
		return hasLowerCompositeOrdering(animations[i], animations[j], nil)
	})
	return animations
}

// effectIsCurrentOrInEffect is the getAnimations filter `animation->effect()
// && (effect->IsCurrent() || effect->IsInEffect())`
// (core/animation/document_animations.cc:413-416 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An animation with an unresolved
// current time (idle) is neither.
func (a *Animation) effectIsCurrentOrInEffect() bool {
	if a.content == nil {
		return false
	}
	inheritedTime, ok := a.CurrentTimeInternal()
	if !ok {
		return false
	}
	return a.content.IsCurrent(inheritedTime) || a.content.IsInEffect(inheritedTime)
}

// isConnected reports whether n is in the document's tree or in a shadow
// tree of it, at any depth. Mirrors Node::isConnected() (core/dom/node.h:814
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d *Document) isConnected(n *Node) bool {
	return d.Root.IsShadowIncludingInclusiveAncestorOf(n)
}

// treeOrder numbers the document's nodes, those of its shadow trees
// included, in shadow-including tree order, for comparing the position of
// two owning elements. No Blink analog: Blink compares two nodes directly
// (Node::compareDocumentPosition).
func (d *Document) treeOrder() map[*Node]int {
	order := make(map[*Node]int)
	var walk func(n *Node)
	walk = func(n *Node) {
		order[n] = len(order)
		n.ForEachShadowIncludingChild(walk)
	}
	if d.Root != nil {
		walk(d.Root)
	}
	return order
}

// hasLowerCompositeOrdering mirrors Animation::HasLowerCompositeOrdering in
// tree order (core/animation/animation.cc:948-1040 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): CSS transitions with an owning
// element sort before CSS animations with one, and those before other
// animations. Two of the same class sort by their owning elements'
// originating elements in tree order, then an element before its
// pseudo-elements (::before before ::after); after that two CSS animations
// sort by position in animation-name and two CSS transitions by transition
// generation, then property name. The rest sort by sequence number. A nil
// treeOrder is CompareAnimationsOrdering::kPointerOrder: animations of
// different originating elements sort in an arbitrary stable order, here by
// sequence number, for the callers the element order does not matter to.
func hasLowerCompositeOrdering(animation1, animation2 *Animation, treeOrder map[*Node]int) bool {
	priority1, priority2 := animationPriority(animation1), animationPriority(animation2)
	if priority1 != priority2 {
		return priority1 < priority2
	}
	if priority1 != defaultPriority {
		owningElement1, owningElement2 := animation1.owningElement, animation2.owningElement
		originatingElement1, originatingElement2 := owningElement1.OriginatingElement(), owningElement2.OriginatingElement()
		if originatingElement1 != originatingElement2 {
			if treeOrder == nil {
				return animation1.sequenceNumber < animation2.sequenceNumber
			}
			return treeOrder[originatingElement1] < treeOrder[originatingElement2]
		}
		pseudoPriority1, pseudoPriority2 := convertPseudoIDToPriority(owningElement1), convertPseudoIDToPriority(owningElement2)
		if pseudoPriority1 != pseudoPriority2 {
			return pseudoPriority1 < pseudoPriority2
		}
		if priority1 == cssAnimationPriority {
			index1, index2 := animation1.cssAnimation.animationIndex, animation2.cssAnimation.animationIndex
			if index1 != index2 {
				return index1 < index2
			}
		} else {
			transition1, transition2 := animation1.cssTransition, animation2.cssTransition
			if transition1.transitionGeneration != transition2.transitionGeneration {
				return transition1.transitionGeneration < transition2.transitionGeneration
			}
			if transition1.transitionProperty != transition2.transitionProperty {
				return transition1.transitionProperty < transition2.transitionProperty
			}
		}
	}
	return animation1.sequenceNumber < animation2.sequenceNumber
}

// pseudoPriority mirrors Blink PseudoPriority (core/animation/animation.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for the pseudo-elements louis14
// has nodes for.
type pseudoPriority int

const (
	pseudoPriorityNone pseudoPriority = iota
	pseudoPriorityBefore
	pseudoPriorityOther
	pseudoPriorityAfter
)

// convertPseudoIDToPriority mirrors ConvertPseudoIdtoPriority
// (core/animation/animation.cc:153-183 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for owningElement's pseudo id: an
// element that is not a pseudo-element sorts first, then ::before, other
// pseudo-elements and ::after.
func convertPseudoIDToPriority(owningElement *Node) pseudoPriority {
	if !owningElement.IsPseudoElement() {
		return pseudoPriorityNone
	}
	switch owningElement.TagName {
	case pseudoElementNamePrefix + "before":
		return pseudoPriorityBefore
	case pseudoElementNamePrefix + "after":
		return pseudoPriorityAfter
	}
	return pseudoPriorityOther
}

// animationClassPriority mirrors Animation::AnimationClassPriority
// (core/animation/animation.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type animationClassPriority int

const (
	cssTransitionPriority animationClassPriority = iota
	cssAnimationPriority
	defaultPriority
)

// animationPriority mirrors AnimationPriority
// (core/animation/animation.cc:186-206 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a CSS transition that still has
// its owning element has kCssTransitionPriority, a CSS animation that has
// kCssAnimationPriority.
func animationPriority(animation *Animation) animationClassPriority {
	if animation.owningElement != nil {
		if animation.cssTransition != nil {
			return cssTransitionPriority
		}
		if animation.cssAnimation != nil {
			return cssAnimationPriority
		}
	}
	return defaultPriority
}
