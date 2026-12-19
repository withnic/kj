package regression

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/withnic/kj/internal/features/machine"
	"github.com/withnic/kj/internal/shared/generation"
	"github.com/withnic/kj/internal/shared/trial"
)

func testRepo(t *testing.T, dir string) *repository {
	t.Helper()
	s, err := NewStore(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	return s.(*repository)
}
func sampleDelta(name string) Delta {
	return Delta{ID: ID{"Test", name}, Failure: &trial.Failure{Reason: "failed"}, Case: Case{Kind: Property, Seed: math.MinInt64, Runs: 1, Input: generation.History{}}}
}
func TestRepositoryRoundTrip(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	r := testRepo(t, dir)
	d := sampleDelta("one")
	if got, err := r.Read(d.ID); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	if _, err := r.Update(Delta{ID: d.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(r.path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	h := generation.History{
		{Kind: "int", Name: "x", Min: -1, Max: 2, Value: 1},
		{Kind: "slice", Name: "list", MaxLen: 2, Elements: []generation.History{{}, {{Kind: "bool", Name: "b", Value: false}, {Kind: "string", Name: "s", MaxLen: 1, Value: "字"}}}},
	}
	d.Case.Input = h
	for i, c := range []Case{d.Case, {Kind: State, Seed: math.MaxInt64, Runs: 2, Steps: []machine.Step{{Name: "go", Args: h}}, Terminal: "pre"}} {
		d.Name = fmt.Sprint(i)
		d.Case = c
		if n, err := r.Update(d); n != 1 || err != nil {
			t.Fatal(n, err)
		}
		if got, err := testRepo(t, dir).Read(d.ID); err != nil || !reflect.DeepEqual(got, []Case{c}) {
			t.Fatal(got, err)
		}
	}
}

func TestRepositoryParallel(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const total = 24
	t.Run("writers", func(t *testing.T) {
		for i := range total {
			name := fmt.Sprint(i)
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				if _, err := testRepo(t, dir).Update(sampleDelta(name)); err != nil {
					t.Fatal(err)
				}
			})
		}
	})
	r := testRepo(t, dir)
	for i := range total {
		d := sampleDelta(fmt.Sprint(i))
		if got, err := r.Read(d.ID); err != nil || !reflect.DeepEqual(got, []Case{d.Case}) {
			t.Fatal(i, got, err)
		}
	}
}

func unchanged(t *testing.T, r *repository, b []byte) {
	t.Helper()
	got, err := os.ReadFile(r.path)
	if err != nil || !bytes.Equal(got, b) {
		t.Fatal("original changed", err)
	}
	files, err := os.ReadDir(filepath.Dir(r.path))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
}
func TestRepositoryCorrupt(t *testing.T) {
	t.Parallel()
	const record = `{"test":"T","name":"n","count":0,"error":"","cases":[{"kind":"property","seed":0,"runs":1,"input":[]}]}`
	wrap := func(s string) string { return `{"version":1,"tests":[` + s + `]}` }
	for i, s := range []string{"", "{", wrap("") + "0", wrap("") + "\xff", wrap(record + "," + record), `{"version":2,"tests":[]}`, `{"version":1,"version":1,"tests":[]}`, `{"version":1,"tests":null}`, `{"version":1,"tests":[],"x":1}`, wrap(strings.Replace(record, `"seed":0,`, "", 1)), wrap(strings.Replace(record, `"runs":1`, `"runs":0`, 1)), wrap(strings.Replace(record, `"count":0`, `"count":-1`, 1)), wrap(strings.Replace(record, "input", "steps", 1)), wrap(strings.Replace(record, "[]", `[{"kind":"int","name":"x","min":0,"max":1,"value":2}]`, 1))} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			r := testRepo(t, t.TempDir())
			b := []byte(s)
			if err := os.WriteFile(r.path, b, 0600); err != nil {
				t.Fatal(err)
			}
			d := sampleDelta("new")
			if _, err := r.Read(d.ID); err == nil {
				t.Fatal("accepted corruption")
			}
			if _, err := r.Update(d); err == nil {
				t.Fatal("overwrote corruption")
			}
			unchanged(t, r, b)
		})
	}
}

