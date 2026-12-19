package property

import (
	"fmt"

	"github.com/withnic/kj/internal/shared/generation"
)

const (
	defaultIterations  = 100
	defaultShrinkSteps = 100
)

type Check func(*generation.Gen) error

type Failure struct {
	Panic  bool
	Reason string
}

type Result struct {
	Runs, ShrinkSteps int
	Input             generation.History
	Failure           *Failure
}

// Run は検証済みの設定で探索し、最初の反例だけを縮小する。
func Run(seed int64, iterations, maxShrinkSteps int, check Check) Result {
	if iterations == 0 {
		iterations = defaultIterations
	}
	if maxShrinkSteps == 0 {
		maxShrinkSteps = defaultShrinkSteps
	}
	for i := range iterations {
		g := generation.New(seed, uint64(i))
		failure := capture(func() error { return check(g) })
		if failure == nil {
			continue
		}
		input := generation.Recorded(g)
		steps := generation.Shrink(input, maxShrinkSteps, func() bool {
			got, matched := Replay(input, check)
			return matched && got != nil && *got == *failure
		})
		return Result{Runs: i + 1, Input: input, Failure: failure, ShrinkSteps: steps}
	}
	return Result{Runs: iterations}
}

// Replay の第2戻り値は履歴が完全に一致したかを示す。
func Replay(input generation.History, check Check) (*Failure, bool) {
	matched := true
	failure := capture(func() error {
		var err error
		matched = generation.Replay(input, func(g *generation.Gen) { err = check(g) })
		if !matched {
			return nil
		}
		return err
	})
	return failure, matched
}

func capture(run func() error) (failure *Failure) {
	defer func() {
		if p := recover(); p != nil {
			failure = &Failure{Panic: true, Reason: fmt.Sprint(p)}
		}
	}()
	if err := run(); err != nil {
		return &Failure{Reason: err.Error()}
	}
	return nil
}
