package testdata

func Outer() int {
	if true { return Inner() }
	return 0
}

func Inner() int {
	if false { return 1 }
	return Outer() // mutual recursion: overlapping coverage blocks
}

func init() {
	_ = Outer()
}
