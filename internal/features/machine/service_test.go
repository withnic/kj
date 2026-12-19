package machine

import (
	"errors"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/withnic/kj/internal/shared/generation"
)

func counter() Machine[*int] {
	return Machine[*int]{
		InitModel: func() *int { return new(int) },
		Actions:   []Action[*int]{{Name: "add", Gen: func(g *generation.Gen) any { return g.IntRange("n", 1, 1) }, Run: func(n *int, arg any) error { *n += arg.(int); return nil }}},
		Invariant: func(*int) error { return nil },
	}
}

func TestLimitsAndInitialization(t *testing.T) {
	t.Parallel()
	for limit, want := range map[int]int{0: 30, 1: 1} {
		m := counter()
		m.MaxSteps = limit
		calls, checks := 0, 0
		m.InitModel = func() *int { calls++; checks = 0; return new(int) }
		m.Invariant = func(n *int) error {
			checks++
			if *n != checks {
				t.Fatalf("model %d at check %d", *n, checks)
			}
			return nil
		}
		for i := range 2 {
			r, err := m.Run(1, uint64(i))
			if err != nil || r.Failure != nil || len(r.Steps) != want || calls != i+1 || checks != want {
				t.Fatal(r, err, calls, checks)
			}
		}
	}
}

func TestCandidates(t *testing.T) {
	t.Parallel()
	m := counter()
	var order []string
	m.Actions[0].Pre = func(n *int) bool { order = append(order, "add"); return *n == 0 }
	m.Actions = append(m.Actions, Action[*int]{Name: "blocked", Pre: func(*int) bool { order = append(order, "blocked"); return false }, Gen: func(*generation.Gen) any { panic("forbidden") }, Run: func(*int, any) error { panic("forbidden") }})
	r, err := m.Run(0, 0)
	if err != nil || r.Failure != nil || len(r.Steps) != 1 || r.Steps[0].Name != "add" || !slices.Equal(order, []string{"add", "blocked", "add", "blocked"}) {
		t.Fatal(r, err, order)
	}
}

func TestSeedAndFailurePosition(t *testing.T) {
	t.Parallel()
	m := counter()
	sub := m.Actions[0]
	sub.Name = "subtract"
	sub.Run = func(n *int, arg any) error { *n -= arg.(int); return nil }
	m.Actions = append(m.Actions, sub)
	var states []int
	m.Invariant = func(n *int) error {
		states = append(states, *n)
		if len(states) == 8 {
			return errors.New("stop")
		}
		return nil
	}
	var first Result
	for attempt := range 2 {
		states = nil
		r, err := m.Run(42, 3)
		if err != nil || len(r.Steps) != 8 || len(states) != 8 || r.Failure == nil || r.Failure.Role != "invariant" || r.Failure.Action != r.Steps[7].Name || r.Failure.Panic || r.Failure.Reason != "stop" {
			t.Fatal(r, err)
		}
		rng := rand.New(rand.NewPCG(42, 3))
		want := 0
		for i, s := range r.Steps {
			index := rng.IntN(2)
			want += 1 - 2*index
			if s.Name != m.Actions[index].Name || states[i] != want || len(s.Args) != 1 || s.Args[0].Value != 1 {
				t.Fatal(i, s, states)
			}
		}
		if attempt == 1 && !reflect.DeepEqual(first, r) {
			t.Fatal(first, r)
		}
		first = r
	}
}

func TestInvalidDefinitions(t *testing.T) {
	t.Parallel()
	for _, change := range []func(*Machine[*int]){
		func(m *Machine[*int]) { m.InitModel = nil },
		func(m *Machine[*int]) { m.Invariant = nil },
		func(m *Machine[*int]) { m.Actions = nil },
		func(m *Machine[*int]) { m.MaxSteps = -1 },
		func(m *Machine[*int]) { m.Actions = append(m.Actions, m.Actions[0]) },
		func(m *Machine[*int]) { m.Actions[0].Name = "" },
		func(m *Machine[*int]) { m.Actions[0].Name = "\xff" },
		func(m *Machine[*int]) { m.Actions[0].Gen = nil },
		func(m *Machine[*int]) { m.Actions[0].Run = nil },
	} {
		m := counter()
		m.InitModel = func() *int { t.Fatal("called before validation"); return nil }
		change(&m)
		if _, err := m.Run(0, 0); err == nil {
			t.Fatal("accepted invalid definition")
		}
	}
}

func TestCallbackFailure(t *testing.T) {
	t.Parallel()
	for _, role := range []string{"init", "pre", "gen", "run", "invariant", "runError"} {
		t.Run(role, func(t *testing.T) {
			t.Parallel()
			m := counter()
			a := &m.Actions[0]
			checks := 0
			m.Invariant = func(*int) error { checks++; return nil }
			terminal, name, count := "", a.Name, 1
			switch role {
			case "init":
				terminal, name, count = "init", "", 0
				m.InitModel = func() *int { panic("stop") }
			case "pre":
				terminal = "pre"
				a.Pre = func(n *int) bool {
					if *n == 1 {
						panic("stop")
					}
					return true
				}
			case "gen":
				a.Gen = func(g *generation.Gen) any { g.IntRange("n", 1, 1); panic("stop") }
			case "run":
				a.Run = func(*int, any) error { panic("stop") }
			case "runError":
				a.Run = func(*int, any) error { return errors.New("stop") }
			case "invariant":
				m.Invariant = func(*int) error { panic("stop") }
			}
			r, err := m.Run(0, 0)
			wantRole, wantChecks := role, 0
			if role == "runError" {
				wantRole = "run"
			}
			if role == "pre" {
				wantChecks = 1
			}
			f := r.Failure
			if err != nil || f == nil || f.Role != wantRole || f.Action != name || f.Panic != (role != "runError") || f.Reason != "stop" || r.Terminal != terminal || len(r.Steps) != count || checks != wantChecks {
				t.Fatal(r, f, err, checks)
			}
			if count == 1 {
				s := r.Steps[0]
				if s.Name != "add" || len(s.Args) != 1 || s.Args[0].Value != 1 {
					t.Fatal(s)
				}
			}
		})
	}
}

func TestStepHistories(t *testing.T) {
	t.Parallel()
	m := counter()
	m.MaxSteps = 3
	var values []int
	m.Actions[0].Gen = func(g *generation.Gen) any {
		if len(values) == 1 {
			return 0
		}
		return g.IntRange("delta", -100, 100)
	}
	m.Actions[0].Run = func(_ *int, arg any) error {
		values = append(values, arg.(int))
		return nil
	}
	r, err := m.Run(-1, 2)
	if err != nil || r.Failure != nil || len(r.Steps) != 3 || len(values) != 3 {
		t.Fatal(r, err, values)
	}
	for i, step := range r.Steps {
		if i == 1 {
			if step.Args == nil || len(step.Args) != 0 || values[i] != 0 {
				t.Fatal(step, values)
			}
			continue
		}
		if len(step.Args) != 1 || step.Args[0].Name != "delta" || step.Args[0].Value != values[i] {
			t.Fatal(i, step, values)
		}
	}
}
