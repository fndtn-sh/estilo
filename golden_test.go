package estilo_test

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fndtn-sh/estilo"
)

const (
	inputSection        = "input"
	inputWithoutNewline = "input without newline"
)

var update = flag.Bool("update", false, "rewrite the goldens and divergences.txt from the output")

func dialects() map[string]func() *estilo.Dialect {
	return map[string]func() *estilo.Dialect{
		"css":      estilo.CSS,
		"scss":     estilo.SCSS,
		"tailwind": estilo.Tailwind,
		"zero": func() *estilo.Dialect {
			return &estilo.Dialect{}
		},
	}
}

func dialectOf(tb testing.TB, path string) *estilo.Dialect {
	tb.Helper()

	dialect, ok := dialects()[filepath.Base(filepath.Dir(path))]
	if !ok {
		tb.Fatalf("%s is in no dialect directory", path)
	}

	return dialect()
}

type golden struct {
	comment  string
	sections map[string]string
	order    []string
}

func readGolden(tb testing.TB, path string) *golden {
	tb.Helper()

	result := &golden{sections: map[string]string{}}
	current := ""
	lines := []string{}

	flush := func() {
		text := strings.Join(lines, "")
		if current == "" {
			result.comment = text
		} else {
			result.sections[current] = text
			result.order = append(result.order, current)
		}

		lines = nil
	}

	for line := range strings.Lines(readTestdata(tb, path)) {
		name, ok := sectionName(line)
		if !ok {
			lines = append(lines, line)

			continue
		}

		flush()

		current = name
	}

	flush()

	return result
}

func sectionName(line string) (string, bool) {
	trimmed := strings.TrimSuffix(line, "\n")
	if !strings.HasPrefix(trimmed, "-- ") || !strings.HasSuffix(trimmed, " --") ||
		len(trimmed) < len("-- x --") {
		return "", false
	}

	return strings.TrimSpace(trimmed[len("-- ") : len(trimmed)-len(" --")]), true
}

func (file *golden) format() string {
	var result strings.Builder

	result.WriteString(file.comment)

	for _, name := range file.order {
		fmt.Fprintf(&result, "-- %s --\n%s", name, file.sections[name])
	}

	return result.String()
}

func (file *golden) input(tb testing.TB) string {
	tb.Helper()

	if input, ok := file.sections[inputWithoutNewline]; ok {
		return strings.TrimSuffix(input, "\n")
	}

	input, ok := file.sections[inputSection]
	if !ok {
		tb.Fatalf("golden has no %q or %q section", inputSection, inputWithoutNewline)
	}

	return input
}

func (file *golden) set(name, text string) {
	if _, ok := file.sections[name]; !ok {
		file.order = append(file.order, name)
	}

	file.sections[name] = text
}

func goldenPaths(tb testing.TB) []string {
	tb.Helper()

	paths := testdataPaths(tb, "*/*.txtar")
	if len(paths) == 0 {
		tb.Fatal("no golden files in testdata")
	}

	return paths
}

func testdataPaths(tb testing.TB, pattern string) []string {
	tb.Helper()

	paths, err := fs.Glob(os.DirFS("testdata"), pattern)
	if err != nil {
		tb.Fatal(err)
	}

	return paths
}

func readTestdata(tb testing.TB, path string) string {
	tb.Helper()

	data, err := fs.ReadFile(os.DirFS("testdata"), path)
	if err != nil {
		tb.Fatal(err)
	}

	return string(data)
}

func writeTestdata(tb testing.TB, path, text string) {
	tb.Helper()

	root, err := os.OpenRoot("testdata")
	if err != nil {
		tb.Fatal(err)
	}

	err = root.WriteFile(path, []byte(text), 0o600)
	if err != nil {
		tb.Fatal(err)
	}

	err = root.Close()
	if err != nil {
		tb.Fatal(err)
	}
}

func TestGoldens(t *testing.T) {
	t.Parallel()

	for _, path := range goldenPaths(t) {
		t.Run(strings.TrimSuffix(path, ".txtar"), func(t *testing.T) {
			t.Parallel()

			file := readGolden(t, path)
			sheet := estilo.Parse(file.input(t), dialectOf(t, path))
			checkSheet(t, sheet)

			tree, errors := outline(sheet), errorList(sheet)

			if *update {
				file.set("tree", tree)
				file.set("errors", errors)

				writeTestdata(t, path, file.format())

				return
			}

			if tree != file.sections["tree"] {
				t.Errorf("tree differs\n--- want\n%s--- got\n%s", file.sections["tree"], tree)
			}

			if errors != file.sections["errors"] {
				t.Errorf("errors differ\n--- want\n%s--- got\n%s", file.sections["errors"], errors)
			}
		})
	}
}

func outline(sheet *estilo.Sheet) string {
	var result strings.Builder

	writeNodes(&result, sheet.Source, sheet.Nodes, 0)

	return result.String()
}

func writeNodes(result *strings.Builder, source string, nodes []estilo.Node, depth int) {
	for index := range nodes {
		writeNode(result, source, &nodes[index], depth)
	}
}

func writeNode(result *strings.Builder, source string, node *estilo.Node, depth int) {
	fmt.Fprintf(result, "%s%s %s", strings.Repeat("  ", depth), node.Kind, spanOf(node.Span))

	if node.Name.Start != node.Name.End {
		fmt.Fprintf(result, " name %s %s", spanOf(node.Name), quoted(source, node.Name))
	}

	if len(node.Prelude) > 0 {
		prelude := estilo.Span{
			Start: node.Prelude[0].Start,
			End:   node.Prelude[len(node.Prelude)-1].End,
		}
		fmt.Fprintf(result, " prelude %s", quoted(source, prelude))
	}

	for _, valueFlag := range node.Flags {
		fmt.Fprintf(result, " flag %s %s", spanOf(valueFlag), quoted(source, valueFlag))
	}

	if node.Block != nil {
		fmt.Fprintf(result, " block %s", spanOf(*node.Block))
	}

	result.WriteString("\n")
	writeNodes(result, source, node.Children, depth+1)
}

func spanOf(span estilo.Span) string {
	return fmt.Sprintf("%d..%d", span.Start, span.End)
}

func quoted(source string, span estilo.Span) string {
	if span.Start < 0 || span.End > len(source) || span.Start > span.End {
		return "out-of-range"
	}

	return fmt.Sprintf("%q", source[span.Start:span.End])
}

func errorList(sheet *estilo.Sheet) string {
	var result strings.Builder

	for _, found := range sheet.Errors {
		fmt.Fprintf(
			&result,
			"%s %s %s\n",
			found.Code,
			spanOf(found.Span),
			quoted(sheet.Source, found.Span),
		)
	}

	return result.String()
}
