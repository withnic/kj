package regression

import (
	"errors"
	"math"
	"reflect"
	"strings"

	"github.com/withnic/kj/internal/shared/trial"
)

const (
	notificationThreshold = 3
	maxReason             = 512
)

var ErrReplay = errors.New("regression: replay mismatch")

func Normalize(reason string) string {
	reason = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(reason)
	r := []rune(reason)
	return string(r[:min(len(r), maxReason)])
}

func (f *File) Lookup(id ID) *Record {
	for i := range f.Tests {
		if f.Tests[i].ID == id {
			return &f.Tests[i]
		}
	}
	return nil
}

// Apply は検証済みの最新版に差分を反映し、回数と書き込みの要否を返す。
func (f *File) Apply(d Delta) (int, bool) {
	r := f.Lookup(d.ID)
	if d.Failure == nil {
		if r == nil || (r.Count == 0 && r.Error == "") {
			return 0, false
		}
		r.Count, r.Error = 0, ""
		return 0, true
	}
	if r == nil {
		f.Tests = append(f.Tests, Record{ID: d.ID})
		r = &f.Tests[len(f.Tests)-1]
	}
	reason := Normalize(d.Failure.Reason)
	if r.Error != reason {
		r.Count = 0
	}
	r.Error = reason
	if r.Count < math.MaxInt {
		r.Count++
	}
	for _, c := range r.Cases {
		if c.Kind == d.Case.Kind && c.Terminal == d.Case.Terminal && reflect.DeepEqual(c.Input, d.Case.Input) && reflect.DeepEqual(c.Steps, d.Case.Steps) {
			return r.Count, true
		}
	}
	r.Cases = append(r.Cases, d.Case)
	return r.Count, true
}

type Replay func(Case) (*trial.Failure, bool)
type Search func() (Case, *trial.Failure, error)

// Run は検証済みのモードで保存例を再生し、必要なら縮小込みの探索を一度呼ぶ。
func Run(store Store, id ID, kind string, mode Mode, replay Replay, search Search) (Result, error) {
	cases, err := store.Read(id)
	if err != nil {
		return Result{}, err
	}
	result := Result{Delta: Delta{ID: id}}
	if mode != ExplicitSeed {
		for _, c := range cases {
			if c.Kind != kind {
				return Result{}, ErrReplay
			}
			failure, matched := replay(c)
			if !matched {
				return Result{}, ErrReplay
			}
			if failure != nil {
				result.Case, result.Failure, result.Replayed = c, failure, true
				break
			}
		}
	}
	if !result.Replayed && mode != OnlyRegressions {
		result.Case, result.Failure, err = search()
		if err != nil {
			return Result{}, err
		}
	}
	if result.Failure != nil {
		result.Status = "fail"
	}
	result.Count, err = store.Update(result.Delta)
	if err == nil && result.Failure != nil && result.Count >= notificationThreshold {
		result.Status = "spec_conflict_or_stuck"
	}
	return result, err
}
