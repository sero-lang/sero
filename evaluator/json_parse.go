package evaluator

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

const maxJSONNestingDepth = 512

type jsonParseErr struct {
	message string
	offset  int
	line    int
	col     int
}

type jsonScanner struct {
	data    []byte
	pos     int
	nullVal ast.Node
	vecType *ast.VecType
	mapType *ast.MapType
}

var (
	jsonVecTok = &tokens.Token{Type: tokens.LBRACKET, Literal: "["}
	jsonMapTok = &tokens.Token{Type: "builtin", Literal: "Map"}
)

func parseJSONBytes(data []byte, nullVal ast.Node) (ast.Node, *jsonParseErr) {
	nullT := nullVal.GetType()
	if nullT == nil {
		nullT = ast.ANilType
	}
	u := jsonUnionType(nullT)
	s := jsonScanner{
		data:    data,
		pos:     0,
		nullVal: nullVal,
		vecType: &ast.VecType{Token: jsonVecTok, ElementType: u},
		mapType: &ast.MapType{Token: jsonMapTok, KeyType: ast.AStrType, ValueType: u},
	}

	s.skipWS()
	if s.pos >= len(s.data) {
		return nil, s.errAt(s.pos, "unexpected end of input")
	}
	val, err := s.parseValue(0)
	if err != nil {
		return nil, err
	}
	s.skipWS()
	if s.pos < len(s.data) {
		return nil, s.errAt(s.pos, "unexpected trailing data after JSON value")
	}
	return val, nil
}

