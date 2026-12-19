package regression

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/withnic/kj/internal/features/machine"
	"github.com/withnic/kj/internal/features/property"
	"github.com/withnic/kj/internal/shared/generation"
	"github.com/withnic/kj/internal/shared/trial"
)

type memory struct {
	File
	reads, updates int
}

func (m *memory) Read(id ID) ([]Case, error) {
	m.reads++
	if r := m.Lookup(id); r != nil {
		return r.Cases, nil
	}
	return nil, nil
}
func (m *memory) Update(d Delta) (int, error) {
	m.updates++
	n, _ := m.Apply(d)
	return n, nil
}

func example(value int) Case {
	return Case{Kind: Property, Seed: int64(value), Runs: 1, Input: generation.History{{Kind: "int", Name: "x", Min: 0, Max: 9, Value: value}}}
}

func TestStreak(t *testing.T) {
	t.Parallel()
	id := ID{"a/b", "c"}
	other := Record{ID: ID{"a", "b/c"}, Count: 2, Error: "other", Cases: []Case{example(9)}}
	m := &memory{File: File{Version: Version, Tests: []Record{other}}}
	for i, tc := range []struct {
		reason string
		count  int
		status string
	}{
		{"a\r\nb", 1, "fail"}, {"a b", 2, "fail"}, {"a\nb", 3, "spec_conflict_or_stuck"}, {"a b", 4, "spec_conflict_or_stuck"},
		{"different", 1, "fail"}, {"", 0, ""}, {"different", 1, "fail"},
	} {
		got, err := Run(m, id, Property, ExplicitSeed, nil, func() (Case, *trial.Failure, error) {
			if tc.reason == "" {
				return Case{}, nil, nil
			}
			c := example(1)
			c.Seed = int64(i)
			c.Runs = i + 1
			return c, &trial.Failure{Reason: tc.reason}, nil
		})
		r := m.Lookup(id)
		if err != nil || got.Count != tc.count || got.Status != tc.status || r.Error != Normalize(tc.reason) || len(r.Cases) != 1 || r.Cases[0].Seed != 0 || r.Cases[0].Runs != 1 {
			t.Fatalf("run %d: %+v %+v %v", i, got, r, err)
		}
	}
	if !reflect.DeepEqual(m.Tests[0], other) || m.reads != 7 {
		t.Fatal(m)
	}
	m.Lookup(id).Count = math.MaxInt
	if n, _ := m.Apply(Delta{id, example(1), &trial.Failure{Reason: "different"}}); n != math.MaxInt {
		t.Fatal(n)
	}
	long := strings.Repeat("あ", 512)
	if Normalize(long+"x") != long {
		t.Fatal("reason limit")
	}
}

func TestReplayOrder(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{Property, State} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			id := ID{"Test", "order"}
			m := &memory{File: File{Version: Version}}
			for _, v := range []int{4, 2, 4} {
				c := example(v)
				if kind == State {
					c = Case{Kind: State, Seed: c.Seed, Runs: 1, Steps: []machine.Step{{Name: "add", Args: c.Input}}}
				}
				m.Apply(Delta{id, c, &trial.Failure{Reason: "old"}})
			}
			var order []int
			draw := func(g *generation.Gen) any { return g.IntRange("x", 0, 9) }
			sm := machine.Machine[int]{InitModel: func() int { return 0 }, Invariant: func(int) error { return nil }, Actions: []machine.Action[int]{{Name: "add", Gen: draw, Run: func(_ int, x any) error { order = append(order, x.(int)); return nil }}}}
			replay := func(c Case) (*trial.Failure, bool) {
				if kind == Property {
					return property.Replay(c.Input, func(g *generation.Gen) error { order = append(order, draw(g).(int)); return nil })
				}
				failure, ok := sm.Replay(c.Steps, c.Terminal)
				if failure != nil {
					return &failure.Failure, ok
				}
				return nil, ok
			}
			search := func() (Case, *trial.Failure, error) { order = append(order, -1); return Case{}, nil, nil }
			for _, tc := range []struct {
				mode Mode
				want []int
			}{{Normal, []int{4, 2, -1}}, {OnlyRegressions, []int{4, 2}}, {ExplicitSeed, []int{-1}}} {
				order = nil
				got, err := Run(m, id, kind, tc.mode, replay, search)
				if err != nil || got.Failure != nil || !slices.Equal(order, tc.want) || m.Lookup(id).Count != 0 || len(m.Lookup(id).Cases) != 2 {
					t.Fatalf("%v: %v %+v %v", tc.mode, order, got, err)
				}
			}
		})
	}
}

func TestOnlyAndMismatch(t *testing.T) {
	t.Parallel()
	id := ID{"Test", "missing"}
	m := &memory{File: File{Version: Version}}
	if got, err := Run(m, id, Property, OnlyRegressions, nil, nil); err != nil || got.Failure != nil || len(m.Tests) != 0 {
		t.Fatal(got, err, m)
	}
	m.Apply(Delta{id, example(3), &trial.Failure{Reason: "old"}})
	before := m.updates
	mismatch := func(c Case) (*trial.Failure, bool) {
		return property.Replay(c.Input, func(*generation.Gen) error { return nil })
	}
	got, err := Run(m, id, Property, Normal, mismatch, nil)
	if !errors.Is(err, ErrReplay) || got.Failure != nil || m.updates != before || m.Tests[0].Count != 1 {
		t.Fatal(got, err, m)
	}
	fail := func(c Case) (*trial.Failure, bool) {
		return property.Replay(c.Input, func(g *generation.Gen) error { g.IntRange("x", 0, 9); return errors.New("old") })
	}
	got, err = Run(m, id, Property, Normal, fail, nil)
	if err != nil || !got.Replayed || got.Count != 2 || !reflect.DeepEqual(got.Case, example(3)) {
		t.Fatal(got, err)
	}
}

func TestShrinkCountsOnce(t *testing.T) {
	t.Parallel()
	m := &memory{File: File{Version: Version}}
	got, err := Run(m, ID{"Test", "shrink"}, Property, Normal, nil, func() (Case, *trial.Failure, error) {
		r := property.Run(1, 1, 10, func(g *generation.Gen) error {
			g.IntRange("x", 0, 9999)
			for range 10 {
				g.Bool("flag")
			}
			return errors.New("bad")
		})
		if r.ShrinkSteps == 0 {
			t.Fatal("expected shrink")
		}
		return Case{Kind: Property, Seed: 1, Runs: r.Runs, Input: r.Input}, r.Failure, nil
	})
	if err != nil || got.Count != 1 || m.updates != 1 || got.Case.Input[0].Value != 0 {
		t.Fatal(got, err)
	}
}

func TestTerminalIdentity(t *testing.T) {
	t.Parallel()
	f := File{Version: Version}
	for _, terminal := range []string{"init", "pre", "init"} {
		f.Apply(Delta{ID: ID{"Test", "terminal"}, Case: Case{Kind: State, Runs: 1, Steps: []machine.Step{}, Terminal: terminal}, Failure: &trial.Failure{Reason: "panic", Panic: true}})
	}
	cases := f.Tests[0].Cases
	if len(cases) != 2 || cases[0].Terminal != "init" || cases[1].Terminal != "pre" {
		t.Fatal(cases)
	}
}
