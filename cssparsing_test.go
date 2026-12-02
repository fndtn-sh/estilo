package estilo_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/fndtn-sh/estilo"
)

const (
	divergencesPath   = "css-parsing-tests/divergences.txt"
	unexplained       = "unexplained"
	errorItem         = "error"
	invalidItem       = "invalid"
	emptyItem         = "empty"
	divergencesHeader = `# Cases of testdata/css-parsing-tests where estilo's tree, projected into the fixture's JSON
# shape by cssparsing_test.go, differs from the expected result, one per line:
# <file> <index> <input as JSON> <projection as JSON>: <reason>. The projection compares string,
# url, number, percentage and dimension tokens by kind alone and hashes by name alone, since
# estilo does not decode their values. A changed projection fails the test. The fixtures
# follow the 2021 Candidate Recommendation of CSS Syntax 3; estilo follows the current Editor's
# Draft, so most entries are changes of the ED. An entry whose reason is "unexplained" fails the
# test. go test -run TestCSSParsingTests -update rewrites the list, keeping the reasons of the
# entries that still diverge.
`
)

type parsingCase struct {
	file  string
	index int
	input string
	want  any
}

func (test *parsingCase) key() string {
	return fmt.Sprintf("%s %d %s", test.file, test.index, jsonText(test.input))
}

func TestCSSParsingTests(t *testing.T) {
	t.Parallel()

	projections := map[string]func(string) any{
		"stylesheet.json":           projectStylesheet,
		"rule_list.json":            projectStylesheet,
		"one_rule.json":             projectOneRule,
		"declaration_list.json":     projectContents,
		"blocks_contents.json":      projectContents,
		"one_declaration.json":      projectOneDeclaration,
		"component_value_list.json": projectComponentValues,
		"one_component_value.json":  projectOneComponentValue,
	}

	found := map[string]divergence{}
	keys := []string{}

	for _, path := range testdataPaths(t, "css-parsing-tests/*.json") {
		file := strings.TrimPrefix(path, "css-parsing-tests/")

		project, ok := projections[file]
		if !ok {
			t.Fatalf("%s has no projection", path)
		}

		matches := 0

		for _, test := range parsingCases(t, path, file) {
			got := normalized(t, project(test.input))
			if reflect.DeepEqual(got, test.want) {
				matches++

				continue
			}

			key := test.key()
			keys = append(keys, key)
			found[key] = divergence{key: key, got: got, want: test.want}
		}

		t.Logf("%s: %d match", file, matches)
	}

	listed, order := readDivergences(t)

	if *update {
		writeDivergences(t, keys, found, listed)

		return
	}

	checkDivergences(t, keys, found, listed, order)
}

func checkDivergences(
	t *testing.T,
	keys []string,
	found, listed map[string]divergence,
	order []string,
) {
	t.Helper()

	for _, key := range keys {
		current := found[key]
		comparison := fmt.Sprintf("got  %s\nwant %s", jsonText(current.got), jsonText(current.want))

		entry, ok := listed[key]
		if !ok {
			t.Errorf("%s diverges and is not in %s\n%s", key, divergencesPath, comparison)

			continue
		}

		if !reflect.DeepEqual(entry.got, current.got) {
			t.Errorf("%s diverges differently from %s\nlisted %s\n%s",
				key, divergencesPath, jsonText(entry.got), comparison)
		}

		if entry.reason == unexplained {
			t.Errorf("%s diverges without a reason\n%s", key, comparison)
		}
	}

	for _, key := range order {
		if _, diverges := found[key]; !diverges {
			t.Errorf("%s is in %s but no longer diverges", key, divergencesPath)
		}
	}
}

func parsingCases(tb testing.TB, path, file string) []parsingCase {
	tb.Helper()

	var pairs []json.RawMessage

	err := json.Unmarshal([]byte(readTestdata(tb, path)), &pairs)
	if err != nil {
		tb.Fatal(path, err)
	}

	tests := make([]parsingCase, 0, len(pairs)/2)

	for index := 0; index+1 < len(pairs); index += 2 {
		test := parsingCase{file: file, index: index / 2}

		err = json.Unmarshal(pairs[index], &test.input)
		if err != nil {
			tb.Fatal(path, err)
		}

		err = json.Unmarshal(pairs[index+1], &test.want)
		if err != nil {
			tb.Fatal(path, err)
		}

		test.want = coarseLeaves(test.want)
		tests = append(tests, test)
	}

	return tests
}

