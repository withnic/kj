package kj

import "github.com/withnic/kj/internal/shared/generation"

// Gen generates and records values for one trial.
type Gen = generation.Gen

// SliceOf generates a slice with at most maxLen elements.
func SliceOf[T any](g *Gen, name string, maxLen int, elem func(*Gen) T) []T {
	return generation.SliceOf(g, name, maxLen, elem)
}
