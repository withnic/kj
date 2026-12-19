package generation

import (
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"unicode/utf8"
)

type Gen struct {
	rng *rand.Rand
}

func New(seed int64, trial uint64) *Gen {
	return &Gen{rng: rand.New(rand.NewPCG(uint64(seed), trial))}
}

func checkName(name string) {
	if name == "" || !utf8.ValidString(name) {
		panic("generation: invalid name")
	}
}

func (g *Gen) coin() bool {
	return g.rng.Uint64()&1 == 1
}

func (g *Gen) Bool(name string) bool {
	checkName(name)
	return g.coin()
}

func (g *Gen) IntRange(name string, min, max int) int {
	checkName(name)
	if min > max {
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

func (g *Gen) length(maxLen int, size uintptr) int {
	if maxLen < 0 || maxLen == math.MaxInt || (size != 0 && uintptr(maxLen) > math.MaxInt/size) {
		panic("generation: invalid maxLen")
	}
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
	checkName(name)
	n := g.length(maxLen, utf8.UTFMax)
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
	checkName(name)
	if elem == nil {
		panic("generation: nil elem")
	}
	n := g.length(maxLen, reflect.TypeFor[T]().Size())
	values := []T{}
	for range n {
		values = append(values, elem(g))
	}
	return values
}
