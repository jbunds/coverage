package testdata

func Strings() {
	a := "interpreted\nstring"
	b := "with\ttabs"
	c := "unicode: \u00e9"
	d := `raw
string
with "quotes"`
	e := `raw with \n literal backslash`
	f := ""
	g := "single"

	_ = a
	_ = b
	_ = c
	_ = d
	_ = e
	_ = f
	_ = g

	r1 := 'a'
	r2 := '\n'
	r3 := '\u0041'
	_   = r1
	_   = r2
	_   = r3
}
