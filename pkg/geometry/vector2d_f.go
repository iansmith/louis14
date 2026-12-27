package geometry

// Vector2dF is a displacement in a plane, gfx::Vector2dF
// (ui/gfx/geometry/vector2d_f.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type Vector2dF struct {
	X, Y float64
}

// LengthSquared mirrors Vector2dF::LengthSquared.
func (v Vector2dF) LengthSquared() float64 { return float64(v.X*v.X) + float64(v.Y*v.Y) }

// Dot mirrors gfx::DotProduct(Vector2dF, Vector2dF).
func (v Vector2dF) Dot(o Vector2dF) float64 { return float64(v.X*o.X) + float64(v.Y*o.Y) }

// Add returns p moved by v, operator+(PointF, Vector2dF).
func (p PointF) Add(v Vector2dF) PointF { return PointF{X: p.X + v.X, Y: p.Y + v.Y} }

// Sub returns the displacement from o to p, operator-(PointF, PointF).
func (p PointF) Sub(o PointF) Vector2dF { return Vector2dF{X: p.X - o.X, Y: p.Y - o.Y} }