func (s *jsonScanner) errAt(offset int, msg string) *jsonParseErr {
	line, col := 1, 1
	limit := offset
	if limit > len(s.data) {
		limit = len(s.data)
	}
	for i := 0; i < limit; i++ {
		if s.data[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return &jsonParseErr{
		message: msg,
		offset:  offset,
		line:    line,
		col:     col,
	}
}

func (s *jsonScanner) skipWS() {
	for s.pos < len(s.data) {
		switch s.data[s.pos] {
		case ' ', '\t', '\n', '\r':
			s.pos++
		default:
			return
		}
	}
}

func (s *jsonScanner) parseValue(depth int) (ast.Node, *jsonParseErr) {
	s.skipWS()
	if s.pos >= len(s.data) {
		return nil, s.errAt(s.pos, "unexpected end of input")
	}
	switch s.data[s.pos] {
	case '{':
		return s.parseObject(depth)
	case '[':
		return s.parseArray(depth)
	case '"':
		str, err := s.parseString()
		if err != nil {
			return nil, err
		}
		return strNode(str), nil
	case 't':
		return s.parseLiteral("true", boolNode(true))
	case 'f':
		return s.parseLiteral("false", boolNode(false))
	case 'n':
		return s.parseLiteral("null", s.nullVal)
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return s.parseNumber()
	default:
		return nil, s.errAt(s.pos, fmt.Sprintf("unexpected character %q", s.data[s.pos]))
	}
}

func (s *jsonScanner) parseLiteral(lit string, val ast.Node) (ast.Node, *jsonParseErr) {
	start := s.pos
	if start+len(lit) > len(s.data) {
		return nil, s.errAt(start, fmt.Sprintf("invalid literal, expected %q", lit))
	}
	for i := 0; i < len(lit); i++ {
		if s.data[start+i] != lit[i] {
			return nil, s.errAt(start+i, fmt.Sprintf("invalid literal, expected %q", lit))
		}
	}
	s.pos += len(lit)
	return val, nil
}

func (s *jsonScanner) parseNumber() (ast.Node, *jsonParseErr) {
	start := s.pos
	if s.pos < len(s.data) && s.data[s.pos] == '-' {
		s.pos++
		if s.pos >= len(s.data) {
			return nil, s.errAt(s.pos, "expected digit after '-'")
		}
	}
	if s.data[s.pos] == '0' {
		s.pos++
		if s.pos < len(s.data) && s.data[s.pos] >= '0' && s.data[s.pos] <= '9' {
			return nil, s.errAt(s.pos, "leading zeros are not allowed in JSON numbers")
		}
	} else if s.data[s.pos] >= '1' && s.data[s.pos] <= '9' {
		s.pos++
		for s.pos < len(s.data) && s.data[s.pos] >= '0' && s.data[s.pos] <= '9' {
			s.pos++
		}
	} else {
		return nil, s.errAt(s.pos, "expected digit in JSON number")
	}

	hasFrac := false
	if s.pos < len(s.data) && s.data[s.pos] == '.' {
		hasFrac = true
		s.pos++
		if s.pos >= len(s.data) || s.data[s.pos] < '0' || s.data[s.pos] > '9' {
			return nil, s.errAt(s.pos, "expected digit after decimal point")
		}
		for s.pos < len(s.data) && s.data[s.pos] >= '0' && s.data[s.pos] <= '9' {
			s.pos++
		}
	}

	hasExp := false
	if s.pos < len(s.data) && (s.data[s.pos] == 'e' || s.data[s.pos] == 'E') {
		hasExp = true
		s.pos++
		if s.pos < len(s.data) && (s.data[s.pos] == '+' || s.data[s.pos] == '-') {
			s.pos++
		}
		if s.pos >= len(s.data) || s.data[s.pos] < '0' || s.data[s.pos] > '9' {
			return nil, s.errAt(s.pos, "expected digit in exponent")
		}
		for s.pos < len(s.data) && s.data[s.pos] >= '0' && s.data[s.pos] <= '9' {
			s.pos++
		}
	}

	raw := string(s.data[start:s.pos])
	if !hasFrac && !hasExp {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err == nil {
			return intNode(n), nil
		}
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, s.errAt(start, "number out of range")
	}
	return &ast.Float{Value: f, Type: ast.AFloatType}, nil
}

func (s *jsonScanner) validateUTF8Slice(start, end int) *jsonParseErr {
	slice := s.data[start:end]
	if utf8.Valid(slice) {
		return nil
	}
	i := 0
	for i < len(slice) {
		r, size := utf8.DecodeRune(slice[i:])
		if r == utf8.RuneError && size == 1 {
			return s.errAt(start+i, "invalid UTF-8 byte sequence in JSON string")
		}
		i += size
	}
	return s.errAt(start, "invalid UTF-8 byte sequence in JSON string")
}

func parseHex4(data []byte, pos int) (rune, bool) {
	if pos+4 > len(data) {
		return 0, false
	}
	var val rune
	for i := 0; i < 4; i++ {
		c := data[pos+i]
		var d rune
		switch {
		case c >= '0' && c <= '9':
			d = rune(c - '0')
		case c >= 'a' && c <= 'f':
			d = rune(c-'a') + 10
		case c >= 'A' && c <= 'F':
			d = rune(c-'A') + 10
		default:
			return 0, false
		}
		val = (val << 4) | d
	}
	return val, true
}

func (s *jsonScanner) parseString() (string, *jsonParseErr) {
	openPos := s.pos
	s.pos++ // skip opening '"'
	segStart := s.pos
	var sb strings.Builder
	hasEscapes := false

	for s.pos < len(s.data) {
		c := s.data[s.pos]
		if c == '"' {
			end := s.pos
			s.pos++ // skip closing '"'
			if err := s.validateUTF8Slice(segStart, end); err != nil {
				return "", err
			}
			if !hasEscapes {
				return string(s.data[segStart:end]), nil
			}
			if segStart < end {
				sb.Write(s.data[segStart:end])
			}
			return sb.String(), nil
		}
		if c < 0x20 {
			return "", s.errAt(s.pos, "unescaped control character in JSON string")
		}
		if c == '\\' {
			if err := s.validateUTF8Slice(segStart, s.pos); err != nil {
				return "", err
			}
			if !hasEscapes {
				hasEscapes = true
				sb.Grow(len(s.data[segStart:s.pos]) + 16)
			}
			if segStart < s.pos {
				sb.Write(s.data[segStart:s.pos])
			}
			s.pos++ // skip '\'
			if s.pos >= len(s.data) {
				return "", s.errAt(s.pos, "unterminated escape sequence in JSON string")
			}
			esc := s.data[s.pos]
			s.pos++
			switch esc {
			case '"':
				sb.WriteByte('"')
			case '\\':
				sb.WriteByte('\\')
			case '/':
				sb.WriteByte('/')
			case 'b':
				sb.WriteByte('\b')
			case 'f':
				sb.WriteByte('\f')
			case 'n':
				sb.WriteByte('\n')
			case 'r':
				sb.WriteByte('\r')
			case 't':
				sb.WriteByte('\t')
			case 'u':
				u1Pos := s.pos
				r1, ok := parseHex4(s.data, s.pos)
				if !ok {
					return "", s.errAt(u1Pos, "invalid \\uXXXX hex escape")
				}
				s.pos += 4
				if r1 >= 0xD800 && r1 <= 0xDBFF {
					// High surrogate must be followed by \uXXXX low surrogate.
					if s.pos+6 > len(s.data) || s.data[s.pos] != '\\' || s.data[s.pos+1] != 'u' {
						return "", s.errAt(u1Pos, "unpaired high UTF-16 surrogate in JSON string")
					}
					u2Pos := s.pos + 2
					r2, ok := parseHex4(s.data, u2Pos)
					if !ok || r2 < 0xDC00 || r2 > 0xDFFF {
						return "", s.errAt(u2Pos, "invalid low UTF-16 surrogate in JSON string")
					}
					s.pos += 6
					sb.WriteRune(utf16.DecodeRune(r1, r2))
				} else if r1 >= 0xDC00 && r1 <= 0xDFFF {
					return "", s.errAt(u1Pos, "unpaired low UTF-16 surrogate in JSON string")
				} else {
					sb.WriteRune(r1)
				}
			default:
				return "", s.errAt(s.pos-1, fmt.Sprintf("invalid escape character %q in JSON string", esc))
			}
			segStart = s.pos
			continue
		}
		s.pos++
	}
	return "", s.errAt(openPos, "unterminated JSON string")
}

func (s *jsonScanner) parseArray(depth int) (ast.Node, *jsonParseErr) {
	if depth+1 > maxJSONNestingDepth {
		return nil, s.errAt(s.pos, fmt.Sprintf("maximum JSON nesting depth (%d) exceeded", maxJSONNestingDepth))
	}
	s.pos++ // skip '['
	s.skipWS()
	if s.pos < len(s.data) && s.data[s.pos] == ']' {
		s.pos++
		return &ast.Vector{Token: jsonVecTok, Value: []ast.Node{}, Type: s.vecType}, nil
	}
	elems := make([]ast.Node, 0, 4)
	for {
		val, err := s.parseValue(depth + 1)
		if err != nil {
			return nil, err
		}
		elems = append(elems, val)
		s.skipWS()
		if s.pos >= len(s.data) {
			return nil, s.errAt(s.pos, "unterminated JSON array")
		}
		switch s.data[s.pos] {
		case ']':
			s.pos++
			return &ast.Vector{Token: jsonVecTok, Value: elems, Type: s.vecType}, nil
		case ',':
			s.pos++
			s.skipWS()
			if s.pos < len(s.data) && s.data[s.pos] == ']' {
				return nil, s.errAt(s.pos, "trailing comma in JSON array")
			}
		default:
			return nil, s.errAt(s.pos, "expected ',' or ']' in JSON array")
		}
	}
}

func (s *jsonScanner) parseObject(depth int) (ast.Node, *jsonParseErr) {
	if depth+1 > maxJSONNestingDepth {
		return nil, s.errAt(s.pos, fmt.Sprintf("maximum JSON nesting depth (%d) exceeded", maxJSONNestingDepth))
	}
	s.pos++ // skip '{'
	s.skipWS()
	if s.pos < len(s.data) && s.data[s.pos] == '}' {
		s.pos++
		return &ast.Map{Token: jsonMapTok, Buckets: nil, Size: 0, Type: s.mapType}, nil
	}
	buckets := make(map[int64][]ast.MapEntry, 4)
	size := 0
	for {
		s.skipWS()
		if s.pos >= len(s.data) {
			return nil, s.errAt(s.pos, "unterminated JSON object")
		}
		if s.data[s.pos] != '"' {
			return nil, s.errAt(s.pos, "expected string key in JSON object")
		}
		key, err := s.parseString()
		if err != nil {
			return nil, err
		}
		s.skipWS()
		if s.pos >= len(s.data) || s.data[s.pos] != ':' {
			return nil, s.errAt(s.pos, "expected ':' after JSON object key")
		}
		s.pos++ // skip ':'
		val, err := s.parseValue(depth + 1)
		if err != nil {
			return nil, err
		}

		h := hashTaggedString('S', key)
		bucket := buckets[h]
		replaced := false
		for i := range bucket {
			if ks, ok := bucket[i].Key.(*ast.String); ok && ks.Value == key {
				bucket[i].Value = val
				replaced = true
				break
			}
		}
		if !replaced {
			buckets[h] = append(bucket, ast.MapEntry{Key: strNode(key), Value: val})
			size++
		}

		s.skipWS()
		if s.pos >= len(s.data) {
			return nil, s.errAt(s.pos, "unterminated JSON object")
		}
		switch s.data[s.pos] {
		case '}':
			s.pos++
			return &ast.Map{Token: jsonMapTok, Buckets: buckets, Size: size, Type: s.mapType}, nil
		case ',':
			s.pos++
			s.skipWS()
			if s.pos < len(s.data) && s.data[s.pos] == '}' {
				return nil, s.errAt(s.pos, "trailing comma in JSON object")
			}
		default:
			return nil, s.errAt(s.pos, "expected ',' or '}' in JSON object")
		}
	}
}
