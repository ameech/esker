package esk

import "fmt"

// Complete reports whether src contains only balanced top-level forms, so a
// REPL knows when to stop accumulating lines. It tracks strings and comments so
// a paren inside "(" or after ';' doesn't count.
//
// Returns an error only for input that can never be completed by appending
// more text — an unmatched ')'.
func Complete(src string) (bool, error) {
	depth := 0
	inString := false
	inComment := false

	for i := 0; i < len(src); i++ {
		c := src[i]

		if inComment {
			if c == '\n' {
				inComment = false
			}
			continue
		}

		if inString {
			if c == '\\' {
				i++ // skip the escaped byte
				continue
			}
			if c == '"' {
				inString = false
			}
			continue
		}

		switch c {
		case ';':
			inComment = true
		case '"':
			inString = true
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return false, fmt.Errorf("unexpected ')' at offset %d", i)
			}
		}
	}

	return depth == 0 && !inString, nil
}
