package kj_test

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/withnic/kj"
)

const label = "x'\n$.*"

func TestChild(t *testing.T) {
	if testing.Short() {
		t.Skip("medium: starts processes")
	}
	t.Parallel()
	mode := os.Getenv("KJ_CHILD_MODE")
	if mode == "" {
		return
	}
	run := func(t *testing.T) {
		t.Parallel()
		fail := func() error {
			switch mode {
			case "pass":
				return nil
			case "storage":
				if err := os.MkdirAll(".kuji-regressions.json", 0700); err != nil {
					t.Fatal(err)
				}
			case "long":
				panic("boom\n" + strings.Repeat("界", 600))
			}
			return errors.New("violation\nfound")
		}
		generate := func(g *kj.Gen) any {
			if mode == "badgen" {
				return g.IntRange("x", 1, 0)
			}
			name := "x"
			if mode == "long" {
				name = strings.Repeat("x", 20000)
			}
			return g.IntRange(name, 1, 999)
		}
		if os.Getenv("KJ_API") == "state" {
			kj.CheckStateMachine(t, label, kj.SMConfig{Seed: 123, Format: "text"}, func() int { return 0 }, []kj.Action[int]{{Name: label, Gen: generate, Run: func(int, any) error { return nil }}}, func(int) error { return fail() })
		} else {
			kj.Check(t, label, kj.Config{Seed: 123, Format: "text"}, func(g *kj.Gen) error { generate(g); return fail() })
		}
	}
	t.Run(label, run)
	if mode == "parallel" {
		t.Run("second", run)
	}
}

func child(t *testing.T, dir, api, mode, format string, env ...string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestChild$", "-test.count=1")
	cmd.Dir = dir
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "KUJI_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "KJ_CHILD_MODE="+mode, "KJ_API="+api, "KUJI_FORMAT="+format)
	cmd.Env = append(cmd.Env, env...)
	b, err := cmd.CombinedOutput()
	out := string(b)
	if mode == "pass" || mode == "empty" {
		if err != nil || strings.TrimSpace(out) != "PASS" {
			t.Fatal(out, err)
		}
	} else if err == nil || !strings.Contains(out, "--- FAIL:") || strings.Contains(out, dir) || strings.Contains(out, filepath.Dir(exe)) {
		t.Fatal(out, err)
	}
	return out
}

func payload(t *testing.T, out, api string) map[string]any {
	t.Helper()
	var m map[string]any
	for _, line := range strings.Split(out, "\n") {
		if i := strings.Index(line, "{"); i >= 0 {
			if m != nil || json.Unmarshal([]byte(line[i:]), &m) != nil {
				t.Fatal(out)
			}
		}
	}
	for _, key := range strings.Fields("status test seed runs shrink_steps error rerun") {
		if m[key] == nil {
			t.Fatal(key, out)
		}
	}
	if (m["minimal_steps"] != nil) != (api == "state") || (m["minimal_input"] != nil) != (api == "property") {
		t.Fatal(out)
	}
	return m
}

func TestPublic(t *testing.T) {
	if testing.Short() {
		t.Skip("medium: starts processes")
	}
	t.Parallel()
	for _, api := range []string{"property", "state"} {
		t.Run(api, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			child(t, dir, api, "pass", "json")
			if out := child(t, dir, api, "invalid", "json", "KUJI_SEED="); !strings.Contains(out, "invalid configuration") {
				t.Fatal(out)
			}
			if out := child(t, dir, api, "badgen", "json"); !strings.Contains(out, "invalid generator input") {
				t.Fatal(out)
			}
			if _, err := os.Stat(filepath.Join(dir, ".kuji-regressions.json")); !os.IsNotExist(err) {
				t.Fatal("unexpected save", err)
			}
			const suffix = ` go test -count=1 -run '^TestChild$/^x'\''_\$\.\*$'`
			first := child(t, dir, api, "fail", "json", "KUJI_SEED=0")
			m := payload(t, first, api)
			id, _ := json.Marshal([2]string{"TestChild/x'_$.*", label})
			if m["test"] != string(id) {
				t.Fatal(m)
			}
			if m["status"] != "fail" || m["seed"] != float64(0) || m["runs"] != float64(1) || m["error"] != "violation found" || m["rerun"] != "KUJI_ONLY_REGRESSIONS=0 KUJI_SEED=0"+suffix {
				t.Fatal(m)
			}
			if again := child(t, dir, api, "fail", "json", "KUJI_SEED=0"); !reflect.DeepEqual(payload(t, again, api), m) {
				t.Fatal(first, again)
			}
			replay := payload(t, child(t, dir, api, "fail", "json", "KUJI_ONLY_REGRESSIONS=1"), api)
			if replay["status"] != "spec_conflict_or_stuck" || replay["shrink_steps"] != float64(0) || replay["seed"] != float64(0) || replay["rerun"] != "unset KUJI_SEED && KUJI_ONLY_REGRESSIONS=1"+suffix {
				t.Fatal(replay)
			}
			child(t, t.TempDir(), api, "pass", "text", "KUJI_ONLY_REGRESSIONS=1")
			child(t, t.TempDir(), api, "empty", "json", "KUJI_ONLY_REGRESSIONS=1")
			text := child(t, t.TempDir(), api, "storage", "text", "KUJI_SEED=0")
			key := "minimal_input="
			if api == "state" {
				key = "minimal_steps="
			}
			for _, part := range []string{"seed=0 runs=1 shrink_steps=", key, `error="save failed: violation found" rerun=KUJI_ONLY_REGRESSIONS=0 KUJI_SEED=0` + suffix} {
				if !strings.Contains(text, part) {
					t.Fatal(text)
				}
			}
			if strings.Count(text, "\n") != 4 {
				t.Fatal(text)
			}
			long := child(t, t.TempDir(), api, "long", "json")
			if len(long) > 16<<10 || !strings.Contains(long, "truncated") || utf8.RuneCountInString(payload(t, long, api)["error"].(string)) != 512 {
				t.Fatal(len(long))
			}
			parallel := t.TempDir()
			child(t, parallel, api, "parallel", "json")
			b, err := os.ReadFile(filepath.Join(parallel, ".kuji-regressions.json"))
			var saved struct{ Tests []json.RawMessage }
			if err != nil || json.Unmarshal(b, &saved) != nil || len(saved.Tests) != 2 {
				t.Fatal(err, string(b))
			}
		})
	}
}
