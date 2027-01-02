package testdata

import (
	"math"
	"testing"
)

func TestMethodValues(t *testing.T) {
	t.Parallel()

	// Counter method values
	c := &Counter{}
	inc := c.Inc
	val := c.Val

	inc()
	if got := val(); got != 1 {
		t.Errorf("Counter.Val() = %d, want 1", got)
	}

	inc()
	if got := val(); got != 2 {
		t.Errorf("Counter.Val() = %d, want 2", got)
	}

	// Circle area
	circle := Circle{r: 1}
	if got := circle.Area(); got != math.Pi {
		t.Errorf("Circle{r:1}.Area() = %v, want %v", got, math.Pi)
	}

	// MethodValues exercises method values on interface
	MethodValues()
}
