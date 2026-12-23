package css

import "slices"

// cascadeResolver holds the custom properties a styleCascade is resolving
// and the cycle found among them. Every property on the stack within a cycle
// is invalid; one that only leads to the cycle is not, and its var() takes
// the fallback. Mirrors CascadeResolver (core/css/resolver/
// cascade_resolver.h and cascade_resolver.cc:31-76 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :39-84 @
// feb46ee808abee961e9321277b70b55697d3f8ad); louis14 has no functions,
// mixins or attr() types to be resolved through it, so its CycleNode is the
// property's name.
type cascadeResolver struct {
	// stack is the properties being resolved, outermost first.
	stack []string
	// The cycle is stack[cycleStart:cycleEnd], none while cycleEnd is 0.
	cycleStart, cycleEnd int
}

// lock enters name, about to be resolved, on the stack
// (CascadeResolver::AutoLock::AutoLock).
func (r *cascadeResolver) lock(name string) {
	r.stack = append(r.stack, name)
}

// unlock takes the last property entered off the stack, and ends the cycle
// when it was the first of it (CascadeResolver::AutoLock::~AutoLock).
func (r *cascadeResolver) unlock() {
	r.stack = r.stack[:len(r.stack)-1]
	r.cycleEnd = min(r.cycleEnd, len(r.stack))
	if r.cycleEnd <= r.cycleStart {
		r.cycleStart, r.cycleEnd = 0, 0
	}
}

// detectCycle reports whether name is being resolved already, and if so
// makes every property from it to the top of the stack part of the cycle
// (CascadeResolver::DetectCycle).
func (r *cascadeResolver) detectCycle(name string) bool {
	index := slices.Index(r.stack, name)
	if index < 0 {
		return false
	}
	if r.cycleEnd > 0 {
		index = min(index, r.cycleStart)
	}
	r.cycleStart, r.cycleEnd = index, len(r.stack)
	return true
}

// inCycle reports whether the property resolved now, the top of the stack,
// is part of a cycle (CascadeResolver::InCycle).
func (r *cascadeResolver) inCycle() bool {
	return len(r.stack) > r.cycleStart && len(r.stack) <= r.cycleEnd
}
