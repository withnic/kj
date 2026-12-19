package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/withnic/kj"

func TestModule(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "module":
			found = len(fields) >= 2 && fields[1] == module
		case "require":
			t.Errorf("external dependency: %s", line)
		}
	}
	if !found {
		t.Errorf("expected module %s", module)
	}
}

func TestArchitecture(t *testing.T) {
	t.Parallel()
	root := os.DirFS("../..")
	var public, internal int
	err := fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "vendor" || d.Name() == "testdata") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		data, err := fs.ReadFile(root, name)
		if err != nil {
			return err
		}
		if path.Dir(name) == "." {
			public++
		} else if strings.HasPrefix(name, "internal/") {
			internal++
		}
		for _, problem := range violations(t, name, string(data)) {
			t.Errorf("%s: %s", name, problem)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if public == 0 || internal == 0 {
		t.Fatalf("missing production sources: root=%d internal=%d", public, internal)
	}
}

func under(name, prefix string) bool {
	return name == prefix || strings.HasPrefix(name, prefix+"/")
}

func violations(t *testing.T, name, src string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	public := path.Dir(name) == "."
	infra := strings.HasPrefix(name, "internal/features/") && path.Base(name) == "repository.go"
	core := !public && !infra
	var problems []string
	if file.Name.Name == "main" || public && file.Name.Name != "kj" {
		problems = append(problems, "unexpected package "+file.Name.Name)
	}
	fmtNames := map[string]bool{}
	for _, spec := range file.Imports {
		dep, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		alias := path.Base(dep)
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		switch {
		case alias == ".":
			problems = append(problems, "dot import "+dep)
		case !public && dep == module:
			problems = append(problems, "reverse dependency "+dep)
		case strings.Contains(strings.SplitN(dep, "/", 2)[0], ".") && !under(dep, module):
			problems = append(problems, "external import "+dep)
		case !infra && (under(dep, "database/sql") || under(dep, "os/exec")):
			problems = append(problems, "forbidden import "+dep)
		case core:
			for _, prefix := range []string{"os", "syscall", "io/fs", "io/ioutil", "path", "net", "flag", "log", "testing", module + "/internal/cli", module + "/internal/transport", module + "/cmd"} {
				if under(dep, prefix) {
					problems = append(problems, "core import "+dep)
				}
			}
			if dep == "fmt" {
				fmtNames[alias] = true
			}
		}
	}
	if core {
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok && id.Obj == nil && fmtNames[id.Name] && strings.HasPrefix(x.Sel.Name, "Print") {
					problems = append(problems, "stdout fmt."+x.Sel.Name)
				}
			case *ast.CallExpr:
				if id, ok := x.Fun.(*ast.Ident); ok && id.Obj == nil && (id.Name == "print" || id.Name == "println") {
					problems = append(problems, "builtin "+id.Name)
				}
			}
			return true
		})
	}
	return problems
}

func TestExamples(t *testing.T) {
	t.Parallel()
	const service = "internal/features/regression/service.go"
	for _, tc := range []struct{ name, src, want string }{
		{service, `import "fmt"; func label(n int) string {return fmt.Sprint(n)}`, ""},
		{"internal/features/regression/repository.go", `import "os"; var read=os.ReadFile`, ""},
		{service, `import f "fmt"; func emit(){f.Println(1)}`, "stdout fmt.Println"},
		{service, `import "fmt"; var emit=fmt.Printf`, "stdout fmt.Printf"},
		{service, `import . "fmt"; var emit=Print`, "dot import fmt"},
		{service, `import sys "os"; var out=sys.Stdout`, "core import os"},
		{"internal/features/property/new.go", `import "os"`, "core import os"},
		{"internal/shared/generation/new.go", `import "net/http"`, "core import net/http"},
		{service, `import "github.com/withnic/kj"`, "reverse dependency " + module},
		{"kj.go", `import proc "os/exec"`, "forbidden import os/exec"},
		{"extra.go", `import "database/sql"`, "forbidden import database/sql"},
	} {
		pkg := "regression"
		if path.Dir(tc.name) == "." {
			pkg = "kj"
		}
		got := violations(t, tc.name, "package "+pkg+"\n"+tc.src)
		if strings.Join(got, ", ") != tc.want {
			t.Errorf("%s %s: got %q, want %q", tc.name, tc.src, got, tc.want)
		}
	}
}
