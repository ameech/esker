package esk

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Node is the entire grammar. Code and data share one representation, which is
// why this stays this small.
type Node struct {
	Atom     string // symbol, number text, or decoded string contents
	IsString bool   // true if Atom came from a "..." literal
	List     []Node
	IsList   bool
	Span     [2]int // byte offsets into the source, for error messages
}

func (n Node) String() string {
	if n.IsString {
		return strconv.Quote(n.Atom)
	}
	if !n.IsList {
		return n.Atom
	}
	parts := make([]string, len(n.List))
	for i, c := range n.List {
		parts[i] = c.String()
	}
	return "(" + strings.Join(parts, " ") + ")"
}

type tokenKind uint8

const (
	tokLParen tokenKind = iota
	tokRParen
	tokQuote
	tokAtom
	tokString
)

type token struct {
	kind tokenKind
	text string
	pos  int
	end  int
}

func tokenize(src string) ([]token, error) {
	var toks []token
	i := 0
	for i < len(src) {
		c := src[i]

		switch {
		case c == ';':
			for i < len(src) && src[i] != '\n' {
				i++
			}

		case unicode.IsSpace(rune(c)):
			i++

		case c == '(':
			toks = append(toks, token{tokLParen, "(", i, i + 1})
			i++

		case c == ')':
			toks = append(toks, token{tokRParen, ")", i, i + 1})
			i++

		case c == '\'':
			toks = append(toks, token{tokQuote, "'", i, i + 1})
			i++

		case c == '"':
			start := i
			i++
			var sb strings.Builder
			closed := false
			for i < len(src) {
				if src[i] == '\\' && i+1 < len(src) {
					switch src[i+1] {
					case 'n':
						sb.WriteByte('\n')
					case 't':
						sb.WriteByte('\t')
					case 'r':
						sb.WriteByte('\r')
					case '\\':
						sb.WriteByte('\\')
					case '"':
						sb.WriteByte('"')
					default:
						sb.WriteByte(src[i+1])
					}
					i += 2
					continue
				}
				if src[i] == '"' {
					i++
					closed = true
					break
				}
				sb.WriteByte(src[i])
				i++
			}
			if !closed {
				return nil, fmt.Errorf("unterminated string starting at offset %d", start)
			}
			toks = append(toks, token{tokString, sb.String(), start, i})

		default:
			start := i
			for i < len(src) && !isDelim(src[i]) {
				i++
			}
			toks = append(toks, token{tokAtom, src[start:i], start, i})
		}
	}
	return toks, nil
}

func isDelim(c byte) bool {
	return c == '(' || c == ')' || c == '"' || c == ';' || c == '\'' ||
		unicode.IsSpace(rune(c))
}

// Read parses every top-level form in src.
func Read(src string) ([]Node, error) {
	toks, err := tokenize(src)
	if err != nil {
		return nil, err
	}
	var nodes []Node
	pos := 0
	for pos < len(toks) {
		n, next, err := readForm(toks, pos)
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, n)
		pos = next
	}
	return nodes, nil
}

func readForm(toks []token, pos int) (Node, int, error) {
	if pos >= len(toks) {
		return Node{}, pos, fmt.Errorf("unexpected end of input")
	}
	t := toks[pos]

	switch t.kind {
	case tokRParen:
		return Node{}, pos, fmt.Errorf("unexpected ')' at offset %d", t.pos)

	case tokAtom:
		return Node{Atom: t.text, Span: [2]int{t.pos, t.end}}, pos + 1, nil

	case tokString:
		return Node{Atom: t.text, IsString: true, Span: [2]int{t.pos, t.end}}, pos + 1, nil

	case tokQuote:
		// 'x reads as (quote x) so the evaluator only ever sees one form.
		inner, next, err := readForm(toks, pos+1)
		if err != nil {
			return Node{}, pos, err
		}
		return Node{
			IsList: true,
			List: []Node{
				{Atom: "quote", Span: [2]int{t.pos, t.end}},
				inner,
			},
			Span: [2]int{t.pos, inner.Span[1]},
		}, next, nil

	case tokLParen:
		list := []Node{}
		p := pos + 1
		for {
			if p >= len(toks) {
				return Node{}, pos, fmt.Errorf("unclosed '(' at offset %d", t.pos)
			}
			if toks[p].kind == tokRParen {
				return Node{
					IsList: true,
					List:   list,
					Span:   [2]int{t.pos, toks[p].end},
				}, p + 1, nil
			}
			child, next, err := readForm(toks, p)
			if err != nil {
				return Node{}, pos, err
			}
			list = append(list, child)
			p = next
		}
	}
	return Node{}, pos, fmt.Errorf("unhandled token at offset %d", t.pos)
}

// atomValue classifies a non-list node. Numbers and strings self-evaluate;
// everything else is a symbol to be looked up.
func atomValue(n Node) (Value, bool) {
	if n.IsString {
		return String(n.Atom), true
	}
	switch n.Atom {
	case "#t", "true":
		return True, true
	case "#f", "false":
		return False, true
	case "nil":
		return Nil, true
	}
	if f, err := strconv.ParseFloat(n.Atom, 64); err == nil {
		return Number(f), true
	}
	return Nil, false // it's a symbol
}
