package dql

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode"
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
	errUnexpectedChar = errors.New(`unexpected character`)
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
		if !isIdentChar(r) {
			break
		}
		l.eat(r, width)
		ident = append(ident, r)
	}
	if ident[len(ident)-1] == '-' {
		ident = ident[:len(ident)-1]
		l.pos--
		l.col--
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

func (l *lexer) lexString(pos Pos) (tokval, error) {
	dec := json.NewDecoder(bytes.NewReader(l.in[pos.Byte:]))
	tok, err := dec.Token()
	if err != nil {
		return tokval{}, l.jsonSyntaxError(pos, l.in[pos.Byte:], err)
	}
	str, ok := tok.(string)
	if !ok {
		return tokval{}, Error{
			err:    fmt.Errorf("%w: expected JSON string, found %T", errUnexpectedChar, tok),
			Line:   pos.Line,
			Column: pos.Column,
		}
	}
	end := pos.Byte + int(dec.InputOffset())
	for l.pos < end {
		r, width := l.peek()
		l.eat(r, width)
	}
	return tokval{Type: stringToken, Value: str, Pos: pos}, nil
}

func (l *lexer) jsonSyntaxError(pos Pos, in []byte, err error) error {
	offset := 0
	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) {
		offset = int(syntaxErr.Offset) - 1
		if offset < 0 {
			offset = 0
		} else if offset > len(in) {
			offset = len(in)
		}
	} else if errors.Is(err, io.ErrUnexpectedEOF) {
		offset = len(in)
	}

	line, col := pos.Line, pos.Column
	for i := 0; i < offset; {
		r, width := utf8.DecodeRune(in[i:offset])
		if width == 0 {
			break
		}
		if r == '\n' {
			line++
			col = 0
		} else {
			col++
		}
		i += width
	}
	return Error{
		err:    fmt.Errorf("%w: %w", ErrSyntax, err),
		Line:   line,
		Column: col,
	}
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
