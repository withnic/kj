package generation

import (
	"iter"
	"slices"
)

const halfDivisor = 2

type shrinker struct {
	steps, limit int
	keep         func() bool
}

// Shrink は候補を一時的に h に反映し、keep が認めた変更だけを残す。
// 戻り値は不一致も含む再生回数。
func Shrink(h History, limit int, keep func() bool) int {
	s := shrinker{limit: limit, keep: keep}
	for s.steps < limit && s.improve(h) {
	}
	return s.steps
}

func (s *shrinker) improve(h History) bool {
	for i, original := range h {
		for candidate := range smaller(original) {
			h[i] = candidate
			s.steps++
			if s.keep() {
				return true
			}
			h[i] = original
			if s.steps >= s.limit {
				return false
			}
		}
		for _, child := range original.Elements {
			if s.improve(child) {
				return true
			}
			if s.steps >= s.limit {
				return false
			}
		}
	}
	return false
}

func smaller(e Entry) iter.Seq[Entry] {
	return func(yield func(Entry) bool) {
		switch v := e.Value.(type) {
		case int:
			target := max(e.Min, min(0, e.Max))
			if target == v {
				return
			}
			e.Value = target
			if !yield(e) {
				return
			}
			// 差は常に元の値と同符号で、最小 int でも絶対値を取らない。
			for delta := (v - target) / halfDivisor; delta != 0; delta /= halfDivisor {
				e.Value = v - delta
				if !yield(e) {
					return
				}
			}
		case bool:
			if v {
				e.Value = false
				yield(e)
			}
		case string:
			for s := range shorter([]rune(v)) {
				e.Value = string(s)
				if !yield(e) {
					return
				}
			}
		case nil:
			for children := range shorter(e.Elements) {
				e.Elements = children
				if !yield(e) {
					return
				}
			}
		}
	}
}

func shorter[T any](values []T) iter.Seq[[]T] {
	return func(yield func([]T) bool) {
		n := len(values)
		if n == 0 || !yield([]T{}) || n == 1 {
			return
		}
		if !yield(values[:n/halfDivisor]) {
			return
		}
		for i := range values {
			if i == n-1 && n-1 == n/halfDivisor {
				continue
			}
			if !yield(slices.Delete(slices.Clone(values), i, i+1)) {
				return
			}
		}
	}
}
