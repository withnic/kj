package kj

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	maxFrames  = 3
	stackDepth = 32
)

type panicSite struct{ location string }

// 最初の panic だけを記録し、縮小の一致判定には元の値を渡す。
func (s *panicSite) capture() {
	p := recover()
	if p == nil {
		return
	}
	if s.location == "" {
		s.location = localFrames()
	}
	panic(p)
}

func localFrames() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	var pcs [stackDepth]uintptr
	n := runtime.Callers(0, pcs[:])
	frames := runtime.CallersFrames(pcs[:n])
	var sites []string
	for more := true; more && len(sites) < maxFrames; {
		frame, next := frames.Next()
		more = next
		if filepath.Dir(frame.File) == dir && !strings.HasPrefix(frame.Function, "github.com/withnic/kj.") {
			sites = append(sites, fmt.Sprintf("%s:%d", filepath.Base(frame.File), frame.Line))
		}
	}
	return strings.Join(sites, ", ")
}
