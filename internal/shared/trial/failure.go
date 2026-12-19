package trial

import "fmt"

type Failure struct {
	Panic  bool
	Reason string
}

func Capture(run func() error) (failure *Failure) {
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
