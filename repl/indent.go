package repl

import "strings"

func countLeadingSpaces(line []rune) int {
	n := 0
	for n < len(line) && line[n] == ' ' {
		n++
	}
	return n
}

func indentLevel(line []rune) int {
	return countLeadingSpaces(line) / IndentWidth
}

func isBlankLine(line []rune) bool {
	for _, r := range line {
		if r != '\t' && r != ' ' {
			return false
		}
	}
	return true
}

// stripComment returns line with any trailing `;` comment removed. A `;` inside a
// string literal does not start a comment. Assumes the line starts outside a string.
func stripComment(line []rune) []rune {
	inStr := false
	for i, r := range line {
		if r == '"' {
			inStr = !inStr
		} else if r == ';' && !inStr {
			return line[:i]
		}
	}
	return line
}

// isDocCommentLine reports whether line begins (after optional spaces) with an
// exact `;;` doc comment (two semicolons, not `;;;`+).
func isDocCommentLine(line []rune) bool {
	i := countLeadingSpaces(line)
	if i+2 > len(line) || line[i] != ';' || line[i+1] != ';' {
		return false
	}
	return i+2 == len(line) || line[i+2] != ';'
}

// isBlankOrCommentLine reports whether line has no code (only whitespace and/or an ordinary `;` comment).
func isBlankOrCommentLine(line []rune) bool {
	if isDocCommentLine(line) {
		return false
	}
	return isBlankLine(stripComment(line))
}

// scanDelimiters tracks unmatched (), [], {}, and string literals across lines.
// Matches lm's lexer string rule where '"' starts/ends strings without backslash escapes.
// Everything after a `;` (outside a string) up to the end of the line is a comment and ignored.
func scanDelimiters(lines [][]rune) (paren, bracket, brace int, inString bool) {
	for _, line := range lines {
	lineLoop:
		for _, r := range line {
			if inString {
				if r == '"' {
					inString = false
				}
				continue
			}
			switch r {
			case ';':
				break lineLoop
			case '"':
				inString = true
			case '(':
				paren++
			case ')':
				if paren > 0 {
					paren--
				}
			case '[':
				bracket++
			case ']':
				if bracket > 0 {
					bracket--
				}
			case '{':
				brace++
			case '}':
				if brace > 0 {
					brace--
				}
			}
		}
	}
	return paren, bracket, brace, inString
}

// splitLineTopTokens splits a single line into top-level logical items,
// keeping balanced (...), [...], {...}, and "..." expressions as single items.
// A trailing `;` comment is ignored.
func splitLineTopTokens(line []rune) []string {
	line = stripComment(line)
	var toks []string
	i := 0
	n := len(line)
	for i < n {
		for i < n && (line[i] == ' ' || line[i] == '\t' || line[i] == ',') {
			i++
		}
		if i >= n {
			break
		}
		start := i
		depth := 0
		inStr := false
		for i < n {
			r := line[i]
			if inStr {
				if r == '"' {
					inStr = false
				}
				i++
				continue
			}
			if r == '"' {
				inStr = true
				i++
				continue
			}
			if r == '(' || r == '[' || r == '{' {
				depth++
				i++
				continue
			}
			if r == ')' || r == ']' || r == '}' {
				if depth > 0 {
					depth--
				}
				i++
				continue
			}
			if depth == 0 && (r == ' ' || r == '\t' || r == ',') {
				if r == ',' && i > start && isASCIIDigit(line[i-1]) && i+1 < n && isASCIIDigit(line[i+1]) {
					i++
					continue
				}
				break
			}
			i++
		}
		toks = append(toks, string(line[start:i]))
	}
	return toks
}

func isASCIIDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

func isCommaContinuationLine(line []rune) bool {
	for _, r := range line {
		if r == ' ' {
			continue
		}
		return r == ','
	}
	return false
}

// isLowercaseTypeParamVec reports whether tok looks like a parameterized type
// parameter vector such as `[t]` or `[e t]` (lowercase identifiers), as opposed
// to a concrete tuple type like `[Int Int]`.
func isLowercaseTypeParamVec(tok string) bool {
	if len(tok) < 3 || tok[0] != '[' || tok[len(tok)-1] != ']' {
		return false
	}
	inner := strings.TrimSpace(tok[1 : len(tok)-1])
	if inner == "" {
		return false
	}
	parts := strings.Fields(inner)
	for _, p := range parts {
		if len(p) == 0 || p[0] < 'a' || p[0] > 'z' {
			return false
		}
	}
	return true
}

