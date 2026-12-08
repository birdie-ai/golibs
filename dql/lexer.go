package dql

import (
	"errors"
	"fmt"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

type lexer struct {
	in   []byte
	pos  int
	line int // start at zero
	col  int

	lookahead []tokval
}

// lexer errors
var (
	errUnfinishedEscape = errors.New(`unfinished escape (\)`)
	errUnknownEscapeSeq = errors.New(`unknown escape sequence`)
	errUnfinishedString = errors.New(`unfinished string`)
	errUnexpectedChar   = errors.New(`unexpected character`)
)

func newlexer(in string) *lexer {
	return &lexer{
		in:  []byte(in),
		col: 1,
	}
}

func (l *lexer) Peek() (tokval, error) {
	if len(l.lookahead) > 0 {
		return l.lookahead[0], nil
	}
	return l.PeekNext()
}

func (l *lexer) PeekNext() (tokval, error) {
	tok, err := l.next()
	if err != nil {
		return tokval{}, err
	}
	l.lookahead = append(l.lookahead, tok)
	if size := len(l.lookahead); size > 2 {
		panic(fmt.Sprintf("unexpected lookahead size: %d (%+v)", size, l.lookahead))
	}
	return tok, nil
}

func (l *lexer) Eat(n int) {
	if size := len(l.lookahead); size < n {
		panic(fmt.Sprintf("unexpected eat(%d) call... only %d lookahead items", n, size))
	}
	l.lookahead = l.lookahead[n:]
}

func (l *lexer) Next() (tokval, error) {
	if len(l.lookahead) > 0 {
		tok := l.lookahead[0]
		l.Eat(1)
		return tok, nil
	}
	return l.next()
}

func (l *lexer) next() (tokval, error) {
	l.skipblank()
	curpos := Pos{Byte: l.pos, Line: l.line, Column: l.col}
	r := l.nextRune()
	if r == eof {
		return l.newtok(eofToken, ""), nil
	}
	switch r {
	case '(':
		return newtokat(lparenToken, "(", curpos), nil
	case ')':
		return newtokat(rparenToken, ")", curpos), nil
	case '[':
		return newtokat(lbrackToken, "[", curpos), nil
	case ']':
		return newtokat(rbrackToken, "]", curpos), nil
	case '{':
		return newtokat(lbraceToken, "{", curpos), nil
	case '}':
		return newtokat(rbraceToken, "}", curpos), nil
	case '.':
		return newtokat(dotToken, ".", curpos), nil
	case ':':
		return newtokat(colonToken, ":", curpos), nil
	case ',':
		return newtokat(commaToken, ",", curpos), nil
	case ';':
		return newtokat(semicolonToken, ";", curpos), nil
	case '=':
		return newtokat(equalToken, "=", curpos), nil
	case '"':
		return l.lexString(curpos)
	default:
		if unicode.IsLetter(r) {
			return l.lexIdent(r, curpos), nil
		}
		if unicode.IsDigit(r) {
			return l.lexNumber(r, curpos), nil
		}
		return tokval{}, Error{
			err:    fmt.Errorf("%w: %q", errUnexpectedChar, r),
			Line:   curpos.Line,
			Column: curpos.Column,
		}
	}
}

func (l *lexer) lexIdent(r rune, pos Pos) tokval {
	// keywords are ident but lexically different!
	ident := make([]rune, 1, 6)
	ident[0] = r
	// Only a path step (content.pt-BR) takes '-', so LIMIT-1 is not an ident.
	pathStep := pos.Byte > 0 && l.in[pos.Byte-1] == '.'
	for {
		r, width := l.peek()
		if r == eof {
			break
		}
		if r == '-' && pathStep {
			if after, _ := utf8.DecodeRune(l.in[l.pos+width:]); !unicode.IsLetter(after) && !unicode.IsDigit(after) {
				break
			}
		} else if !unicode.IsLetter(r) && r != '_' && !unicode.IsDigit(r) {
			break
		}
		l.eat(r, width)
		ident = append(ident, r)
	}
	str := string(ident)
	if _, ok := keywords[str]; ok {
		return newtokat(keywordToken, str, pos)
	}
	return newtokat(identToken, str, pos)
}

// TODO(i4k): handle float. Maybe there should be benefits if we distinguish integer and float
// at the lexer level... still thinking about this.
func (l *lexer) lexNumber(r rune, pos Pos) tokval {
	number := make([]rune, 1, 10)
	number[0] = r
	for {
		r, width := l.peek()
		if r == eof {
			break
		}
		if !unicode.IsDigit(r) {
			break
		}
		l.eat(r, width)
		number = append(number, r)
	}
	return newtokat(numberToken, string(number), pos)
}

// lexString accepts the JSON escapes, so strings written by the encoder (json.Marshal) parse back.
func (l *lexer) lexString(pos Pos) (tokval, error) {
	str := make([]rune, 0, 64)
	for {
		r := l.nextRune()
		switch r {
		case eof:
			return tokval{}, Error{
				err:    errUnfinishedString,
				Line:   l.line,
				Column: l.col,
			}
		case '"':
			// A lone surrogate left in str becomes U+FFFD here, as in encoding/json.
			return tokval{Type: stringToken, Value: string(str), Pos: pos}, nil
		case '\\':
			r, err := l.lexEscape()
			if err != nil {
				return tokval{}, err
			}
			if n := len(str); n > 0 && utf16.IsSurrogate(str[n-1]) {
				if pair := utf16.DecodeRune(str[n-1], r); pair != unicode.ReplacementChar {
					str[n-1] = pair
					continue
				}
			}
			str = append(str, r)
		default:
			str = append(str, r)
		}
	}
}

func (l *lexer) lexEscape() (rune, error) {
	line, col := l.line, l.col
	r := l.nextRune()
	switch r {
	case '"', '\\', '/':
		return r, nil
	case 'b':
		return '\b', nil
	case 'f':
		return '\f', nil
	case 'n':
		return '\n', nil
	case 'r':
		return '\r', nil
	case 't':
		return '\t', nil
	case 'u':
		return l.lexHex4()
	case eof:
		return 0, Error{
			err:    errUnfinishedEscape,
			Line:   line,
			Column: col,
		}
	default:
		return 0, Error{
			err:    fmt.Errorf("%w: %q", errUnknownEscapeSeq, r),
			Line:   line,
			Column: col,
		}
	}
}

func (l *lexer) lexHex4() (rune, error) {
	var v rune
	for range 4 {
		line, col := l.line, l.col
		r := l.nextRune()
		switch {
		case r >= '0' && r <= '9':
			v = v<<4 | (r - '0')
		case r >= 'a' && r <= 'f':
			v = v<<4 | (r - 'a' + 10)
		case r >= 'A' && r <= 'F':
			v = v<<4 | (r - 'A' + 10)
		case r == eof:
			return 0, Error{
				err:    errUnfinishedEscape,
				Line:   line,
				Column: col,
			}
		default:
			return 0, Error{
				err:    fmt.Errorf("%w: \\u with %q", errUnknownEscapeSeq, r),
				Line:   line,
				Column: col,
			}
		}
	}
	return v, nil
}

func (l *lexer) peek() (rune, int) {
	if l.pos >= len(l.in) {
		return eof, 0
	}
	r, width := utf8.DecodeRune(l.in[l.pos:])
	return r, width
}

func (l *lexer) nextRune() (r rune) {
	r, width := l.peek()
	if r == eof {
		return r
	}
	l.eat(r, width)
	return r
}

func (l *lexer) skipblank() {
	for {
		r, width := l.peek()
		if r == eof {
			return
		}
		if !unicode.IsSpace(r) {
			return
		}
		l.eat(r, width)
	}
}

func (l *lexer) eat(r rune, width int) {
	l.pos += width
	if r == '\n' {
		l.line++
		l.col = 0
	} else {
		l.col++
	}
}

func (l *lexer) newtok(t toktype, val string) tokval {
	return newtokat(t, val, Pos{Byte: l.pos, Line: l.line, Column: l.col})
}

func newtokat(t toktype, val string, pos Pos) tokval {
	return tokval{
		Type:  t,
		Value: val,
		Pos:   pos,
	}
}

const eof = -1
