package machine

import (
	"errors"
	"reflect"
	"testing"

	"github.com/withnic/kj/internal/shared/generation"
)

func TestShrinkPrerequisite(t *testing.T) {
	t.Parallel()
	m := counter()
	add := m.Actions[0]
	noop := add
	noop.Name = "noop"
	noop.Run = func(*int, any) error { return nil }
	finish := add
	finish.Name = "finish"
	finish.Pre = func(n *int) bool { return *n == 1 }
	m.Actions = append(m.Actions, noop, finish)
	m.Invariant = func(n *int) error {
		if *n == 2 {
			return errors.New("overflow")
		}
		return nil
	}
	g := generation.New(0, 0)
	add.Gen(g)
	args := generation.Recorded(g)
	steps := []Step{{"add", args}, {"noop", args}, {"noop", args}, {"finish", args}}
	failure, ok := m.Replay(steps, "")
	if !ok || failure == nil || failure.Role != "invariant" || failure.Reason != "overflow" {
		t.Fatal(failure, ok)
	}
	original := Result{Steps: steps, Failure: failure}
	grouped := Result{Steps: []Step{steps[1], steps[2], steps[0], steps[3]}, Failure: failure}
	reduced, attempts := m.Shrink(grouped, 1)
	if attempts != 1 || !reflect.DeepEqual(reduced.Steps, grouped.Steps[2:]) {
		t.Fatal(reduced, attempts)
	}
	limited, count := m.Shrink(original, 1)
	if count != 1 || !reflect.DeepEqual(limited, original) {
		t.Fatal(limited, count)
	}
	got, count := m.Shrink(original, 0)
	if count <= 1 || !reflect.DeepEqual(got.Steps, []Step{steps[0], steps[3]}) {
		t.Fatal(got, count)
	}
	again, ok := m.Replay(got.Steps, got.Terminal)
	if !ok || !reflect.DeepEqual(again, failure) {
		t.Fatal(again, ok)
	}
}

func TestReplayRejectsInvalidStep(t *testing.T) {
	t.Parallel()
	m := counter()
	m.MaxSteps = 1
	r, err := m.Run(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	valid := r.Steps[0]
	m.Actions[0].Run = func(*int, any) error { t.Fatal("invalid step executed"); return nil }
	check := func(step Step) {
		t.Helper()
		if failure, ok := m.Replay([]Step{step}, ""); ok || failure != nil {
			t.Fatal(step, failure, ok)
		}
	}
	check(Step{"unknown", valid.Args})
	check(Step{"add", generation.History{}})
	check(Step{"add", append(valid.Args, valid.Args...)})
	bad := valid.Args[0]
	bad.Value = 2
	check(Step{"add", generation.History{bad}})
	m.Actions[0].Pre = func(*int) bool { return false }
	check(valid)
}

func TestReplayTerminalAndShrinkBoundaries(t *testing.T) {
	t.Parallel()
	for _, terminal := range []string{"init", "pre", ""} {
		m := counter()
		switch terminal {
		case "init":
			m.InitModel = func() *int { panic("init") }
		case "pre":
			m.Actions[0].Pre = func(n *int) bool {
				if *n == 1 {
					panic("pre")
				}
				return true
			}
		default:
			m.Invariant = func(*int) error { return errors.New("stop") }
		}
		r, err := m.Run(0, 0)
		if err != nil || r.Failure == nil || r.Terminal != terminal {
			t.Fatal(r, err)
		}
		got, count := m.Shrink(r, 0)
		if !reflect.DeepEqual(got, r) || count != len(r.Steps) {
			t.Fatal(got, count)
		}
		failure, ok := m.Replay(got.Steps, terminal)
		if !ok || !reflect.DeepEqual(failure, r.Failure) {
			t.Fatal(failure, ok)
		}
		if terminal == "pre" {
			if f, ok := m.Replay(got.Steps, ""); !ok || f != nil {
				t.Fatal(f, ok)
			}
		}
	}
}

func TestShrinkRejectsDifferentReason(t *testing.T) {
	t.Parallel()
	m := counter()
	m.MaxSteps = 1
	r, err := m.Run(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	m.Actions[0].Run = func(n *int, _ any) error {
		if *n == 0 {
			return errors.New("different")
		}
		return errors.New("expected")
	}
	setup := counter().Actions[0]
	setup.Name = "setup"
	m.Actions = append(m.Actions, setup)
	r.Steps = append([]Step{{"setup", r.Steps[0].Args}}, r.Steps...)
	r.Failure, _ = m.Replay(r.Steps, "")
	if r.Failure == nil || r.Failure.Reason != "expected" {
		t.Fatal(r)
	}
	if got, _ := m.Shrink(r, 0); len(got.Steps) != 2 {
		t.Fatal(got)
	}
}
