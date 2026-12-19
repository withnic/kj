package kj

import (
	"testing"

	"github.com/withnic/kj/internal/features/machine"
	"github.com/withnic/kj/internal/features/regression"
	"github.com/withnic/kj/internal/shared/trial"
)

// SMConfig configures CheckStateMachine. MaxSteps defaults to 30.
type SMConfig struct {
	Iterations     int
	MaxSteps       int
	Seed           int64
	HasSeed        bool
	MaxShrinkSteps int
	RegressionFile string
	Format         string
}

// Action defines a transition. A nil Pre always allows the action.
type Action[M any] struct {
	Name string
	Pre  func(M) bool
	Gen  func(*Gen) any
	Run  func(M, any) error
}

// CheckStateMachine checks invariant after each successful transition.
func CheckStateMachine[M any](t *testing.T, name string, cfg SMConfig, initModel func() M, actions []Action[M], invariant func(M) error) {
	t.Helper()
	m := machine.Machine[M]{InitModel: initModel, Invariant: invariant, MaxSteps: cfg.MaxSteps}
	for _, a := range actions {
		m.Actions = append(m.Actions, machine.Action[M](a))
	}
	if m.Validate() != nil {
		t.Error(invalidConfig)
		return
	}
	var site panicSite
	m.InitModel = func() M { defer site.capture(); return initModel() }
	m.Invariant = func(model M) error { defer site.capture(); return invariant(model) }
	for i, a := range actions {
		if a.Pre != nil {
			m.Actions[i].Pre = func(model M) bool { defer site.capture(); return a.Pre(model) }
		}
		m.Actions[i].Gen = func(g *Gen) any { defer site.capture(); return a.Gen(g) }
		m.Actions[i].Run = func(model M, arg any) error { defer site.capture(); return a.Run(model, arg) }
	}
	common := Config{cfg.Iterations, cfg.Seed, cfg.HasSeed, cfg.MaxShrinkSteps, cfg.RegressionFile, cfg.Format}
	execute(t, name, common, regression.State, &site, func(c regression.Case) (*trial.Failure, bool) {
		f, ok := m.Replay(c.Steps, c.Terminal)
		if f == nil {
			return nil, ok
		}
		return &f.Failure, ok
	}, func(c Config) (regression.Case, *trial.Failure, int, error) {
		for i := range c.Iterations {
			r, err := m.Run(c.Seed, uint64(i))
			if err != nil {
				return regression.Case{}, nil, 0, err
			}
			if r.Failure != nil {
				minimal, n := m.Shrink(r, c.MaxShrinkSteps)
				return regression.Case{Kind: regression.State, Seed: c.Seed, Runs: i + 1, Steps: minimal.Steps, Terminal: minimal.Terminal}, &minimal.Failure.Failure, n, nil
			}
		}
		return regression.Case{}, nil, 0, nil
	})
}
