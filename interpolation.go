package estilo

const interpolationTokens = 16

type scan struct {
	items  []scanItem
	start  int
	end    int
	window int
	closed bool
}

type scanItem struct {
	err      Error
	nested   int
	unclosed bool
}

func (t *tokenizer) reported() int {
	if len(t.sinks) == 0 {
		return len(t.errors)
	}

	return len(t.scans[t.sinks[len(t.sinks)-1]].items)
}

func (t *tokenizer) dropReportedFrom(reported int) {
	if len(t.sinks) == 0 {
		t.errors = t.errors[:reported]

		return
	}

	sink := &t.scans[t.sinks[len(t.sinks)-1]]
	sink.items = sink.items[:reported]
}

func (t *tokenizer) startsInterpolation(index int) bool {
	return t.source[index] == '#' && t.byteAt(index+1) == '{'
}

func (t *tokenizer) interpolationEnd(index int, reportUnclosed bool) (int, bool) {
	found, ok := t.scanned[index]

	switch {
	case ok && t.scans[found].holdsIn(len(t.source)):
	case t.nesting == 0 && !t.quiet:
		return t.scanOutermostInterpolation(index, reportUnclosed)
	case t.nesting >= maxNesting:
		found = t.tooDeepInterpolation(index)
	default:
		found = t.scanInterpolation(index)
	}

	t.use(found, reportUnclosed)

	return t.scans[found].end, t.scans[found].closed
}

func (t *tokenizer) tooDeepInterpolation(index int) int {
	if !t.tooDeep && !t.quiet {
		t.tooDeep = true
		t.report(ErrNestingTooDeep, index, index+len("#{"))
	}

	found := t.newScan(index)
	t.scans[found].end, t.scans[found].closed = index+1, true

	return found
}

func (t *tokenizer) newScan(index int) int {
	found := len(t.scans)
	t.scans = append(t.scans, scan{start: index, window: len(t.source)})

	if t.scanned == nil {
		t.scanned = map[int]int{}
	}

	t.scanned[index] = found

	return found
}

func (t *tokenizer) scanOutermostInterpolation(index int, reportUnclosed bool) (int, bool) {
	end, closed := t.scanInterpolationBody(index)

	if reportUnclosed && !closed {
		t.report(ErrUnclosedInterpolation, index, index+len("#{"))
	}

	return end, closed
}

func (t *tokenizer) scanInterpolation(index int) int {
	found := t.newScan(index)
	t.sinks = append(t.sinks, found)
	end, closed := t.scanInterpolationBody(index)
	t.sinks = t.sinks[:len(t.sinks)-1]
	t.scans[found].end, t.scans[found].closed = end, closed

	return found
}

func (s *scan) holdsIn(window int) bool {
	return s.closed && s.end <= window || s.window == window
}

func (t *tokenizer) scanInterpolationBody(index int) (int, bool) {
	pos, raw, stringInterpolation := t.pos, t.raw, t.stringInterpolation
	t.pos, t.raw, t.stringInterpolation = index+len("#{"), false, true
	t.nesting++
	end, closed := t.interpolationBodyEnd()
	t.nesting--
	t.pos, t.raw, t.stringInterpolation = pos, raw, stringInterpolation

	return end, closed
}

func (t *tokenizer) interpolationBodyEnd() (int, bool) {
	depth := 0

	for t.pos < len(t.source) {
		start := t.pos

		switch t.consumeToken() {
		case InterpolationToken:
			end, closed := t.interpolationEnd(start, false)
			if !closed {
				return end, false
			}

			t.pos = end
		case OpenCurlyToken:
			depth++
		case CloseCurlyToken:
			if depth == 0 {
				return t.pos, true
			}

			depth--
		default:
		}
	}

	return len(t.source), false
}

type interpolationReader struct {
	source    string
	tokenizer tokenizer
}

func newInterpolationReader(source string, dialect *Dialect) interpolationReader {
	reader := interpolationReader{source: source, tokenizer: newTokenizer(dialect)}
	reader.tokenizer.quiet = true

	return reader
}

func (r *interpolationReader) tokens(start, end int) ([]Token, bool) {
	t := &r.tokenizer
	t.source, t.pos, t.raw = r.source[:end], start+len("#{"), false
	t.tokens = make([]Token, 1, interpolationTokens)
	t.tokens[0] = Token{Span: Span{Start: start, End: t.pos}, Kind: InterpolationToken}
	depth := 0

	for t.pos < len(t.source) {
		switch t.appendToken().Kind {
		case InterpolationToken, OpenCurlyToken:
			depth++
		case CloseCurlyToken:
			if depth == 0 {
				return t.tokens, true
			}

			depth--
		default:
		}
	}

	return t.tokens, false
}

func (t *tokenizer) use(found int, reportUnclosed bool) {
	if t.quiet {
		return
	}

	if len(t.sinks) > 0 {
		sink := &t.scans[t.sinks[len(t.sinks)-1]]
		sink.items = append(sink.items, scanItem{nested: found + 1, unclosed: reportUnclosed})

		return
	}

	t.replay(found, reportUnclosed)
}

func (t *tokenizer) replay(found int, reportUnclosed bool) {
	for _, item := range t.scans[found].items {
		if item.nested == 0 {
			t.errors = append(t.errors, item.err)

			continue
		}

		t.replay(item.nested-1, item.unclosed)
	}

	if reportUnclosed && !t.scans[found].closed {
		t.errors = append(t.errors, Error{
			Span: Span{Start: t.scans[found].start, End: t.scans[found].start + len("#{")},
			Code: ErrUnclosedInterpolation,
		})
	}
}

func (t *tokenizer) report(code ErrorCode, start, end int) {
	found := Error{Span: Span{Start: start, End: end}, Code: code}

	if t.quiet {
		return
	}

	if len(t.sinks) > 0 {
		sink := &t.scans[t.sinks[len(t.sinks)-1]]
		sink.items = append(sink.items, scanItem{err: found})

		return
	}

	t.errors = append(t.errors, found)
}
