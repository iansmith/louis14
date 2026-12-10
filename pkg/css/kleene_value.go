package css

// KleeneValue is blink::KleeneValue
// (third_party/blink/renderer/core/css/kleene_value.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a value of Kleene's 3-valued
// logic, which media queries evaluate in
// (https://drafts.csswg.org/mediaqueries-4/#evaluating).
type KleeneValue int

const (
	KleeneTrue KleeneValue = iota
	KleeneFalse
	KleeneUnknown
)

func (v KleeneValue) String() string {
	switch v {
	case KleeneTrue:
		return "true"
	case KleeneFalse:
		return "false"
	}
	return "unknown"
}

// KleeneNot mirrors blink::KleeneNot (kleene_value.h).
func KleeneNot(a KleeneValue) KleeneValue {
	switch a {
	case KleeneTrue:
		return KleeneFalse
	case KleeneFalse:
		return KleeneTrue
	}
	return KleeneUnknown
}

// KleeneOr mirrors blink::KleeneOr (kleene_value.h).
func KleeneOr(a, b KleeneValue) KleeneValue {
	switch a {
	case KleeneTrue:
		return KleeneTrue
	case KleeneFalse:
		return b
	}
	if b == KleeneTrue {
		return KleeneTrue
	}
	return KleeneUnknown
}

// KleeneAnd mirrors blink::KleeneAnd (kleene_value.h).
func KleeneAnd(a, b KleeneValue) KleeneValue {
	switch a {
	case KleeneTrue:
		return b
	case KleeneFalse:
		return KleeneFalse
	}
	if b == KleeneFalse {
		return KleeneFalse
	}
	return KleeneUnknown
}
