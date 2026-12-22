package testdata

type Animal interface{ Speak() string }

type Dog struct{}
type Cat struct{}

func (Dog) Speak() string { return "woof" }
func (Cat) Speak() string { return "meow" }

func Describe(a Animal) string {
	switch v := a.(type) {
	case Dog: return "a dog saying " + v.Speak()
	case Cat: return "a cat saying " + v.Speak()
	default:  return "unknown"
	}
}

func TypeAssert(x any) {
	if s, ok := x.(string); ok {
		_ = len(s)
	}
	p := new(42)
	_  = *p
}
