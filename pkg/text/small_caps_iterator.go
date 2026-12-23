package text

type SmallCapsBehavior uint8

const (
	SmallCapsSameCase SmallCapsBehavior = iota
	SmallCapsUppercaseNeeded
	SmallCapsInvalid
)

// SmallCapsIterator is not written yet: it finds no run.
type SmallCapsIterator struct{}

func NewSmallCapsIterator(text string) *SmallCapsIterator { return nil }

func (*SmallCapsIterator) Consume() (limit int, behavior SmallCapsBehavior, ok bool) {
	return 0, 0, false
}