func isInsideMatchPattern(lines [][]rune, row int) bool {
	curIndent := indentLevel(lines[row])
	if curIndent == 0 {
		return false
	}
	toks := splitLineTopTokens(lines[row])
	if len(toks) != 1 {
		return false
	}
	for r := row - 1; r >= 0; r-- {
		if isBlankOrCommentLine(lines[r]) {
			continue
		}
		parentIndent := indentLevel(lines[r])
		if parentIndent < curIndent {
			if parentIndent != curIndent-1 {
				return false
			}
			parentToks := splitLineTopTokens(lines[r])
			return len(parentToks) > 0 && parentToks[0] == "match"
		}
	}
	return false
}

// lineOpensBlock reports whether lines[row] begins an lm construct that expects
// an indented body on subsequent lines.
func lineOpensBlock(lines [][]rune, row int) bool {
	if row < 0 || row >= len(lines) || isBlankLine(lines[row]) || isCommaContinuationLine(lines[row]) {
		return false
	}
	toks := splitLineTopTokens(lines[row])
	if len(toks) == 0 {
		return false
	}
	switch toks[0] {
	case "defn", "defmacro", "msg":
		return len(toks) == 3
	case "protocol", "enum":
		return len(toks) <= 3
	case "impl":
		if len(toks) < 2 {
			return true
		}
		for _, tok := range toks[1:] {
			if strings.HasPrefix(tok, "(msg") || strings.HasPrefix(tok, "(anno") {
				return false
			}
		}
		return true
	case "match", "->", "->>":
		return len(toks) <= 2
	case "cond", "do":
		return len(toks) == 1
	case "let", "local", "derive":
		return len(toks) == 2
	case "anno":
		return len(toks) == 2
	case "type", "alias":
		if len(toks) == 2 {
			return true
		}
		if len(toks) == 3 && isLowercaseTypeParamVec(toks[2]) {
			return true
		}
		return false
	default:
		return isInsideMatchPattern(lines, row)
	}
}

func lineHasUnclosedOpenBrace(line []rune) bool {
	brace := 0
	inStr := false
	for _, r := range stripComment(line) {
		if inStr {
			if r == '"' {
				inStr = false
			}
			continue
		}
		switch r {
		case '"':
			inStr = true
		case '{':
			brace++
		case '}':
			if brace > 0 {
				brace--
			}
		}
	}
	return brace > 0
}

func lineClosesDelimiter(line []rune) bool {
	trimmed := strings.TrimSpace(string(stripComment(line)))
	if trimmed == "" {
		return false
	}
	last := trimmed[len(trimmed)-1]
	return last == ')' || last == ']' || last == '}'
}

// NextLineIndent calculates the number of 4-space indent levels to insert on a new line
// created when pressing Enter on lines[row].
func NextLineIndent(lines [][]rune, row int) int {
	if row < 0 || row >= len(lines) {
		return 0
	}
	curIndent := indentLevel(lines[row])
	if lineOpensBlock(lines, row) || lineHasUnclosedOpenBrace(lines[row]) {
		return curIndent + 1
	}
	return curIndent
}

// ShouldSubmit reports whether pressing Enter at (row, col) should submit the buffer
// for evaluation rather than inserting another line.
func ShouldSubmit(lines [][]rune, row, col int) bool {
	if len(lines) == 0 {
		return true
	}
	// If cursor is not on the final line, Enter splits/inserts a newline in place.
	if row != len(lines)-1 {
		return false
	}
	// Never submit while strings or delimiters are still open.
	paren, bracket, brace, inStr := scanDelimiters(lines)
	if paren > 0 || bracket > 0 || brace > 0 || inStr {
		return false
	}

	// Single-line input: submit unless the line starts a block expecting an indented body
	// or a `;;` doc comment expecting a following line or declaration.
	if len(lines) == 1 {
		if isBlankLine(lines[0]) {
			return true
		}
		if isDocCommentLine(lines[0]) {
			return false
		}
		return !lineOpensBlock(lines, 0)
	}

	// Multi-line input: submit on an empty/whitespace-only final line (Python PyREPL convention),
	// or when the final line at column 0 closes a balanced delimiter (e.g. `}` of a struct).
	lastLine := lines[row]
	if isBlankLine(lastLine) {
		return true
	}
	if countLeadingSpaces(lastLine) == 0 && col == len(lastLine) && lineClosesDelimiter(lastLine) && !lineOpensBlock(lines, row) {
		return true
	}
	return false
}
