# What LOU-1253 still needs after LOU-1263 (PR #707)

Already on the LOU-1263 branch, in `pkg/js/dom_mutation.go` and `dom_traversal.go`:
`findViablePreviousSibling`, `findViableNextSibling`, `nodeUnions`, `removeNode`, `nextSibling`,
`convertNodeUnionsIntoNodes` with Blink's removal of several nodes (node.cc:964-994 @ a9f50e52),
`replaceChild`.

Still failing (children [a,b,c], x detached), measured on the LOU-1263 head:
- `p.insertBefore(b, b)` gives A,C,B; `p.insertBefore(x, notAChild)` appends, should throw NotFoundError.
- `p.prepend(a)` gives B,C,A.
- `b.after(c, x)` gives A,B,X,C (want A,B,C,X); `b.after(x, b)` gives A,C,B,X (want A,X,B,C).
- `b.before(b)` gives A,C,B; `b.before(a)`, `b.before(x, a)`, `b.before(b, x)` all misplace.
- `a.after(f)` with a and its next sibling both in fragment f: should throw NotFoundError.

The fix: a `ctx.insertBefore(parent, nodes, refChild)` mirroring ContainerNode::InsertBefore
(container_node.cc:459-565): CheckReferenceChildParent, then for a single node that is refChild,
refChild = its next sibling. `prepend` passes the first child read after the conversion; `before`
passes `findViablePreviousSibling(...)`'s next sibling (or the first child), read after the conversion;
`after` passes `findViableNextSibling(...)`; `insertBeforeFn` checks the reference before collecting a
fragment's children. The NotFoundError check now inline in `replaceWithFn` moves into that helper.

`lou-1253-candidate.patch` in this directory is an earlier working version of exactly that (with the
test `TestInsertBeforeItselfOrASibling`, green then). It is against an older state of the branch: use it
as a guide, not with `git apply`.
