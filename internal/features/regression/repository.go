package regression

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/withnic/kj/internal/features/machine"
	"github.com/withnic/kj/internal/shared/generation"
)

const maxBytes = 8 << 20

var invalid = errors.New("regression: invalid storage")
var storageMu sync.Mutex

type repository struct {
	path                string
	write               func(*os.File, []byte) (int, error)
	syncFile, closeFile func(*os.File) error
	rename              func(string, string) error
}

func NewStore(dir, name string) (Store, error) {
	if name == "" {
		name = ".kuji-regressions.json"
	}
	lower := strings.ToLower(name)
	base, _, _ := strings.Cut(lower, ".")
	base = strings.TrimRight(base, " ")
	if !utf8.ValidString(name) || !strings.HasSuffix(lower, ".json") || strings.HasPrefix(lower, ".env.") || strings.ContainsAny(name, "/\\:\x00<>\"|?*") || strings.IndexFunc(name, func(r rune) bool { return r < ' ' }) >= 0 {
		return nil, invalid
	}
	switch base {
	case "con", "prn", "aux", "nul", "conin$", "conout$", "clock$":
		return nil, invalid
	}
	if strings.HasPrefix(base, "com") || strings.HasPrefix(base, "lpt") {
		if strings.Contains("0123456789¹²³", base[3:]) && utf8.RuneCountInString(base[3:]) == 1 {
			return nil, invalid
		}
	}
	return &repository{filepath.Join(dir, name), (*os.File).Write, (*os.File).Sync, (*os.File).Close, os.Rename}, nil
}

func (r *repository) check() (bool, error) {
	info, err := os.Lstat(r.path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxBytes {
		return false, invalid
	}
	return true, nil
}

func (r *repository) load() (File, error) {
	exists, err := r.check()
	if !exists {
		return File{Version: Version}, err
	}
	f, err := os.Open(r.path)
	if err != nil {
		return File{}, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return File{}, err
	}
	return decode(b)
}

func (r *repository) Read(id ID) ([]Case, error) {
	storageMu.Lock()
	defer storageMu.Unlock()
	f, err := r.load()
	if rec := f.Lookup(id); err == nil && rec != nil {
		return rec.Cases, nil
	}
	return nil, err
}

func (r *repository) Update(d Delta) (int, error) {
	storageMu.Lock()
	defer storageMu.Unlock()
	f, err := r.load()
	if err != nil {
		return 0, err
	}
	count, changed := f.Apply(d)
	if !changed {
		return count, nil
	}
	b, err := encode(f)
	if err != nil {
		return 0, err
	}
	if err = r.replace(b); err != nil {
		return 0, err
	}
	return count, nil
}

func (r *repository) replace(b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(r.path), ".kj-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	n, err := r.write(tmp, b)
	if err == nil && n != len(b) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = r.syncFile(tmp)
	}
	closeErr := r.closeFile(tmp)
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if _, err = r.check(); err != nil {
		return err
	}
	return r.rename(tmp.Name(), r.path)
}

type object map[string]any

