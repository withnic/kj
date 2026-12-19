package generation

import "unicode/utf8"

const MaxDepth = 64

type History []Entry

type Entry struct {
	Kind, Name       string
	Min, Max, MaxLen int
	Value            any // int, bool, string のみ。slice は Elements を使う。
	Elements         []History
}

type frame struct {
	history History
	pos     int
}

// Recorded は生成完了時の履歴を返す。
func Recorded(g *Gen) History { return g.history }

type mismatch struct{}

func (g *Gen) reject() {
	g.invalid = true
	panic(mismatch{})
}

func (g *Gen) require(ok bool) {
	if !ok {
		g.reject()
	}
}

// Replay は履歴が一致し全消費された場合だけ true を返す。利用者の panic は伝播する。
func Replay(h History, run func(*Gen)) (matched bool) {
	g := &Gen{frame: frame{history: h}, replay: true}
	defer func() {
		p := recover()
		if _, bad := p.(mismatch); bad || g.invalid || g.pos != len(h) {
			matched = false
			return
		}
		if p != nil {
			panic(p)
		}
	}()
	g.require(h != nil)
	run(g)
	return true
}

func (g *Gen) begin(e Entry) Entry {
	if g.depth >= MaxDepth {
		if g.replay {
			g.reject()
		}
		g.invalid = true
		panic("generation: depth limit exceeded")
	}
	if e.Name == "" || !utf8.ValidString(e.Name) {
		if g.replay {
			g.reject()
		}
		g.invalid = true
		panic("generation: invalid name")
	}
	if !g.replay {
		return e
	}
	g.require(g.pos < len(g.history))
	got := g.history[g.pos]
	g.pos++
	g.require(got.Kind == e.Kind && got.Name == e.Name && got.Min == e.Min && got.Max == e.Max && got.MaxLen == e.MaxLen)
	g.require((got.Elements != nil) == (e.Kind == "slice"))
	return got
}

func scalar[T int | bool | string](g *Gen, spec Entry, draw func() T, valid func(T) bool) T {
	e := g.begin(spec)
	if g.replay {
		v, ok := e.Value.(T)
		g.require(ok && (valid == nil || valid(v)))
		return v
	}
	v := draw()
	e.Value = v
	g.history = append(g.history, e)
	return v
}

func element[T any](g *Gen, h *History, elem func(*Gen) T) T {
	parent := g.frame
	g.frame = frame{history: *h}
	g.depth++
	defer func() {
		child := g.frame
		g.frame = parent
		g.depth--
		if g.replay {
			g.require(child.pos == len(child.history))
		} else {
			*h = child.history
		}
	}()
	return elem(g)
}
