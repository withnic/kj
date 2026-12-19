package generation

import (
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
)

func TestHistoryOrder(t *testing.T) {
	t.Parallel()
	g := New(42, 0)
	a, b := g.Bool("x"), g.Bool("x")
	want := History{{Kind: "bool", Name: "x", Value: a}, {Kind: "bool", Name: "x", Value: b}}
	if !reflect.DeepEqual(Recorded(g), want) {
		t.Fatal(Recorded(g))
	}
	want[0].Value = true
	want[1].Value = false
	if !Replay(want, func(g *Gen) {
		if !g.Bool("x") || g.Bool("x") {
			t.Fatal("wrong order")
		}
	}) {
		t.Fatal("mismatch")
	}
	for trial := range 64 {
		g = New(42, uint64(trial))
		xs := SliceOf(g, "c", 1, func(*Gen) int { return 7 })
		if len(xs) == 1 {
			if !reflect.DeepEqual(Recorded(g)[0].Elements, []History{{}}) {
				t.Fatal(Recorded(g))
			}
			if !Replay(Recorded(g), func(r *Gen) {
				if !reflect.DeepEqual(xs, SliceOf(r, "c", 1, func(*Gen) int { return 7 })) {
					t.Fatal("constant")
				}
			}) {
				t.Fatal("empty child")
			}
			return
		}
	}
	t.Fatal("no element")
}

func TestHistoryRoundTrip(t *testing.T) {
	t.Parallel()
	type item struct {
		N int
		S string
		B bool
	}
	draw := func(g *Gen) [][]item {
		return SliceOf(g, "outer", 4, func(g *Gen) []item {
			return SliceOf(g, "inner", 4, func(g *Gen) item {
				return item{g.IntRange("n", math.MinInt, math.MaxInt), g.String("s", 6), g.Bool("b")}
			})
		})
	}
	mutated := false
	for i := range 64 {
		g := New(42, uint64(i))
		xs := draw(g)
		want := draw(New(42, uint64(i)))
		if len(xs) > 0 && len(xs[0]) > 0 {
			xs[0][0].B = !xs[0][0].B
			xs[0] = nil
			mutated = true
		}
		if !Replay(Recorded(g), func(r *Gen) {
			if got := draw(r); !reflect.DeepEqual(got, want) {
				t.Fatalf("%v != %v", got, want)
			}
		}) {
			t.Fatalf("trial %d", i)
		}
	}
	if !mutated {
		t.Fatal("no nested element")
	}
}

func TestHistoryMismatch(t *testing.T) {
	t.Parallel()
	a := Entry{Kind: "int", Name: "i", Min: -1, Max: 1, Value: 1}
	b := Entry{Kind: "string", Name: "s", MaxLen: 1, Value: "界"}
	draw := func(g *Gen) { g.IntRange("i", -1, 1); g.String("s", 1) }
	if !Replay(History{a, b}, draw) {
		t.Fatal("valid")
	}
	for i, h := range []History{nil, {}, {a}, {a, b, b}, {b, a},
		{{Kind: "bool", Name: "i", Value: true}, b},
		{{Kind: "int", Name: "j", Min: -1, Max: 1, Value: 1}, b},
		{{Kind: "int", Name: "i", Min: -1, Max: 1, Value: 1.0}, b},
		{{Kind: "int", Name: "i", Min: -1, Max: 1, Value: 2}, b},
		{{Kind: "int", Name: "i", Min: 0, Max: 1, Value: 1}, b},
		{a, {Kind: "string", Name: "s", MaxLen: 1, Value: "界界"}},
		{a, {Kind: "string", Name: "s", MaxLen: 1, Value: "\xff"}},
	} {
		if Replay(h, draw) {
			t.Errorf("accepted %d", i)
		}
	}
	for _, children := range [][]History{nil, {nil}, {{}}, {{a, b, a}}, {{a, b}, {a, b}}} {
		if Replay(History{{Kind: "slice", Name: "x", MaxLen: 1, Elements: children}}, func(g *Gen) {
			SliceOf(g, "x", 1, func(g *Gen) int { draw(g); return 0 })
		}) {
			t.Errorf("accepted %v", children)
		}
	}
	defer func() {
		if recover() != "property" {
			t.Fatal("lost user panic")
		}
	}()
	Replay(History{a, b}, func(g *Gen) { draw(g); panic("property") })
}

type fixedSource struct{}

func (fixedSource) Uint64() uint64 { return math.MaxUint64 }

func TestHistoryDepth(t *testing.T) {
	t.Parallel()
	var draw func(*Gen, int) bool
	draw = func(g *Gen, n int) bool {
		if n == 1 {
			return g.Bool("b")
		}
		return SliceOf(g, "x", 1, func(g *Gen) bool { return draw(g, n-1) })[0]
	}
	g := New(0, 0)
	g.rng = rand.New(fixedSource{})
	draw(g, 64)
	h := Recorded(g)
	if !Replay(h, func(g *Gen) { draw(g, 64) }) {
		t.Fatal("64 rejected")
	}
	deep := History{{Kind: "slice", Name: "x", MaxLen: 1, Elements: []History{h}}}
	if Replay(deep, func(g *Gen) { draw(g, 65) }) {
		t.Fatal("65 accepted")
	}
	defer func() {
		if recover() != "generation: depth limit exceeded" {
			t.Fatal("generated depth 65")
		}
	}()
	draw(g, 65)
}
