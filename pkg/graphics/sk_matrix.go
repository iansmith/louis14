package graphics

import (
	"math"

	"louis14/pkg/geometry"
)

// This file ports the part of Skia's SkMatrix an image shader reads: the
// float32 affine matrix, its type mask and its inverse. The canvas pattern
// samplers (sk_image_shader.go, sk_bitmap_proc_state.go) take their texture
// coordinates from it, and Chrome's pixels depend on the float32 rounding of
// each step, so the arithmetic follows Skia's operation by operation.
//
// Citations are src/core/SkMatrix.cpp @ skia
// 0426edc17189413179d678b2cb18ba27d97a364b (the revision Chrome 159 builds)
// unless another file is named.
//
// Chromium compiles with -ffp-contract=off, so no product is fused into a
// following add. Go may fuse x*y + z on arm64; an explicit float32() or
// float64() conversion of the product forbids that (Go spec, "Floating-point
// operators"), which is why the products below are wrapped.

// SkMatrix::TypeMask (include/core/SkMatrix.h:165).
const (
	skTranslateMask = 0x01
	skScaleMask     = 0x02
	skAffineMask    = 0x04
)

// skMatrix is SkMatrix without its perspective row.
type skMatrix struct {
	scaleX, skewX, transX float32
	skewY, scaleY, transY float32
	// typeMask is SkMatrix::fTypeMask. SkMatrix::invert hands the forward
	// matrix's mask to the inverse instead of recomputing it, so it is state
	// and not a function of the six values.
	typeMask uint8
}

// clampToFloat is Blink's ClampTo<float>(double)
// (platform/wtf/math_extras.h:293, by ClampToDirectComparison, :129 @
// feb46ee808abee961e9321277b70b55697d3f8ad): out of range values take the
// nearest finite float, NaN stays NaN.
func clampToFloat(v float64) float32 {
	switch {
	case v >= math.MaxFloat32:
		return math.MaxFloat32
	case v <= -math.MaxFloat32:
		return -math.MaxFloat32
	}
	return float32(v)
}

// skMatrixFromAffine mirrors AffineTransform::ToSkMatrix
// (platform/transforms/affine_transform.cc:238 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func skMatrixFromAffine(t geometry.AffineTransform) skMatrix {
	m := skMatrix{
		scaleX: clampToFloat(t.A), skewX: clampToFloat(t.C), transX: clampToFloat(t.E),
		skewY: clampToFloat(t.B), scaleY: clampToFloat(t.D), transY: clampToFloat(t.F),
	}
	m.typeMask = m.computeTypeMask()
	return m
}

// computeTypeMask mirrors SkMatrix::computeTypeMask (:102) for a matrix
// without perspective. The comparisons are on the values, so -0 counts as 0
// and NaN as non-zero, as SkScalarAs2sCompliment makes them.
func (m skMatrix) computeTypeMask() uint8 {
	var mask uint8
	if m.transX != 0 || m.transY != 0 {
		mask |= skTranslateMask
	}
	if m.skewX != 0 || m.skewY != 0 {
		return mask | skAffineMask | skScaleMask
	}
	if m.scaleX != 1 || m.scaleY != 1 {
		mask |= skScaleMask
	}
	return mask
}

// isTranslate and isScaleTranslate are SkMatrix::isTranslate and
// SkMatrix::isScaleTranslate.
func (m skMatrix) isTranslate() bool      { return m.typeMask&^skTranslateMask == 0 }
func (m skMatrix) isScaleTranslate() bool { return m.typeMask&^(skScaleMask|skTranslateMask) == 0 }

func isFinite32(vs ...float32) bool {
	for _, v := range vs {
		if f := float64(v); math.IsNaN(f) || math.IsInf(f, 0) {
			return false
		}
	}
	return true
}

func skTranslate(tx, ty float32) skMatrix {
	m := skMatrix{scaleX: 1, scaleY: 1, transX: tx, transY: ty}
	m.typeMask = m.computeTypeMask()
	return m
}

