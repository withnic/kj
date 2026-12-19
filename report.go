package kj

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/withnic/kj/internal/features/regression"
	"github.com/withnic/kj/internal/shared/generation"
)

const reportLimit = 16 << 10

func rerun(test string, seed int64, replayed bool) string {
	parts := strings.Split(test, "/")
	for i, p := range parts {
		parts[i] = "^" + regexp.QuoteMeta(p) + "$"
	}
	pattern := strings.ReplaceAll(strings.Join(parts, "/"), "'", "'\\''")
	env := fmt.Sprintf("KUJI_ONLY_REGRESSIONS=0 KUJI_SEED=%d", seed)
	if replayed {
		env = "unset KUJI_SEED && KUJI_ONLY_REGRESSIONS=1"
	}
	return env + " go test -count=1 -run '" + pattern + "'"
}

func history(h generation.History) json.RawMessage {
	b, err := regression.MarshalHistory(h)
	if err != nil {
		return json.RawMessage(`["unavailable"]`)
	}
	return b
}

func report(r regression.Result, n int, format string, saveFailed bool) string {
	id, _ := json.Marshal([2]string{r.Test, r.Name})
	reason := r.Failure.Reason
	if r.Failure.Panic {
		reason = "panic: " + reason
	}
	if saveFailed {
		reason = "save failed: " + reason
	}
	reason = regression.Normalize(reason)
	cmd := rerun(r.Test, r.Case.Seed, r.Replayed)
	key := "minimal_input"
	var example any
	if r.Case.Kind == regression.State {
		key = "minimal_steps"
		steps := []string{}
		for _, s := range r.Case.Steps {
			steps = append(steps, fmt.Sprintf("%q %s", s.Name, history(s.Args)))
		}
		if r.Case.Terminal != "" {
			steps = append(steps, r.Case.Terminal)
		}
		example = steps
	} else {
		example = history(r.Case.Input)
	}
	render := func() string {
		if format == "json" {
			b, _ := json.Marshal(map[string]any{"status": r.Status, "test": string(id), "seed": r.Case.Seed, "runs": r.Case.Runs, "shrink_steps": n, key: example, "error": reason, "rerun": cmd})
			return string(b)
		}
		b, _ := json.Marshal(example)
		status := ""
		if r.Status != "fail" {
			status = "status=" + r.Status + " "
		}
		return fmt.Sprintf("%sseed=%d runs=%d shrink_steps=%d %s=%s error=%q rerun=%s", status, r.Case.Seed, r.Case.Runs, n, key, b, reason, cmd)
	}
	line := render()
	if len(line) > reportLimit {
		example = []string{"... truncated ..."}
		return render()
	}
	return line
}
