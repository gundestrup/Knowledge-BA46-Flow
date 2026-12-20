// Package markdown wraps goldmark's CommonMark AST so KBM-flow's link
// extraction, semantic projections, link retargeting and entity prose scanning
// share one standards-compliant parser instead of hand-rolled regexes.
package markdown

import (
	"bytes"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Link is one Markdown link or image destination.
type Link struct {
	Label       string
	Destination string
	Image       bool
}

// LinkSpan describes an inline Markdown link or image in the source.
type LinkSpan struct {
	Label            string
	Destination      string
	Image            bool
	Start            int // start of the complete inline construct
	LabelStart       int // between '[' and ']'
	LabelEnd         int
	DestinationStart int // destination token inside optional angle brackets
	DestinationEnd   int
	End              int // after the closing ')'
}

// Line is one source line outside code blocks.
type Line struct {
	Text   string
	Number int
}

func nodeText(source []byte, n ast.Node) string {
	var out strings.Builder
	_ = ast.Walk(n, func(child ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if text, ok := child.(*ast.Text); ok {
			out.Write(text.Segment.Value(source))
		}
		return ast.WalkContinue, nil
	})
	return strings.TrimSpace(out.String())
}

func parse(source []byte) ast.Node {
	return goldmark.DefaultParser().Parse(text.NewReader(source))
}

// Links returns Markdown links and images in source order, including reference
// links and images. Links inside code blocks or code spans never appear.
func Links(body string) []Link {
	source := []byte(body)
	doc := parse(source)
	var out []Link
	err := ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.CodeSpan, *ast.FencedCodeBlock, *ast.CodeBlock:
			return ast.WalkSkipChildren, nil
		case *ast.Link:
			label, _, _, ok := labelSpan(source, node)
			if !ok {
				label = nodeText(source, node)
			}
			out = append(out, Link{Label: label, Destination: string(node.Destination)})
		case *ast.Image:
			label, _, _, ok := labelSpan(source, node)
			if !ok {
				label = nodeText(source, node)
			}
			out = append(out, Link{Label: label, Destination: string(node.Destination), Image: true})
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		return nil
	}
	return out
}

// InlineLinkSpans returns inline links/images (not reference links) with source
// offsets suitable for safe source rewriting.
func InlineLinkSpans(body string) []LinkSpan {
	source := []byte(body)
	doc := parse(source)
	var spans []LinkSpan
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.CodeSpan, *ast.FencedCodeBlock, *ast.CodeBlock:
			return ast.WalkSkipChildren, nil
		case *ast.Link:
			if span, ok := inlineSpan(source, node); ok {
				spans = append(spans, span)
			}
		case *ast.Image:
			if span, ok := inlineSpan(source, node); ok {
				spans = append(spans, span)
			}
		}
		return ast.WalkContinue, nil
	})
	sort.SliceStable(spans, func(i, j int) bool { return spans[i].Start < spans[j].Start })
	return spans
}

func inlineSpan(source []byte, n ast.Node) (LinkSpan, bool) {
	label, labelStart, labelEnd, ok := labelSpan(source, n)
	if !ok {
		return LinkSpan{}, false
	}
	open := labelEnd + 1
	if open >= len(source) || source[open] != '(' {
		return LinkSpan{}, false
	}
	destination, destStart, destEnd, close, ok := parseDestination(source, open)
	if !ok {
		return LinkSpan{}, false
	}
	_, isImage := n.(*ast.Image)
	start := n.Pos()
	if start < 0 || start >= len(source) {
		start = labelStart - 1
	}
	if isImage && start > 0 && source[start-1] == '!' {
		start--
	}
	return LinkSpan{
		Label: label, Destination: destination, Image: isImage,
		Start: start, LabelStart: labelStart, LabelEnd: labelEnd,
		DestinationStart: destStart, DestinationEnd: destEnd, End: close,
	}, true
}

func labelSpan(source []byte, n ast.Node) (string, int, int, bool) {
	pos := n.Pos()
	if pos < 0 || pos >= len(source) {
		return "", 0, 0, false
	}
	open := pos
	if _, isImage := n.(*ast.Image); isImage && source[open] == '!' {
		open++
	}
	if open >= len(source) || source[open] != '[' {
		if open+1 < len(source) && source[open] == '!' && source[open+1] == '[' {
			open++
		} else {
			return "", 0, 0, false
		}
	}
	maxStop := -1
	_ = ast.Walk(n, func(child ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || child == n {
			return ast.WalkContinue, nil
		}
		if t, ok := child.(*ast.Text); ok && t.Segment.Stop > maxStop {
			maxStop = t.Segment.Stop
		}
		return ast.WalkContinue, nil
	})
	if maxStop < open+1 {
		maxStop = open + 1
	}
	close := -1
	for i := maxStop; i < len(source); i++ {
		if source[i] == '\\' {
			i++
			continue
		}
		if source[i] == ']' {
			close = i
			break
		}
	}
	if close < 0 {
		return "", 0, 0, false
	}
	return string(source[open+1 : close]), open + 1, close, true
}

