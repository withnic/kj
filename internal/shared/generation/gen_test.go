package generation

import (
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
	"unicode/utf8"
)

func TestRanges(t *testing.T) {
	t.Parallel()
	g := New(0, 0)
	ref := rand.New(rand.NewPCG(0, 0))
	seen := map[int]bool{}
	bools := map[bool]bool{}
	for range 256 {
		edges := [...]int{math.MinInt, math.MaxInt, math.MinInt + 1, math.MaxInt - 1, 0}
		var want int
		if ref.Uint64()&1 == 1 {
			want = edges[ref.IntN(len(edges))]
			seen[want] = true
		} else {
			want = int(ref.Uint())
		}
		if got := g.IntRange("full", math.MinInt, math.MaxInt); got != want {
			t.Fatalf("full = %d, want %d", got, want)
		}
	}
	if len(seen) != 5 {
		t.Fatal(seen)
	}
	for range 256 {
		bools[g.Bool("b")] = true
		for _, r := range [][2]int{{math.MinInt, math.MinInt}, {math.MaxInt, math.MaxInt}, {-7, -2}, {2, 7}, {-2, 3}, {math.MinInt, math.MaxInt - 1}} {
			if v := g.IntRange("i", r[0], r[1]); v < r[0] || v > r[1] {
				t.Fatalf("%d outside %v", v, r)
			}
		}
	}
	if len(bools) != 2 {
		t.Fatal(bools)
	}
}

func TestLengthsAndRunes(t *testing.T) {
	t.Parallel()
	g := New(42, 0)
	var nul, multi, ascii bool
	for _, limit := range []int{0, 1, 8} {
		stringsSeen, slicesSeen := map[int]bool{}, map[int]bool{}
		for range 256 {
			s := g.String("s", limit)
			if !utf8.ValidString(s) {
				t.Fatalf("invalid %q", s)
			}
			for _, r := range s {
				nul = nul || r == 0
				multi = multi || r >= utf8.RuneSelf
				ascii = ascii || r > 0 && r < utf8.RuneSelf
			}
			calls := 0
			xs := SliceOf(g, "xs", limit, func(*Gen) int { calls++; return calls })
			n := utf8.RuneCountInString(s)
			if n > limit || len(xs) > limit || calls != len(xs) {
				t.Fatalf("limit %d: %q %v calls %d", limit, s, xs, calls)
			}
			stringsSeen[n], slicesSeen[len(xs)] = true, true
		}
		for _, n := range []int{0, min(1, limit), limit} {
			if !stringsSeen[n] || !slicesSeen[n] {
				t.Fatalf("missing length %d for limit %d", n, limit)
			}
		}
	}
	if !nul || !multi || !ascii {
		t.Fatalf("nul=%t multi=%t ascii=%t", nul, multi, ascii)
	}
}

func TestTrialIsolation(t *testing.T) {
	t.Parallel()
	draw := func(g *Gen) []any {
		return []any{g.IntRange("i", -100, 100), g.Bool("b"), g.String("s", 10), SliceOf(g, "xs", 6, func(child *Gen) string { return child.String("item", 5) })}
	}
	a, b := New(-1, 7), New(-1, 8)
	var left, right []any
	for range 16 {
		left = append(left, draw(a))
		right = append(right, draw(b))
	}
	if reflect.DeepEqual(left, right) {
		t.Fatal("identical trials")
	}
	for trial, seq := range map[uint64][]any{7: left, 8: right} {
		replay := New(-1, trial)
		reference := &Gen{rng: rand.New(rand.NewPCG(math.MaxUint64, trial))}
		for i, want := range seq {
			if !reflect.DeepEqual(draw(replay), want) || !reflect.DeepEqual(draw(reference), want) {
				t.Fatalf("trial %d draw %d", trial, i)
			}
		}
	}
}

func TestInvalidArguments(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]func(*Gen){
		"range":           func(g *Gen) { g.IntRange("n", 1, 0) },
		"string":          func(g *Gen) { g.String("s", -1) },
		"slice":           func(g *Gen) { SliceOf(g, "xs", -1, func(*Gen) int { return 0 }) },
		"nil":             func(g *Gen) { SliceOf[int](g, "xs", 0, nil) },
		"string overflow": func(g *Gen) { g.String("s", math.MaxInt) },
		"slice overflow":  func(g *Gen) { SliceOf(g, "xs", math.MaxInt/2, func(*Gen) int { return 0 }) },
		"empty name":      func(g *Gen) { g.Bool("") },
		"invalid UTF8":    func(g *Gen) { g.String("\xff", 0) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := New(1, 0)
			defer func() {
				if recover() == nil {
					t.Fatal("expected panic")
				}
				if g.rng.Uint64() != New(1, 0).rng.Uint64() {
					t.Fatal("invalid input consumed randomness")
				}
			}()
			run(g)
		})
	}
}
