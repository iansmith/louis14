package html

import "sort"

// DocumentTimeline is the document's default animation timeline: its time is
// the document's AnimationClock. Mirrors Blink DocumentTimeline over
// AnimationTimeline (core/animation/document_timeline.h,
// animation_timeline.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The
// clock's zero is the timeline's zero, so there is no origin time. The
// document timeline is always active and monotonically increasing.
type DocumentTimeline struct {
	document *Document

	// animations is every animation attached to the timeline, in creation
	// order. Mirrors AnimationTimeline::animations_.
	animations []*Animation

	// pendingAnimations mirrors Document::GetPendingAnimations().
	pendingAnimations PendingAnimations
}

// CurrentTime mirrors AnimationTimeline::CurrentTime for a DocumentTimeline:
// document->GetAnimationClock().CurrentTime()
// (document_timeline.cc:170 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (t *DocumentTimeline) CurrentTime() AnimationTimeDelta {
	return AnimationTimeDelta(t.document.AnimationClock.CurrentTime().Seconds())
}

// AnimationAttached mirrors AnimationTimeline::AnimationAttached
// (animation_timeline.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (t *DocumentTimeline) AnimationAttached(animation *Animation) {
	t.animations = append(t.animations, animation)
}

// GetAnimations mirrors AnimationTimeline::GetAnimations().
func (t *DocumentTimeline) GetAnimations() []*Animation { return t.animations }

// ServiceAnimations mirrors AnimationTimeline::ServiceAnimations
// (animation_timeline.cc:118-158 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// each animation is updated for reason, in composite order. Blink keeps the
// subset needing an update (animations_needing_update_); louis14 updates
// every attached animation, which is the same for the ones that need none.
func (t *DocumentTimeline) ServiceAnimations(reason TimingUpdateReason) {
	animations := append([]*Animation(nil), t.animations...)
	order := t.document.treeOrder()
	sort.SliceStable(animations, func(i, j int) bool {
		return hasLowerCompositeOrdering(animations[i], animations[j], order)
	})
	for _, animation := range animations {
		animation.Update(reason)
	}
}

// GetPendingAnimations mirrors Document::GetPendingAnimations().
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

// PendingAnimations is the document's animations with a pending play or
// pause task. Mirrors Blink PendingAnimations
// (core/animation/pending_animations.h, pending_animations.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), without the compositor
// start-time synchronization louis14 has no use for.
type PendingAnimations struct {
	pending []*Animation
}

// Add mirrors PendingAnimations::Add (pending_animations.cc:41-59).
func (p *PendingAnimations) Add(animation *Animation) {
	for _, a := range p.pending {
		if a == animation {
			return
		}
	}
	p.pending = append(p.pending, animation)
}

// Update mirrors PendingAnimations::Update (pending_animations.cc:62-185)
// for animations that do not start on a compositor: every pending animation
// is notified ready at its timeline's current time, which commits its
// pending play or pause task and resolves its ready promise. Blink runs it
// at the end of a frame's lifecycle update; louis14's pipelines and script
// engine call it at their frame boundaries.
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

// Timeline mirrors Document::Timeline(): the document's default timeline.
func (d *Document) Timeline() *DocumentTimeline {
	if d.timeline == nil {
		d.timeline = &DocumentTimeline{document: d}
	}
	return d.timeline
}

// GetAnimations mirrors DocumentAnimations::getAnimations for the document's
// tree scope, after the caller has updated style
// (core/animation/document_animations.cc:277-291, :404-426 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the timeline's animations whose
// effect is current or in effect and targets a connected element, in
// composite order.
func (d *Document) GetAnimations() []*Animation {
	var animations []*Animation
	for _, animation := range d.Timeline().GetAnimations() {
		if !animation.effectIsCurrentOrInEffect() {
			continue
		}
		target := animation.owningElement
		if target == nil || !d.isConnected(target) {
			continue
		}
		animations = append(animations, animation)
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
// louis14's only animation objects are the element's CSS animations, so it
// reads those.
func (n *Node) GetAnimations() []*Animation {
	if n.ElementAnimations == nil {
		return nil
	}
	var animations []*Animation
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

// effectIsCurrentOrInEffect is the getAnimations filter
// `animation->effect() && (effect->IsCurrent() || effect->IsInEffect())`
// (document_animations.cc:413-416). An animation with an unresolved current
// time (idle) is neither.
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

// isConnected reports whether n is in the document's tree
// (Node::isConnected).
func (d *Document) isConnected(n *Node) bool {
	for ; n != nil; n = n.Parent {
		if n == d.Root {
			return true
		}
	}
	return false
}

// treeOrder numbers the document's nodes in tree order, for comparing the
// position of two owning elements.
func (d *Document) treeOrder() map[*Node]int {
	order := make(map[*Node]int)
	var walk func(n *Node)
	walk = func(n *Node) {
		order[n] = len(order)
		for _, c := range n.Children {
			walk(c)
		}
	}
	if d.Root != nil {
		walk(d.Root)
	}
	return order
}

// hasLowerCompositeOrdering mirrors Animation::HasLowerCompositeOrdering in
// tree order (animation.cc:948-1040 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): CSS animations with an owning
// element sort before other animations; two of them sort by their owning
// elements' tree order, then by position in animation-name; the rest sort by
// sequence number. treeOrder may be nil when every animation has the same
// owning element. louis14 has no CSS transition or pseudo-element animation
// objects yet, so those branches are absent.
func hasLowerCompositeOrdering(animation1, animation2 *Animation, treeOrder map[*Node]int) bool {
	priority1, priority2 := animationPriority(animation1), animationPriority(animation2)
	if priority1 != priority2 {
		return priority1 < priority2
	}
	if priority1 == cssAnimationPriority {
		owningElement1, owningElement2 := animation1.owningElement, animation2.owningElement
		if owningElement1 != owningElement2 {
			return treeOrder[owningElement1] < treeOrder[owningElement2]
		}
		index1, index2 := animation1.cssAnimation.animationIndex, animation2.cssAnimation.animationIndex
		if index1 != index2 {
			return index1 < index2
		}
	}
	return animation1.sequenceNumber < animation2.sequenceNumber
}

// animationClassPriority mirrors Animation::AnimationClassPriority
// (animation.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type animationClassPriority int

const (
	cssTransitionPriority animationClassPriority = iota
	cssAnimationPriority
	defaultPriority
)

// animationPriority mirrors AnimationPriority (animation.cc:186-206): a CSS
// animation that still has its owning element has kCssAnimationPriority.
func animationPriority(animation *Animation) animationClassPriority {
	if animation.cssAnimation != nil && animation.owningElement != nil {
		return cssAnimationPriority
	}
	return defaultPriority
}