// parseDestination parses a CommonMark inline destination starting at '(' and
// returns the destination token and its source span.
func parseDestination(source []byte, open int) (target string, start, end, close int, ok bool) {
	depth, quote := 1, byte(0)
	angle := false
	for i := open + 1; i < len(source); i++ {
		ch := source[i]
		if ch == '\\' {
			i++
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if (ch == '"' || ch == '\'') && !angle {
			quote = ch
			continue
		}
		switch ch {
		case '<':
			angle = true
		case '>':
			angle = false
		case '(':
			if !angle {
				depth++
			}
		case ')':
			if angle {
				continue
			}
			depth--
			if depth == 0 {
				raw := source[open+1 : i]
				trimmed := bytes.TrimSpace(raw)
				leading := bytes.Index(raw, trimmed)
				if leading < 0 {
					leading = 0
				}
				if len(trimmed) == 0 {
					return "", 0, 0, i + 1, true
				}
				if trimmed[0] == '<' {
					e := bytes.IndexByte(trimmed[1:], '>')
					if e < 0 {
						return "", 0, 0, 0, false
					}
					start = open + 1 + leading + 1
					end = start + e
					return string(source[start:end]), start, end, i + 1, true
				}
				fieldEnd := 0
				for fieldEnd < len(trimmed) && !isSpace(trimmed[fieldEnd]) {
					fieldEnd++
				}
				start = open + 1 + leading
				end = start + fieldEnd
				return string(source[start:end]), start, end, i + 1, true
			}
		}
	}
	return "", 0, 0, 0, false
}

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

// AutoLinkURLs returns autolink URLs in source order.
func AutoLinkURLs(body string) []string {
	source := []byte(body)
	doc := parse(source)
	var out []string
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.CodeSpan, *ast.FencedCodeBlock, *ast.CodeBlock:
			return ast.WalkSkipChildren, nil
		case *ast.AutoLink:
			if node.AutoLinkType == ast.AutoLinkURL {
				out = append(out, string(node.URL(source)))
			}
		}
		return ast.WalkContinue, nil
	})
	return out
}

// TextSegments returns source text outside code blocks and code spans.
func TextSegments(body string) []string {
	source := []byte(body)
	doc := parse(source)
	var out []string
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.CodeSpan, *ast.FencedCodeBlock, *ast.CodeBlock:
			return ast.WalkSkipChildren, nil
		case *ast.Text:
			out = append(out, string(node.Segment.Value(source)))
		}
		return ast.WalkContinue, nil
	})
	return out
}

// ProseLines returns source lines outside fenced and indented code blocks,
// preserving original line text and 1-based line numbers.
func ProseLines(body string) []Line {
	source := []byte(body)
	doc := parse(source)
	lineStarts := []int{0}
	for i, b := range source {
		if b == '\n' {
			lineStarts = append(lineStarts, i+1)
		}
	}
	lineAt := func(offset int) int {
		if offset < 0 {
			return 0
		}
		i := sort.Search(len(lineStarts), func(i int) bool { return lineStarts[i] > offset }) - 1
		if i < 0 {
			return 0
		}
		return i
	}
	skip := map[int]bool{}
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch x := n.(type) {
		case *ast.FencedCodeBlock:
			start := lineAt(x.Pos())
			end := start + 1 // closing fence line for an empty block
			if x.Lines().Len() > 0 {
				last := x.Lines().At(x.Lines().Len() - 1)
				end = lineAt(last.Stop-1) + 1 // include closing fence
			}
			for i := start; i <= end && i < len(lineStarts); i++ {
				skip[i] = true
			}
			return ast.WalkSkipChildren, nil
		case *ast.CodeBlock:
			if x.Lines().Len() == 0 {
				return ast.WalkSkipChildren, nil
			}
			start := lineAt(x.Lines().At(0).Start)
			end := lineAt(x.Lines().At(x.Lines().Len()-1).Stop - 1)
			for i := start; i <= end && i < len(lineStarts); i++ {
				skip[i] = true
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	lines := strings.Split(body, "\n")
	out := make([]Line, 0, len(lines))
	for i, line := range lines {
		if skip[i] {
			continue
		}
		out = append(out, Line{Text: line, Number: i + 1})
	}
	return out
}
