package testdata

import "testing"

func TestCoverage(t *testing.T) {
	t.Parallel()

	if got := Outer(3); got != 1 {
		t.Errorf("Outer(3) = %d, want 1", got)
	}
	if got := Inner(3); got != 0 {
		t.Errorf("Inner(3) = %d, want 0", got)
	}
}