// invert mirrors SkMatrix::invert (:819).
func (m skMatrix) invert() (skMatrix, bool) {
	mask := m.typeMask
	if mask == 0 {
		return m, true
	}
	if m.isScaleTranslate() {
		if mask&skScaleMask != 0 {
			invSX, invSY := 1/m.scaleX, 1/m.scaleY
			if !isFinite32(invSX, invSY) {
				return skMatrix{}, false
			}
			invTX, invTY := -m.transX*invSX, -m.transY*invSY
			if !isFinite32(invTX, invTY) {
				return skMatrix{}, false
			}
			return skMatrix{scaleX: invSX, scaleY: invSY, transX: invTX, transY: invTY, typeMask: mask}, true
		}
		if !isFinite32(m.transX, m.transY) {
			return skMatrix{}, false
		}
		return skTranslate(-m.transX, -m.transY), true
	}

	// sk_inv_determinant (:746): the determinant in doubles, zero when its
	// float is within SK_ScalarNearlyZero cubed of zero.
	dcross := func(a, b, c, d float32) float64 {
		return float64(float64(a)*float64(b)) - float64(float64(c)*float64(d))
	}
	det := dcross(m.scaleX, m.scaleY, m.skewX, m.skewY)
	const nearlyZero = 1.0 / (1 << 12)
	if math.Abs(float64(float32(det))) <= float64(float32(nearlyZero*nearlyZero*nearlyZero)) {
		return skMatrix{}, false
	}
	invDet := 1 / det
	// SkMatrix::ComputeInv (:788), the branch without perspective.
	inv := skMatrix{
		scaleX: float32(float64(m.scaleY) * invDet),
		skewX:  float32(float64(-m.skewX) * invDet),
		transX: float32(dcross(m.skewX, m.transY, m.scaleY, m.transX) * invDet),
		skewY:  float32(float64(-m.skewY) * invDet),
		scaleY: float32(float64(m.scaleX) * invDet),
		transY: float32(dcross(m.skewY, m.transX, m.scaleX, m.transY) * invDet),
	}
	if !isFinite32(inv.scaleX, inv.skewX, inv.transX, inv.skewY, inv.scaleY, inv.transY) {
		return skMatrix{}, false
	}
	inv.typeMask = mask
	return inv, true
}

// postIDiv mirrors SkMatrix::postIDiv (:385): the matrix followed by a scale
// by 1/divx and 1/divy.
func (m *skMatrix) postIDiv(divx, divy int) {
	invX, invY := 1/float32(divx), 1/float32(divy)
	m.scaleX *= invX
	m.skewX *= invX
	m.transX *= invX
	m.scaleY *= invY
	m.skewY *= invY
	m.transY *= invY
	m.typeMask = m.computeTypeMask()
}

// mapPoint mirrors SkMatrix::mapPointAffine (include/core/SkMatrix.h:1367).
func (m skMatrix) mapPoint(x, y float32) (float32, float32) {
	return float32(float32(x*m.scaleX)+float32(y*m.skewX)) + m.transX,
		float32(float32(x*m.skewY)+float32(y*m.scaleY)) + m.transY
}

// mapRectContained reports whether the image of the rect (0, 0, w, h) lies in
// [-limit, limit] on both axes, as SkMatrix::mapRect (:1147) followed by
// SkRect::contains decide it: an empty image, or one with a NaN, is not
// contained.
func (m skMatrix) mapRectContained(w, h, limit float32) bool {
	var xs, ys [4]float32
	n := 4
	switch {
	case m.isTranslate():
		xs[0], ys[0] = m.transX, m.transY
		xs[1], ys[1] = w+m.transX, h+m.transY
		n = 2
	case m.isScaleTranslate():
		xs[0], ys[0] = float32(0*m.scaleX)+m.transX, float32(0*m.scaleY)+m.transY
		xs[1], ys[1] = float32(w*m.scaleX)+m.transX, float32(h*m.scaleY)+m.transY
		n = 2
	default:
		xs[0], ys[0] = m.mapPoint(0, 0)
		xs[1], ys[1] = m.mapPoint(w, 0)
		xs[2], ys[2] = m.mapPoint(w, h)
		xs[3], ys[3] = m.mapPoint(0, h)
	}
	left, right, top, bottom := xs[0], xs[0], ys[0], ys[0]
	for i := range n {
		if !isFinite32(xs[i], ys[i]) {
			return false
		}
		left, right = min(left, xs[i]), max(right, xs[i])
		top, bottom = min(top, ys[i]), max(bottom, ys[i])
	}
	if !(left < right && top < bottom) {
		return false
	}
	return -limit <= left && right <= limit && -limit <= top && bottom <= limit
}
