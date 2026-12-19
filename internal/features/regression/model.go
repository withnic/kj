package regression

import (
	"github.com/withnic/kj/internal/features/machine"
	"github.com/withnic/kj/internal/shared/generation"
	"github.com/withnic/kj/internal/shared/trial"
)

const (
	Version  = 1
	Property = "property"
	State    = "state"
)

type ID struct{ Test, Name string }
type Case struct {
	Kind     string
	Seed     int64
	Runs     int
	Input    generation.History
	Steps    []machine.Step
	Terminal string
}
type Record struct {
	ID
	Count int
	Error string
	Cases []Case
}
type File struct {
	Version int
	Tests   []Record
}

// Delta は一実行分。Failure が nil なら成功。
type Delta struct {
	ID
	Case    Case
	Failure *trial.Failure
}

// Read は不変の保存例を返す。Update は排他下で最新版に Apply し、保存後の回数を返す。
type Store interface {
	Read(ID) ([]Case, error)
	Update(Delta) (int, error)
}

type Mode int

const (
	Normal Mode = iota
	OnlyRegressions
	ExplicitSeed
)

type Result struct {
	Delta
	Replayed bool
	Count    int
	Status   string
}
