package testdata

func Outer(n int) int {
	if n <= 0 { return 0 }
	return Inner(n - 1)
}

func Inner(n int) int {
	if n <= 0 { return 1 }
	return Outer(n - 1) // mutual recursion with Outer
}

func init() {
	_ = Outer(0)
}
