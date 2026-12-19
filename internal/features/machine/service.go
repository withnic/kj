package machine

import (
	"errors"
	"unicode/utf8"

	"github.com/withnic/kj/internal/shared/generation"
	"github.com/withnic/kj/internal/shared/trial"
)

const defaultSteps = 30

type Action[M any] struct {
	Name string
	Pre  func(M) bool
	Gen  func(*generation.Gen) any
	Run  func(M, any) error
}

type Machine[M any] struct {
	InitModel func() M
	Actions   []Action[M]
	Invariant func(M) error
	MaxSteps  int
}

type Step struct {
	Name string
	Args generation.History
}

type Failure struct {
	trial.Failure
	Role, Action string
}

type Result struct {
	Steps    []Step
	Terminal string
	Failure  *Failure
}

func (m Machine[M]) Validate() error {
	if m.InitModel == nil || m.Invariant == nil || len(m.Actions) == 0 || m.MaxSteps < 0 {
		return errors.New("machine: invalid configuration")
	}
	seen := make(map[string]bool)
	for _, a := range m.Actions {
		if a.Name == "" || !utf8.ValidString(a.Name) || seen[a.Name] || a.Gen == nil || a.Run == nil {
			return errors.New("machine: invalid action")
		}
		seen[a.Name] = true
	}
	return nil
}

// Run はモデルを初期化し、指定された 0 始まりの試行を一度だけ実行する。
func (m Machine[M]) Run(seed int64, index uint64) (Result, error) {
	if err := m.Validate(); err != nil {
		return Result{}, err
	}
	if m.MaxSteps == 0 {
		m.MaxSteps = defaultSteps
	}
	g := generation.New(seed, index)
	result := Result{Steps: []Step{}}
	role, name := "init", ""
	var args *generation.Gen
	failure := trial.Capture(func() error {
		model := m.InitModel()
		allowed := make([]Action[M], 0, len(m.Actions))
		for range m.MaxSteps {
			allowed = allowed[:0]
			role = "pre"
			for _, a := range m.Actions {
				name = a.Name
				if a.Pre == nil || a.Pre(model) {
					allowed = append(allowed, a)
				}
			}
			if len(allowed) == 0 {
				return nil
			}
			i, input := generation.Select(g, len(allowed))
			a := allowed[i]
			role, name, args = "gen", a.Name, input
			result.Steps = append(result.Steps, Step{Name: name})
			arg := a.Gen(args)
			result.Steps[len(result.Steps)-1].Args = generation.Recorded(args)
			role = "run"
			if err := a.Run(model, arg); err != nil {
				return err
			}
			role = "invariant"
			if err := m.Invariant(model); err != nil {
				return err
			}
		}
		return nil
	})
	if failure != nil {
		result.Failure = &Failure{*failure, role, name}
		switch role {
		case "init", "pre":
			result.Terminal = role
		case "gen":
			result.Steps[len(result.Steps)-1].Args = generation.Recorded(args)
		}
	}
	return result, nil
}
