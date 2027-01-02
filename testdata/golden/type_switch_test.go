package testdata

import "testing"

func TestTypeSwitch(t *testing.T) {
	t.Parallel()

	t.Run("Describe", func(t *testing.T) {
		tests := []struct {
			name   string
			animal Animal
			want   string
		}{
			{"Dog", Dog{}, "a dog saying woof"},
			{"Cat", Cat{}, "a cat saying meow"},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()
				if got := Describe(tt.animal); got != tt.want {
					t.Errorf("Describe(%v) = %q, want %q", tt.animal, got, tt.want)
				}
			})
		}
	})

	t.Run("TypeAssert", func(t *testing.T) {
		TypeAssert("hello")
	})
}
