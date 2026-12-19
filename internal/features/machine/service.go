package machine

import (
	"errors"
	"slices"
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
	result, valid := m.execute(generation.New(seed, index), nil)
	if !valid {
		return Result{}, generation.ErrInvalid
	}
	return result, nil
}

// Replay は保存された操作列を直接実行し、履歴不一致なら false を返す。
func (m Machine[M]) Replay(steps []Step, terminal string) (*Failure, bool) {
	if m.Validate() != nil || (terminal == "init" && len(steps) != 0) ||
		(terminal != "" && terminal != "init" && terminal != "pre") {
		return nil, false
	}
	m.MaxSteps = len(steps)
	result, matched := m.execute(nil, &Result{Steps: steps, Terminal: terminal})
	if !matched {
		return nil, false
	}
	return result.Failure, true
}

func (m Machine[M]) execute(g *generation.Gen, replay *Result) (Result, bool) {
	matched := true
	result := Result{Steps: []Step{}}
	role, name := "init", ""
	var args *generation.Gen
	failure := trial.Capture(func() error {
		model := m.InitModel()
		allowed := make([]Action[M], 0, len(m.Actions))
		for pos := 0; ; pos++ {
			terminal := pos == m.MaxSteps
			if terminal && (replay == nil || replay.Terminal != "pre") {
				return nil
			}
			allowed = allowed[:0]
			role = "pre"
			for _, a := range m.Actions {
				name = a.Name
				if a.Pre == nil || a.Pre(model) {
					allowed = append(allowed, a)
				}
			}
			if terminal {
				return nil
			}
			var a Action[M]
			var arg any
			if replay == nil {
				if len(allowed) == 0 {
					return nil
				}
				i, input := generation.Select(g, len(allowed))
				a = allowed[i]
				role, name, args = "gen", a.Name, input
				result.Steps = append(result.Steps, Step{Name: name})
				arg = a.Gen(args)
				if generation.Invalid(args) {
					matched = false
					return nil
				}
				result.Steps[pos].Args = generation.Recorded(args)
			} else {
				step := replay.Steps[pos]
				i := slices.IndexFunc(allowed, func(a Action[M]) bool { return a.Name == step.Name })
				if i < 0 {
					matched = false
					return nil
				}
				a = allowed[i]
				role, name = "gen", a.Name
				matched = generation.Replay(step.Args, func(input *generation.Gen) { arg = a.Gen(input) })
				if !matched {
					return nil
				}
			}
			role = "run"
			if err := a.Run(model, arg); err != nil {
				return err
			}
			role = "invariant"
			if err := m.Invariant(model); err != nil {
				return err
			}
		}
	})
	if failure != nil {
		result.Failure = &Failure{*failure, role, name}
		switch role {
		case "init", "pre":
			result.Terminal = role
		case "gen":
			if replay == nil {
				result.Steps[len(result.Steps)-1].Args = generation.Recorded(args)
			}
		}
	}
	return result, matched && (args == nil || !generation.Invalid(args))
}
