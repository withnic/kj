package generation

import (
	"errors"
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"unicode/utf8"
)

type Gen struct {
	rng *rand.Rand
	frame
	depth           int
	replay, invalid bool
}

var ErrInvalid = errors.New("generation: invalid input")

func Invalid(g *Gen) bool { return g.invalid }

func New(seed int64, trial uint64) *Gen {
	return &Gen{frame: frame{history: History{}}, rng: rand.New(rand.NewPCG(uint64(seed), trial))}
}

func (g *Gen) coin() bool {
	return g.rng.Uint64()&1 == 1
}

func (g *Gen) Bool(name string) bool {
	return scalar(g, Entry{Kind: "bool", Name: name}, g.coin, nil)
}

func (g *Gen) IntRange(name string, min, max int) int {
	return scalar(g, Entry{Kind: "int", Name: name, Min: min, Max: max}, func() int { return g.integer(min, max) }, func(v int) bool { return v >= min && v <= max })
}

func (g *Gen) integer(min, max int) int {
	if min > max {
		g.invalid = true
		panic("generation: reversed range")
	}
	if min == max {
		return min
	}
	if g.coin() {
		edges := []int{min, max, min + 1, max - 1}
		if min <= 0 && max >= 0 {
			edges = append(edges, 0)
		}
		return edges[g.rng.IntN(len(edges))]
	}
	// 符号なしの差で幅を求め、全幅だけは乱数を直接使う。
	span := uint(max) - uint(min)
	if span == math.MaxUint {
		return int(g.rng.Uint())
	}
	return int(uint(min) + g.rng.UintN(span+1))
}

func validLength(maxLen int, size uintptr) bool {
	return maxLen >= 0 && maxLen < math.MaxInt && (size == 0 || uintptr(maxLen) <= math.MaxInt/size)
}

func (g *Gen) length(maxLen int) int {
	if maxLen == 0 {
		return 0
	}
	if g.coin() {
		edges := [...]int{0, 1, maxLen}
		return edges[g.rng.IntN(len(edges))]
	}
	return g.rng.IntN(maxLen + 1)
}

func (g *Gen) String(name string, maxLen int) string {
	return scalar(g, Entry{Kind: "string", Name: name, MaxLen: maxLen}, func() string {
		if !validLength(maxLen, utf8.UTFMax) {
			g.invalid = true
			panic("generation: invalid maxLen")
		}
		return g.text(maxLen)
	}, func(v string) bool {
		return validLength(maxLen, utf8.UTFMax) && utf8.ValidString(v) && utf8.RuneCountInString(v) <= maxLen
	})
}

func (g *Gen) text(maxLen int) string {
	n := g.length(maxLen)
	var b strings.Builder
	for range n {
		if g.coin() {
			edges := [...]rune{'\x00', 'A', '界', '🙂'}
			b.WriteRune(edges[g.rng.IntN(len(edges))])
		} else {
			const first, last = ' ', '~'
			b.WriteRune(first + g.rng.Int32N(last-first+1))
		}
	}
	return b.String()
}

func SliceOf[T any](g *Gen, name string, maxLen int, elem func(*Gen) T) []T {
	if elem == nil {
		g.invalid = true
		panic("generation: nil elem")
	}
	e := g.begin(Entry{Kind: "slice", Name: name, MaxLen: maxLen})
	valid := validLength(maxLen, reflect.TypeFor[T]().Size())
	n := len(e.Elements)
	if g.replay {
		g.require(valid && e.Value == nil && len(e.Elements) <= maxLen)
	} else {
		if !valid {
			g.invalid = true
			panic("generation: invalid maxLen")
		}
		n = g.length(maxLen)
		e.Elements = []History{}
		defer func() { g.history = append(g.history, e) }()
	}

	values := []T{}
	// elem が panic しても後続の未消費要素を検出する。
	started := 0
	if g.replay {
		defer func() { g.require(started == n) }()
	}
	for i := range n {
		if g.replay {
			g.require(e.Elements[i] != nil)
		} else {
			e.Elements = append(e.Elements, History{})
		}
		started++
		values = append(values, element(g, &e.Elements[i], elem))
	}
	return values
}

// Select は試行の乱数列から候補を選び、引数用に独立した履歴を開始する。
func Select(g *Gen, count int) (int, *Gen) {
	return g.rng.IntN(count), &Gen{rng: g.rng, frame: frame{history: History{}}}
}