func normalized(tb testing.TB, value any) any {
	tb.Helper()

	var result any

	err := json.Unmarshal([]byte(jsonText(value)), &result)
	if err != nil {
		tb.Fatal(err)
	}

	return result
}

func jsonText(value any) string {
	var buffer bytes.Buffer

	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)

	err := encoder.Encode(value)
	if err != nil {
		return fmt.Sprintf("%q", err.Error())
	}

	return strings.TrimSuffix(buffer.String(), "\n")
}

func readDivergences(tb testing.TB) (map[string]divergence, []string) {
	tb.Helper()

	listed := map[string]divergence{}
	order := []string{}

	lines := bufio.NewScanner(strings.NewReader(readTestdata(tb, divergencesPath)))
	lines.Buffer(nil, 1<<20)

	for lines.Scan() {
		line := lines.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		entry, ok := splitDivergence(line)
		if !ok {
			tb.Fatalf("%s: malformed line %q", divergencesPath, line)
		}

		listed[entry.key] = entry
		order = append(order, entry.key)
	}

	return listed, order
}

type divergence struct {
	key    string
	got    any
	want   any
	reason string
}

func splitDivergence(line string) (divergence, bool) {
	file, rest, found := strings.Cut(line, " ")
	if !found {
		return divergence{}, false
	}

	index, rest, found := strings.Cut(rest, " ")
	if !found {
		return divergence{}, false
	}

	decoder := json.NewDecoder(strings.NewReader(rest))

	var input string

	err := decoder.Decode(&input)
	if err != nil {
		return divergence{}, false
	}

	inputEnd := int(decoder.InputOffset())

	var got any

	err = decoder.Decode(&got)
	if err != nil {
		return divergence{}, false
	}

	reason, found := strings.CutPrefix(rest[decoder.InputOffset():], ": ")
	if !found || reason == "" {
		return divergence{}, false
	}

	return divergence{
		key:    strings.Join([]string{file, index, rest[:inputEnd]}, " "),
		got:    got,
		reason: reason,
	}, true
}

func writeDivergences(
	tb testing.TB,
	keys []string,
	found, listed map[string]divergence,
) {
	tb.Helper()

	var result strings.Builder

	result.WriteString(divergencesHeader)

	for _, key := range keys {
		reason := unexplained
		if entry, ok := listed[key]; ok {
			reason = entry.reason
		}

		fmt.Fprintf(&result, "%s %s: %s\n", key, jsonText(found[key].got), reason)
	}

	writeTestdata(tb, divergencesPath, result.String())
}

type projector struct {
	sheet      *estilo.Sheet
	unfinished map[int]string
}

func newProjector(input string, dialect *estilo.Dialect) projector {
	project := projector{sheet: estilo.Parse(input, dialect), unfinished: map[int]string{}}
	names := map[estilo.ErrorCode]string{
		estilo.ErrUnclosedString: "eof-in-string",
		estilo.ErrUnclosedURL:    "eof-in-url",
	}

	for _, found := range project.sheet.Errors {
		if name, ok := names[found.Code]; ok {
			project.unfinished[found.Start] = name
		}
	}

	return project
}

func projectStylesheet(input string) any {
	project := newProjector(input, &estilo.Dialect{})

	return project.items()
}

func projectContents(input string) any {
	project := newProjector(
		input,
		&estilo.Dialect{TopLevelDeclarations: true, TopLevelSemicolons: true},
	)

	return project.items()
}

func projectOneRule(input string) any {
	project := newProjector(input, &estilo.Dialect{})
	items := project.items()

	switch {
	case len(items) == 0:
		return []any{errorItem, emptyItem}
	case len(items) > 1:
		return []any{errorItem, "extra-input"}
	}

	return items[0]
}

