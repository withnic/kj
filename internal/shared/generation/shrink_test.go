package generation

import (
	"math"
	"reflect"
	"testing"
)

func TestShorteningOrder(t *testing.T) {
	t.Parallel()
	h := History{{Kind: "string", Value: "A界🙂B"}}
	var seen []string
	steps := Shrink(h, 100, func() bool {
		s := h[0].Value.(string)
		seen = append(seen, s)
		return s == "A🙂B"
	})
	want := []string{"", "A界", "界🙂B", "A🙂B", "", "A", "🙂B", "AB", "A🙂"}
	if steps != len(want) || !reflect.DeepEqual(seen, want) || h[0].Value != "A🙂B" {
		t.Fatal(steps, seen, h)
	}
}

func TestSliceDeletion(t *testing.T) {
	t.Parallel()
	child := func(v bool) History { return History{{Kind: "bool", Value: v}} }
	h := History{{Kind: "slice", Elements: []History{child(false), child(true), child(false)}}}
	steps := Shrink(h, 100, func() bool {
		for _, e := range h[0].Elements {
			if e[0].Value == true {
				return true
			}
		}
		return false
	})
	if steps == 0 || !reflect.DeepEqual(h[0].Elements, []History{child(true)}) {
		t.Fatal(steps, h)
	}
	empty := Shrink(h, 1, func() bool { return true })
	if empty != 1 || !reflect.DeepEqual(h[0].Elements, []History{}) {
		t.Fatal(empty, h)
	}
}

func TestIntegerBounds(t *testing.T) {
	t.Parallel()
	h := History{{Kind: "int", Min: math.MinInt, Max: math.MaxInt, Value: math.MinInt}}
	steps := Shrink(h, 2, func() bool { return h[0].Value != 0 })
	if steps != 2 || h[0].Value != math.MinInt/2 {
		t.Fatal(steps, h)
	}
}
