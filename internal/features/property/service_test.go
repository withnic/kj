package property

import (
	"errors"
	"reflect"
	"testing"

	"github.com/withnic/kj/internal/shared/generation"
)

func TestTrials(t *testing.T) {
	t.Parallel()
	calls := 0
	got := Run(0, 0, 0, func(*generation.Gen) error { calls++; return nil })
	if calls != 100 || got.Runs != 100 || got.Failure != nil {
		t.Fatal(calls, got)
	}
	calls = 0
	got = Run(0, 0, 0, func(*generation.Gen) error {
		calls++
		if calls == 3 {
			panic("stop")
		}
		return nil
	})
	if calls != 3 || got.Runs != 3 || got.ShrinkSteps != 0 || got.Input == nil || *got.Failure != (Failure{Panic: true, Reason: "stop"}) {
		t.Fatal(calls, got)
	}
}

func TestComposite(t *testing.T) {
	t.Parallel()
	check := func(g *generation.Gen) error {
		n := g.IntRange("n", -100, 100)
		g.Bool("b")
		g.String("s", 8)
		xs := generation.SliceOf(g, "xs", 8, func(g *generation.Gen) int { return g.IntRange("x", 1, 10) })
		if len(xs) == 0 {
			return nil
		}
		if n < 0 {
			return errors.New("negative")
		}
		return errors.New("bad\nvalue")
	}
	got := Run(85, 0, 0, check)
	want := generation.History{
		{Kind: "int", Name: "n", Min: -100, Max: 100, Value: 0},
		{Kind: "bool", Name: "b", Value: false},
		{Kind: "string", Name: "s", MaxLen: 8, Value: ""},
		{Kind: "slice", Name: "xs", MaxLen: 8, Elements: []generation.History{{{Kind: "int", Name: "x", Min: 1, Max: 10, Value: 1}}}},
	}
	if got.Runs != 2 || !reflect.DeepEqual(got.Input, want) || got.ShrinkSteps == 0 {
		t.Fatalf("%+v", got)
	}
	f, ok := Replay(got.Input, check)
	if !ok || *f != *got.Failure || *f != (Failure{Panic: false, Reason: "bad\nvalue"}) {
		t.Fatal(f, ok)
	}
}

func TestRejectedCandidates(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"branch", "panic", "error", "success", "unused"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			calls := 0
			check := func(g *generation.Gen) error {
				calls++
				b := g.Bool("b")
				if !b && mode == "branch" {
					g.Bool("other")
				}
				if !b && mode == "unused" {
					panic("same\nreason")
				}
				g.IntRange("x", 1, 10)
				if !b {
					switch mode {
					case "panic":
						panic("same reason")
					case "error":
						return errors.New("same\nreason")
					case "success":
						return nil
					}
				}

				panic("same\nreason")
			}
			got := Run(1, 1, 1, check)
			if calls != 2 || got.ShrinkSteps != 1 || got.Input[0].Value != true || *got.Failure != (Failure{Panic: true, Reason: "same\nreason"}) {
				t.Fatalf("%d %+v", calls, got)
			}
		})
	}
}

func TestDefaultShrinkBudget(t *testing.T) {
	t.Parallel()
	calls := 0
	got := Run(1, 1, 0, func(g *generation.Gen) error {
		calls++
		for range 400 {
			g.Bool("flag")
		}
		panic("repeat")
	})
	if calls != 101 || got.ShrinkSteps != 100 || got.Failure == nil || !got.Failure.Panic {
		t.Fatal(calls, got.ShrinkSteps, got.Failure)
	}
	before := generation.New(1, 0)
	changed := 0
	for _, e := range got.Input {
		if before.Bool("flag") && e.Value == false {
			changed++
		}
	}
	if changed != 100 {
		t.Fatal(changed)
	}
}
