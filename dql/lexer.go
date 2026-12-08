package dql

import (
	"errors"
	"fmt"
	"strconv"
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
	for {
		r, width := l.peek()
		if r == eof {
			break
		}
		// '-' allows BCP 47 language tags as path steps, such as content.pt-BR.
		if !unicode.IsLetter(r) && r != '_' && r != '-' && !unicode.IsDigit(r) {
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
			return tokval{}, l.errorf(errUnfinishedString)
		case '"':
			return tokval{Type: stringToken, Value: string(str), Pos: pos}, nil
		case '\\':
			r, err := l.lexEscape()
			if err != nil {
				return tokval{}, err
			}
			str = append(str, r)
		default:
			str = append(str, r)
		}
	}
}

func (l *lexer) lexEscape() (rune, error) {
	r := l.nextRune()
	switch r {
	case eof:
		return 0, l.errorf(errUnfinishedEscape)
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
		r, err := l.lexHex4()
		if err != nil {
			return 0, err
		}
		if !utf16.IsSurrogate(r) {
			return r, nil
		}
		// A surrogate pair is written as two \u escapes; a lone surrogate becomes U+FFFD, as in encoding/json.
		if r < 0xDC00 && l.pos+1 < len(l.in) && l.in[l.pos] == '\\' && l.in[l.pos+1] == 'u' {
			pos, line, col := l.pos, l.line, l.col
			l.nextRune()
			l.nextRune()
			if r2, err := l.lexHex4(); err == nil && r2 >= 0xDC00 && r2 < 0xE000 {
				return utf16.DecodeRune(r, r2), nil
			}
			// Not a low surrogate: rewind so the next escape is lexed on its own.
			l.pos, l.line, l.col = pos, line, col
		}
		return unicode.ReplacementChar, nil
	default:
		return 0, l.errorf(fmt.Errorf("%w: \\%c", errUnknownEscapeSeq, r))
	}
}

func (l *lexer) lexHex4() (rune, error) {
	if l.pos+4 > len(l.in) {
		return 0, l.errorf(errUnfinishedEscape)
	}
	hex := string(l.in[l.pos : l.pos+4])
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return 0, l.errorf(fmt.Errorf("%w: \\u%s", errUnknownEscapeSeq, hex))
	}
	for range 4 {
		l.nextRune()
	}
	return rune(v), nil
}

func (l *lexer) errorf(err error) Error {
	return Error{err: err, Line: l.line, Column: l.col}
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