func projectOneDeclaration(input string) any {
	project := newProjector(
		input,
		&estilo.Dialect{TopLevelDeclarations: true, TopLevelSemicolons: true},
	)
	tokens := project.sheet.Tokens

	first := project.nextSignificant(0, len(tokens))
	if first == len(tokens) {
		return []any{errorItem, emptyItem}
	}

	nodes := project.significantNodes()
	if len(nodes) != 1 || nodes[0].Kind != estilo.DeclarationNode ||
		nodes[0].Start != tokens[first].Start {
		return []any{errorItem, invalidItem}
	}

	declaration := nodes[0]
	last := project.tokenEndingAt(declaration.End)

	if tokens[last].Kind == estilo.SemicolonToken && (len(declaration.Prelude) == 0 ||
		declaration.Prelude[len(declaration.Prelude)-1].End < declaration.End) {
		return []any{errorItem, invalidItem}
	}

	if project.nextSignificant(last+1, len(tokens)) != len(tokens) {
		return []any{errorItem, invalidItem}
	}

	return project.node(declaration)
}

func projectComponentValues(input string) any {
	project := newProjector(input, &estilo.Dialect{})

	return project.values(0, len(project.sheet.Tokens))
}

func projectOneComponentValue(input string) any {
	project := newProjector(input, &estilo.Dialect{})
	tokens := project.sheet.Tokens

	first := project.nextSignificant(0, len(tokens))
	if first == len(tokens) {
		return []any{errorItem, emptyItem}
	}

	value, next := project.component(first, len(tokens))
	if project.nextSignificant(next, len(tokens)) != len(tokens) {
		return []any{errorItem, "extra-input"}
	}

	return value
}

func (project projector) significantNodes() []*estilo.Node {
	nodes := []*estilo.Node{}

	for index := range project.sheet.Nodes {
		if project.sheet.Nodes[index].Kind != estilo.CommentNode {
			nodes = append(nodes, &project.sheet.Nodes[index])
		}
	}

	return nodes
}

func (project projector) items() []any {
	type item struct {
		value any
		start int
	}

	items := []item{}
	nodes := project.significantNodes()

	for _, node := range nodes {
		items = append(items, item{value: project.node(node), start: node.Start})
	}

	for _, found := range project.sheet.Errors {
		if found.Code != estilo.ErrInvalidRule && found.Code != estilo.ErrInvalidDeclaration {
			continue
		}

		inside := slices.ContainsFunc(nodes, func(node *estilo.Node) bool {
			return node.Start <= found.Start && found.End <= node.End
		})
		if !inside {
			items = append(items, item{value: []any{errorItem, invalidItem}, start: found.Start})
		}
	}

	slices.SortStableFunc(items, func(left, right item) int {
		return left.start - right.start
	})

	values := make([]any, len(items))
	for index, each := range items {
		values[index] = each.value
	}

	return values
}

func (project projector) node(node *estilo.Node) any {
	source := project.sheet.Source
	tokens := project.sheet.Tokens

	switch node.Kind {
	case estilo.DeclarationNode:
		value := []any{}

		if len(node.Prelude) > 0 {
			from := project.tokenStartingAt(node.Prelude[0].Start)
			value = project.values(from, from+len(node.Prelude))
		}

		name := estilo.Unescape(source[node.Name.Start:node.Name.End])

		return []any{"declaration", name, value, len(node.Flags) > 0}
	case estilo.AtRuleNode:
		name := estilo.Unescape(source[node.Name.Start+1 : node.Name.End])
		from := project.tokenStartingAt(node.Name.Start) + 1

		if node.Block == nil {
			to := project.tokenEndingAt(node.End) + 1
			if tokens[to-1].Kind == estilo.SemicolonToken && (len(node.Prelude) == 0 ||
				node.Prelude[len(node.Prelude)-1].End < node.End) {
				to--
			} else {
				to = project.nextSignificant(to, len(tokens))
			}

			return []any{"at-rule", name, project.values(from, to), nil}
		}

		opener := project.tokenEndingAt(node.Block.Start)

		return []any{"at-rule", name, project.values(from, opener), project.block(node, opener)}
	default:
		from := project.tokenStartingAt(node.Start)
		opener := project.tokenEndingAt(node.Block.Start)

		return []any{"qualified rule", project.values(from, opener), project.block(node, opener)}
	}
}

