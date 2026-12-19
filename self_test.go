package kj_test

import (
	"errors"
	"fmt"
	"testing"
	"unicode/utf8"

	"github.com/withnic/kj"
)

func TestGeneratedBounds(t *testing.T) {
	t.Parallel()
	kj.Check(t, "generated bounds", kj.Config{HasSeed: true, Seed: 42}, func(g *kj.Gen) error {
		a, b := g.IntRange("a", -1000, 1000), g.IntRange("b", -1000, 1000)
		lo, hi := min(a, b), max(a, b)
		limit := g.IntRange("limit", 0, 32)
		s := g.String("text", limit)
		if !utf8.ValidString(s) || utf8.RuneCountInString(s) > limit {
			return fmt.Errorf("invalid text %q for limit %d", s, limit)
		}
		calls := 0
		xs := kj.SliceOf(g, "values", limit, func(g *kj.Gen) int {
			calls++
			return g.IntRange("element", lo, hi)
		})
		if len(xs) > limit || len(xs) != calls {
			return fmt.Errorf("length %d, limit %d, calls %d", len(xs), limit, calls)
		}
		for _, x := range xs {
			if x < lo || x > hi {
				return fmt.Errorf("%d outside [%d,%d]", x, lo, hi)
			}
		}
		return nil
	})
}

func TestStateMachineOrder(t *testing.T) {
	t.Parallel()
	type model struct{ full, pending bool }
	const trials, steps = 20, 15
	var starts, checks int
	transition := func(name string, full bool) kj.Action[*model] {
		return kj.Action[*model]{
			Name: name,
			Pre:  func(m *model) bool { return m.full == full },
			Gen:  func(g *kj.Gen) any { return g.Bool("flag") },
			Run: func(m *model, arg any) error {
				if m.full != full || m.pending {
					return errors.New("action out of order")
				}
				if _, ok := arg.(bool); !ok {
					return errors.New("missing generated argument")
				}
				m.full, m.pending = !full, true
				return nil
			},
		}
	}
	kj.CheckStateMachine(t, "alternating actions", kj.SMConfig{HasSeed: true, Seed: 17, Iterations: trials, MaxSteps: steps},
		func() *model { starts++; return new(model) },
		[]kj.Action[*model]{transition("fill", false), transition("empty", true)},
		func(m *model) error {
			if !m.pending {
				return errors.New("invariant without transition")
			}
			m.pending = false
			checks++
			return nil
		})
	if starts != trials || checks != trials*steps {
		t.Fatalf("starts=%d checks=%d", starts, checks)
	}
}
