package kj_test

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/withnic/kj"
)

// Only open followed by close violates the invariant. Reads are removable.
func runSequence(t *testing.T) {
	type session struct {
		open, closed bool
		trace        []string
	}
	action := func(name string, allowed func(*session) bool) kj.Action[*session] {
		return kj.Action[*session]{
			Name: name, Pre: allowed,
			Gen: func(g *kj.Gen) any { return g.IntRange("id", 1, 999) },
			Run: func(s *session, arg any) error {
				s.trace = append(s.trace, fmt.Sprintf("%s:%d", name, arg))
				switch name {
				case "open":
					s.open = true
				case "close":
					s.closed = true
				}
				return nil
			},
		}
	}
	actions := []kj.Action[*session]{
		action("read", nil),
		action("open", func(s *session) bool { return !s.open }),
		action("close", func(s *session) bool { return s.open }),
	}
	recorded := false
	kj.CheckStateMachine(t, label, kj.SMConfig{}, func() *session { return new(session) }, actions, func(s *session) error {
		if !s.closed {
			return nil
		}
		// Record the first failure before shrinking starts.
		if !recorded {
			fmt.Println("trace", strings.Join(s.trace, " "))
			recorded = true
		}
		return errors.New("session closed")
	})
}

func TestGeneratedSequenceReplay(t *testing.T) {
	if testing.Short() {
		t.Skip("medium: starts processes")
	}
	t.Parallel()
	sawRead := false
	kj.Check(t, "sequence replay", kj.Config{HasSeed: true, Seed: 73, Iterations: 8}, func(g *kj.Gen) error {
		seed := g.IntRange("seed", -1000000, 1000000)
		dir := t.TempDir()
		run := func(env string) ([]string, map[string]any) {
			out := child(t, dir, "state", "sequence", "json", env)
			_, tail, ok := strings.Cut(out, "trace ")
			if !ok {
				t.Fatal(out)
			}
			line, _, _ := strings.Cut(tail, "\n")
			return strings.Fields(line), payload(t, out, "state")
		}
		env := "KUJI_SEED=" + strconv.Itoa(seed)
		trace, first := run(env)
		again, second := run(env)
		if !reflect.DeepEqual(trace, again) || !reflect.DeepEqual(first, second) || first["seed"] != float64(seed) || first["status"] != "fail" {
			return fmt.Errorf("seed %d produced %v then %v", seed, trace, again)
		}
		var want []string
		for _, op := range trace {
			if strings.HasPrefix(op, "read:") {
				sawRead = true
				continue
			}
			want = append(want, op)
		}
		if len(want) != 2 || !strings.HasPrefix(want[0], "open:") || !strings.HasPrefix(want[1], "close:") {
			return fmt.Errorf("invalid sequence: %v", trace)
		}
		replayed, replay := run("KUJI_ONLY_REGRESSIONS=1")
		steps, _ := first["minimal_steps"].([]any)
		if len(steps) != len(want) || replay["seed"] != first["seed"] {
			return fmt.Errorf("unexpected saved sequence for seed %d: %v", seed, replay)
		}
		if !reflect.DeepEqual(replayed, want) || replay["status"] != "spec_conflict_or_stuck" || replay["shrink_steps"] != float64(0) ||
			first["error"] != "session closed" || replay["error"] != first["error"] || !reflect.DeepEqual(first["minimal_steps"], replay["minimal_steps"]) {
			return fmt.Errorf("seed %d: expected %v from %v, replayed %v: %v", seed, want, trace, replayed, replay)
		}
		return nil
	})
	if !sawRead {
		t.Error("no removable read generated")
	}
}
