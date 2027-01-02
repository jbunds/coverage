package testdata

import "testing"

func TestGenerics(t *testing.T) {
	t.Parallel()

	// Box
	b := NewBox[int](42)
	if got := b.Get(); got != 42 {
		t.Errorf("Box[int].Get() = %d, want 42", got)
	}

	bf := NewBox[float64](3.14)
	if got := bf.Get(); got != 3.14 {
		t.Errorf("Box[float64].Get() = %v, want 3.14", got)
	}

	// Pair
	p := Pair[string, int]{"hello", 1}
	sp := p.Swap()
	if sp.First != 1 || sp.Second != "hello" {
		t.Errorf("Pair.Swap() = {%v %v}, want {1 hello}", sp.First, sp.Second)
	}

	np := NewPair[string, int]("world", 2)
	snp := np.Swap()
	if snp.First != 2 || snp.Second != "world" {
		t.Errorf("NewPair.Swap() = {%v %v}, want {2 world}", snp.First, snp.Second)
	}

	// Map type alias
	m := Map[string, int]{"a": 1}
	if m["a"] != 1 {
		t.Error("Map alias lookup failed")
	}

	// Instantiate
	Instantiate()
}
