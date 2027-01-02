package testdata

import "math"

type Counter struct{ n int }

func (c *Counter) Inc() { c.n++ }
func (c *Counter) Val() int { return c.n }

type Shape interface {
	Area() float64
}

type Circle struct{ r float64 }

func (c Circle) Area() float64 { return math.Pi * c.r * c.r }

func MethodValues() {
	c   := &Counter{}
	inc := c.Inc   // method value
	val := c.Val   // method value

	inc()
	_ = val()

	var s Shape = Circle{r: 1}
	area := s.Area // method value on interface
	_ = area()
}