func TestRepositoryLimits(t *testing.T) {
	t.Parallel()
	r := testRepo(t, t.TempDir())
	d := sampleDelta("x")
	if _, err := r.Update(d); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(r.path)
	if err != nil {
		t.Fatal(err)
	}
	d.Name = strings.Repeat("x", maxBytes-int(info.Size())+1)
	other := testRepo(t, t.TempDir())
	if _, err := other.Update(d); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(other.path)
	if err != nil || len(b) != maxBytes {
		t.Fatal(len(b), err)
	}
	if got, err := other.Read(d.ID); err != nil || len(got) != 1 {
		t.Fatal(err)
	}
	d.Name += "x"
	if _, err := testRepo(t, t.TempDir()).Update(d); err == nil {
		t.Fatal("oversize write")
	}
	if _, err := other.Update(sampleDelta("extra")); err == nil {
		t.Fatal("oversize append")
	}
	unchanged(t, other, b)
	b = append(b, ' ')
	if err := os.WriteFile(other.path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := other.Read(d.ID); err == nil {
		t.Fatal("oversize read")
	}
	if _, err := other.Update(d); err == nil {
		t.Fatal("oversize update")
	}
	unchanged(t, other, b)
}
func TestRepositoryDepth(t *testing.T) {
	t.Parallel()
	h := generation.History{}
	for i := 1; i <= generation.MaxDepth+1; i++ {
		h = generation.History{{Kind: "slice", Name: "x", MaxLen: 1, Elements: []generation.History{h}}}
		if i >= generation.MaxDepth {
			d := sampleDelta("nested")
			d.Case.Input = h
			_, err := testRepo(t, t.TempDir()).Update(d)
			if (err == nil) != (i == generation.MaxDepth) {
				t.Fatal(i, err)
			}
		}
	}
}

func TestRepositoryPaths(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, name := range []string{"../x.json", `..\x.json`, "a/b.json", `a\b.json`, "/x.json", `C:\x.json`, "C:x.json", "a:stream.json", "nul.json", "Com1.x.json", "lpt².json", "aux .json", "CONOUT$.json", ".env", ".ENV.x.json", "a.json ", "a.json.", "x\x00.json", "x.txt"} {
		if _, err := NewStore(dir, name); err == nil {
			t.Error(name)
		}
	}
	for _, link := range []bool{true, false} {
		r := testRepo(t, t.TempDir())
		if link {
			target := testRepo(t, dir)
			if _, err := target.Update(sampleDelta("target")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target.path, r.path); err != nil {
				t.Fatal(err)
			}
		} else if err := os.Mkdir(r.path, 0700); err != nil {
			t.Fatal(err)
		}
		d := sampleDelta("unsafe")
		if _, err := r.Read(d.ID); err == nil {
			t.Fatal("unsafe read")
		}
		if _, err := r.Update(d); err == nil {
			t.Fatal("unsafe write")
		}
	}
}

func TestRepositoryFailure(t *testing.T) {
	t.Parallel()
	for _, op := range []string{"write", "sync", "close", "rename"} {
		t.Run(op, func(t *testing.T) {
			t.Parallel()
			r := testRepo(t, t.TempDir())
			d := sampleDelta("old")
			if _, err := r.Update(d); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(r.path)
			if err != nil {
				t.Fatal(err)
			}
			fault := errors.New(op)
			switch op {
			case "write":
				r.write = func(f *os.File, b []byte) (int, error) { n, _ := f.Write(b[:1]); return n, fault }
			case "sync":
				r.syncFile = func(*os.File) error { return fault }
			case "close":
				r.closeFile = func(f *os.File) error { return errors.Join(f.Close(), fault) }
			case "rename":
				r.rename = func(string, string) error { return fault }
			}
			if _, err := r.Update(d); !errors.Is(err, fault) {
				t.Fatal(err)
			}
			unchanged(t, r, b)
		})
	}
}
