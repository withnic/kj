package kj

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/withnic/kj/internal/features/regression"
	"github.com/withnic/kj/internal/shared/generation"
	"github.com/withnic/kj/internal/shared/trial"
)

func TestResolve(t *testing.T) {
	t.Parallel()
	env := map[string]string{}
	lookup := func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	check := func(c Config, want regression.Mode, format string, seed int64) {
		t.Helper()
		got, mode, ok := resolve(c, lookup)
		if !ok || mode != want || got.Format != format || got.Iterations != 100 || mode == regression.ExplicitSeed && got.Seed != seed {
			t.Fatalf("%+v %v %v", got, mode, ok)
		}
	}
	check(Config{}, regression.Normal, "text", 0)
	cfg := Config{HasSeed: true, Format: "json"}
	check(cfg, regression.ExplicitSeed, "json", 0)
	cfg.Seed = 9
	env["KUJI_SEED"] = "0"
	env["KUJI_FORMAT"] = "text"
	check(cfg, regression.ExplicitSeed, "text", 0)
	env["KUJI_SEED"] = "-9223372036854775808"
	check(cfg, regression.ExplicitSeed, "text", -1<<63)
	env["KUJI_ONLY_REGRESSIONS"] = "1"
	reject := func(c Config) {
		t.Helper()
		if _, _, ok := resolve(c, lookup); ok {
			t.Fatalf("accepted %+v %v", c, env)
		}
	}
	reject(Config{})
	delete(env, "KUJI_SEED")
	reject(cfg)
	check(Config{}, regression.OnlyRegressions, "text", 0)
	env = map[string]string{}
	for _, c := range []Config{{Iterations: -1}, {MaxShrinkSteps: -1}, {Format: "xml"}} {
		reject(c)
	}
	for k, values := range map[string][]string{"KUJI_SEED": {"", " 0", "9223372036854775808", "-9223372036854775809", "x"}, "KUJI_FORMAT": {"", "json ", "JSON"}, "KUJI_ONLY_REGRESSIONS": {"", "-1", "2", " 1"}} {
		for _, v := range values {
			env = map[string]string{k: v}
			reject(cfg)
		}
	}
}

func TestReport(t *testing.T) {
	t.Parallel()
	input := generation.History{{Kind: "string", Name: "x", Value: strings.Repeat("界", reportLimit)}}
	r := regression.Result{Status: "fail", Delta: regression.Delta{ID: regression.ID{Test: "TestA/a'$.*", Name: "'\n$(bad)"}, Case: regression.Case{Kind: regression.Property, Input: input}, Failure: &trial.Failure{Panic: true, Reason: "bad\n" + strings.Repeat("界", 600)}}}
	for _, format := range []string{"json", "text"} {
		line := report(r, 1, format, false)
		if len(line) > reportLimit || strings.ContainsAny(line, "\r\n") || !strings.Contains(line, "truncated") {
			t.Fatal(len(line))
		}
		if format == "json" {
			var out struct{ Error, Rerun string }
			if json.Unmarshal([]byte(line), &out) != nil || utf8.RuneCountInString(out.Error) != 512 || out.Rerun != `KUJI_ONLY_REGRESSIONS=0 KUJI_SEED=0 go test -count=1 -run '^TestA$/^a'\''\$\.\*$'` {
				t.Fatal(out)
			}
		}
	}
}
