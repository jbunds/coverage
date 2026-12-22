package testdata

type Number interface {
	~int | ~float64
}

type Box[T Number] struct {
	Value T
}

func (b Box[T]) Get() T { return b.Value }

func NewBox[T Number](v T) Box[T] { return Box[T]{v} }

type Pair[A, B any] struct {
	First  A
	Second B
}

type Map[K comparable, V any] = map[K]V

func NewPair[A, B any](a A, b B) Pair[A, B] { return Pair[A, B]{a, b} }

func (p Pair[A, B]) Swap() Pair[B, A] { return Pair[B, A]{p.Second, p.First} }

func Instantiate() {
	b  := NewBox[int](42)
	_   = b.Get()

	p  := Pair[string, int]{"hello", 1}
	_   = p.Swap()

	np := NewPair[string, int]("hello", 1)
	_   = np.Swap()
}