func (project projector) block(node *estilo.Node, opener int) []any {
	to := len(project.sheet.Tokens)
	if node.End == node.Block.End+1 && project.sheet.Source[node.Block.End] == '}' {
		to = project.tokenEndingAt(node.End)
	}

	return project.values(opener+1, to)
}

func (project projector) tokenStartingAt(offset int) int {
	index, _ := slices.BinarySearchFunc(project.sheet.Tokens, offset,
		func(token estilo.Token, start int) int {
			return token.Start - start
		})

	return index
}

func (project projector) tokenEndingAt(offset int) int {
	index, _ := slices.BinarySearchFunc(project.sheet.Tokens, offset,
		func(token estilo.Token, end int) int {
			return token.End - end
		})

	return index
}

func (project projector) nextSignificant(index, to int) int {
	for index < to && isTrivia(project.sheet.Tokens[index].Kind) {
		index++
	}

	return index
}

func isTrivia(kind estilo.TokenKind) bool {
	return kind == estilo.WhitespaceToken || kind == estilo.CommentToken
}

func (project projector) values(from, to int) []any {
	values := []any{}

	for index := from; index < to; {
		if project.sheet.Tokens[index].Kind == estilo.CommentToken {
			index++

			continue
		}

		start := project.sheet.Tokens[index].Start

		var value any

		value, index = project.component(index, to)
		values = append(values, value)

		if name, ok := project.unfinished[start]; ok {
			values = append(values, []any{errorItem, name})
		}
	}

	return values
}

func (project projector) component(index, to int) (any, int) {
	token := project.sheet.Tokens[index]
	text := project.sheet.Source[token.Start:token.End]

	closers := map[estilo.TokenKind]estilo.TokenKind{
		estilo.OpenCurlyToken:  estilo.CloseCurlyToken,
		estilo.OpenSquareToken: estilo.CloseSquareToken,
		estilo.OpenParenToken:  estilo.CloseParenToken,
		estilo.FunctionToken:   estilo.CloseParenToken,
	}

	closer, opens := closers[token.Kind]
	if !opens {
		return tokenValue(token.Kind, text), index + 1
	}

	end := index + 1
	for depth := []estilo.TokenKind{closer}; end < to; end++ {
		kind := project.sheet.Tokens[end].Kind
		if inner, ok := closers[kind]; ok {
			depth = append(depth, inner)
		} else if kind == depth[len(depth)-1] {
			depth = depth[:len(depth)-1]
			if len(depth) == 0 {
				break
			}
		}
	}

	head := map[estilo.TokenKind][]any{
		estilo.OpenCurlyToken:  {"{}"},
		estilo.OpenSquareToken: {"[]"},
		estilo.OpenParenToken:  {"()"},
		estilo.FunctionToken:   {"function", estilo.Unescape(strings.TrimSuffix(text, "("))},
	}[token.Kind]

	return append(slices.Clone(head), project.values(index+1, min(end, to))...), min(end+1, to)
}

func tokenValue(kind estilo.TokenKind, text string) any {
	switch kind {
	case estilo.IdentToken:
		return []any{"ident", estilo.Unescape(text)}
	case estilo.AtKeywordToken:
		return []any{"at-keyword", estilo.Unescape(text[1:])}
	case estilo.HashToken:
		return []any{"hash", estilo.Unescape(text[1:])}
	case estilo.StringToken, estilo.URLToken, estilo.NumberToken, estilo.PercentageToken,
		estilo.DimensionToken:
		return []any{kind.String()}
	case estilo.BadStringToken, estilo.BadURLToken, estilo.CloseCurlyToken,
		estilo.CloseSquareToken, estilo.CloseParenToken:
		return []any{errorItem, kind.String()}
	case estilo.WhitespaceToken:
		return " "
	default:
		return punctuationValue(text)
	}
}

func coarseLeaves(value any) any {
	list, ok := value.([]any)
	if !ok || len(list) == 0 {
		return value
	}

	switch list[0] {
	case "string", "url", "number", "percentage", "dimension":
		return list[:1]
	case "hash":
		return list[:2]
	}

	result := make([]any, len(list))
	for index, each := range list {
		result[index] = coarseLeaves(each)
	}

	return result
}

func punctuationValue(text string) string {
	if text == "\x00" || !utf8.ValidString(text) {
		return "\uFFFD"
	}

	return text
}