// Token で重複を検出し、整数を json.Number のまま保持する。
func readJSON(d *json.Decoder, depth int) (any, error) {
	// slice ごとに履歴配列・項目・elements 配列の 3 段を使う。
	const maxContainers = 3*generation.MaxDepth + 10
	if depth > maxContainers {
		return nil, invalid
	}
	token, err := d.Token()
	if err != nil || token == nil {
		return nil, invalid
	}
	switch token {
	case json.Delim('{'):
		o := object{}
		for d.More() {
			key, err := d.Token()
			k, ok := key.(string)
			if err != nil || !ok || o[k] != nil {
				return nil, invalid
			}
			o[k], err = readJSON(d, depth+1)
			if err != nil {
				return nil, err
			}
		}
		_, err = d.Token()
		return o, err
	case json.Delim('['):
		a := []any{}
		for d.More() {
			v, err := readJSON(d, depth+1)
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
		_, err = d.Token()
		return a, err
	default:
		return token, nil
	}
}

func decode(b []byte) (File, error) {
	if len(b) > maxBytes || !utf8.Valid(b) || !json.Valid(b) {
		return File{}, invalid
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	v, err := readJSON(d, 0)
	if err != nil {
		return File{}, err
	}
	root, _ := v.(object)
	tests, ok := root["tests"].([]any)
	if len(root) != 2 || root["version"] != json.Number("1") || !ok {
		return File{}, invalid
	}
	f := File{Version: Version}
	seen := map[ID]bool{}
	for _, item := range tests {
		o, _ := item.(object)
		test, _ := o["test"].(string)
		name, _ := o["name"].(string)
		id := ID{test, name}
		count, valid := integer(o["count"])
		reason, ok := o["error"].(string)
		cases, array := o["cases"].([]any)
		if len(o) != 5 || test == "" || name == "" || seen[id] || !valid || count < 0 || !ok || !array {
			return File{}, invalid
		}
		seen[id] = true
		r := Record{ID: id, Count: count, Error: reason}
		for _, raw := range cases {
			c, err := parseCase(raw)
			if err != nil {
				return File{}, err
			}
			r.Cases = append(r.Cases, c)
		}
		f.Tests = append(f.Tests, r)
	}
	return f, nil
}

func integer(v any) (int, bool) {
	n, _ := v.(json.Number)
	i, err := n.Int64()
	return int(i), err == nil && int64(int(i)) == i
}

func parseCase(v any) (Case, error) {
	o, _ := v.(object)
	seed, _ := o["seed"].(json.Number)
	s, err := seed.Int64()
	runs, ok := integer(o["runs"])
	if err != nil || !ok || runs <= 0 {
		return Case{}, invalid
	}
	c := Case{Seed: s, Runs: runs}
	switch o["kind"] {
	case Property:
		if len(o) != 4 {
			return Case{}, invalid
		}
		c.Kind = Property
		c.Input, err = parseHistory(o["input"], 1)
		return c, err
	case State:
		steps, ok := o["steps"].([]any)
		if !ok {
			return Case{}, invalid
		}
		c.Kind = State
		c.Steps = []machine.Step{}
		if terminal, present := o["terminal"]; present {
			if len(o) != 5 || terminal != "pre" && (terminal != "init" || len(steps) != 0) {
				return Case{}, invalid
			}
			c.Terminal = terminal.(string)
		} else if len(o) != 4 {
			return Case{}, invalid
		}
		for _, raw := range steps {
			step, _ := raw.(object)
			name, _ := step["action"].(string)
			h, err := parseHistory(step["input"], 1)
			if err != nil || len(step) != 2 || name == "" {
				return Case{}, invalid
			}
			c.Steps = append(c.Steps, machine.Step{Name: name, Args: h})
		}
		return c, nil
	}
	return Case{}, invalid
}

func parseHistory(v any, depth int) (generation.History, error) {
	items, ok := v.([]any)
	if !ok || len(items) > 0 && depth > generation.MaxDepth {
		return nil, invalid
	}
	h := generation.History{}
	for _, raw := range items {
		o, _ := raw.(object)
		kind, _ := o["kind"].(string)
		name, _ := o["name"].(string)
		if name == "" {
			return nil, invalid
		}
		e := generation.Entry{Kind: kind, Name: name}
		switch kind {
		case "int":
			lo, a := integer(o["min"])
			hi, b := integer(o["max"])
			n, c := integer(o["value"])
			if len(o) != 5 || !a || !b || !c || n < lo || n > hi {
				return nil, invalid
			}
			e.Min, e.Max, e.Value = lo, hi, n
		case "bool":
			value, ok := o["value"].(bool)
			if len(o) != 3 || !ok {
				return nil, invalid
			}
			e.Value = value
		case "string", "slice":
			limit, ok := integer(o["maxLen"])
			if len(o) != 4 || !ok || limit < 0 || limit == math.MaxInt {
				return nil, invalid
			}
			e.MaxLen = limit
			if kind == "string" {
				value, ok := o["value"].(string)
				if !ok || limit > math.MaxInt/utf8.UTFMax || utf8.RuneCountInString(value) > limit {
					return nil, invalid
				}
				e.Value = value
			} else {
				children, ok := o["elements"].([]any)
				if !ok || len(children) > limit {
					return nil, invalid
				}
				e.Elements = []generation.History{}
				for _, child := range children {
					sub, err := parseHistory(child, depth+1)
					if err != nil {
						return nil, err
					}
					e.Elements = append(e.Elements, sub)
				}
			}
		default:
			return nil, invalid
		}
		h = append(h, e)
	}
	return h, nil
}

func historyJSON(h generation.History, depth int) ([]object, error) {
	if depth > generation.MaxDepth && len(h) > 0 {
		return nil, invalid
	}
	items := []object{}
	for _, e := range h {
		if !utf8.ValidString(e.Name) {
			return nil, invalid
		}
		o := object{"kind": e.Kind, "name": e.Name}
		switch e.Kind {
		case "int":
			o["min"], o["max"] = e.Min, e.Max
		case "string":
			o["maxLen"] = e.MaxLen
		case "slice":
			children := [][]object{}
			for _, child := range e.Elements {
				sub, err := historyJSON(child, depth+1)
				if err != nil {
					return nil, err
				}
				children = append(children, sub)
			}
			o["maxLen"], o["elements"] = e.MaxLen, children
		}
		if e.Kind != "slice" {
			switch value := e.Value.(type) {
			case int, bool:
				o["value"] = value
			case string:
				if !utf8.ValidString(value) {
					return nil, invalid
				}
				o["value"] = value
			default:
				return nil, invalid
			}
		}
		items = append(items, o)
	}
	return items, nil
}

func encode(f File) ([]byte, error) {
	tests := []object{}
	for _, r := range f.Tests {
		if !utf8.ValidString(r.Test) || !utf8.ValidString(r.Name) || !utf8.ValidString(r.Error) {
			return nil, invalid
		}
		cases := []object{}
		for _, c := range r.Cases {
			if c.Kind == Property && c.Steps != nil || c.Kind == State && c.Input != nil {
				return nil, invalid
			}
			o := object{"kind": c.Kind, "seed": c.Seed, "runs": c.Runs}
			if c.Terminal != "" {
				o["terminal"] = c.Terminal
			}
			if c.Kind == Property {
				h, err := historyJSON(c.Input, 1)
				if err != nil {
					return nil, err
				}
				o["input"] = h
			} else {
				steps := []object{}
				for _, step := range c.Steps {
					if !utf8.ValidString(step.Name) {
						return nil, invalid
					}
					h, err := historyJSON(step.Args, 1)
					if err != nil {
						return nil, err
					}
					steps = append(steps, object{"action": step.Name, "input": h})
				}
				o["steps"] = steps
			}
			cases = append(cases, o)
		}
		tests = append(tests, object{"test": r.Test, "name": r.Name, "count": r.Count, "error": r.Error, "cases": cases})
	}
	b, err := json.Marshal(object{"version": f.Version, "tests": tests})
	if err != nil {
		return nil, err
	}
	b = append(b, '\n')
	if _, err = decode(b); err != nil {
		return nil, err
	}
	return b, nil
}

// MarshalHistory は報告でも保存と同じ形式を使う。
func MarshalHistory(h generation.History) ([]byte, error) {
	items, err := historyJSON(h, 1)
	if err != nil {
		return nil, err
	}
	return json.Marshal(items)
}
