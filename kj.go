// Package kj provides property-based testing for Go.
package kj

import (
	"math/rand/v2"
	"os"
	"strconv"
	"testing"
	"unicode/utf8"

	"github.com/withnic/kj/internal/features/property"
	"github.com/withnic/kj/internal/features/regression"
	"github.com/withnic/kj/internal/shared/generation"
	"github.com/withnic/kj/internal/shared/trial"
)

// Config configures Check. Set HasSeed to reproduce a seed, including zero.
type Config struct {
	Iterations     int
	Seed           int64
	HasSeed        bool
	MaxShrinkSteps int
	RegressionFile string
	Format         string
}

const defaultIterations = 100

func resolve(c Config, lookup func(string) (string, bool)) (Config, regression.Mode, bool) {
	if c.Iterations < 0 || c.MaxShrinkSteps < 0 {
		return c, 0, false
	}
	if c.Iterations == 0 {
		c.Iterations = defaultIterations
	}
	if v, ok := lookup("KUJI_FORMAT"); ok {
		c.Format = v
	} else if c.Format == "" {
		c.Format = "text"
	}
	if c.Format != "text" && c.Format != "json" {
		return c, 0, false
	}
	if v, ok := lookup("KUJI_SEED"); ok {
		seed, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return c, 0, false
		}
		c.Seed, c.HasSeed = seed, true
	}
	if v, ok := lookup("KUJI_ONLY_REGRESSIONS"); ok && v != "0" {
		return c, regression.OnlyRegressions, v == "1" && !c.HasSeed
	}
	if c.HasSeed {
		return c, regression.ExplicitSeed, true
	}
	c.Seed = int64(rand.Uint64())
	return c, regression.Normal, true
}

const invalidConfig = "kj: invalid configuration"

type search func(Config) (regression.Case, *trial.Failure, int, error)

func execute(t *testing.T, name string, c Config, kind string, site *panicSite, replay regression.Replay, explore search) {
	t.Helper()
	cfg, mode, ok := resolve(c, os.LookupEnv)
	if !ok || name == "" || !utf8.ValidString(name) || !utf8.ValidString(t.Name()) {
		t.Error(invalidConfig)
		return
	}
	store, err := regression.NewStore(".", cfg.RegressionFile)
	if err != nil {
		t.Error(invalidConfig)
		return
	}
	var attempts int
	result, err := regression.Run(store, regression.ID{Test: t.Name(), Name: name}, kind, mode, replay, func() (regression.Case, *trial.Failure, error) {
		example, f, n, e := explore(cfg)
		attempts = n
		return example, f, e
	})
	if result.Failure != nil {
		if result.Failure.Panic && site.location != "" {
			result.Failure.Reason += " (" + site.location + ")"
		}
		t.Error(report(result, attempts, cfg.Format, err != nil))
		return
	}
	if err == generation.ErrInvalid {
		t.Error("kj: invalid generator input")
	} else if err == regression.ErrReplay {
		t.Error("kj: regression replay mismatch")
	} else if err != nil {
		t.Error("kj: regression storage failed")
	}
}

// Check replays saved inputs and tests fn with fresh generators.
func Check(t *testing.T, name string, cfg Config, fn func(*Gen) error) {
	t.Helper()
	if fn == nil {
		t.Error(invalidConfig)
		return
	}
	var site panicSite
	check := func(g *Gen) error { defer site.capture(); return fn(g) }
	execute(t, name, cfg, regression.Property, &site, func(c regression.Case) (*trial.Failure, bool) {
		return property.Replay(c.Input, check)
	}, func(c Config) (regression.Case, *trial.Failure, int, error) {
		r := property.Run(c.Seed, c.Iterations, c.MaxShrinkSteps, check)
		return regression.Case{Kind: regression.Property, Seed: c.Seed, Runs: r.Runs, Input: r.Input}, r.Failure, r.ShrinkSteps, r.Err
	})
}
