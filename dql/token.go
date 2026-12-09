package dql

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type (
	toktype int
	tokval  struct {
		Type  toktype
		Value string
		Pos   Pos
	}

	// Pos is the position in the input.
	Pos struct {
		Byte   int
		Line   int
		Column int
	}
	tokvals []tokval
)

const (
	eofToken toktype = -1
	invalid  toktype = iota
	identToken
	keywordToken
	stringToken
	numberToken
	lparenToken    // (
	rparenToken    // )
	lbrackToken    // [
	rbrackToken    // ]
	lbraceToken    // {
	rbraceToken    // }
	dotToken       // .
	colonToken     // :
	commaToken     // ,
	semicolonToken // ;
	equalToken     // =

	// TODO(i4k): add comment tokens
)

var keywords = map[string]struct{}{
	"AS":       {},
	"SEARCH":   {},
	"PAGINATE": {},
	"RETURN":   {},
	"WHERE":    {},
	"ORDER":    {},
	"BY":       {},
	"LIMIT":    {},
	"ASC":      {},
	"DESC":     {},
	"AGGS":     {},
	"CONTEXT":  {},
	"AND":      {},
	"OR":       {},
}

func isIdent(s string) bool {
	data := []byte(s)
	r, size := utf8.DecodeRune(data)
	if r == utf8.RuneError || size == 0 || !unicode.IsLetter(r) {
		return false
	}

	data = data[size:]
	dashtrailer := false
	for len(data) > 0 {
		r, size = utf8.DecodeRune(data)
		if r == utf8.RuneError || size == 0 {
			return false
		}
		if r != '_' && r != '-' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
		dashtrailer = r == '-'
		data = data[size:]
	}
	return !dashtrailer
}

func isPath(path []string) bool {
	if len(path) == 0 || !isIdent(path[0]) {
		return false
	}
	for _, step := range path[1:] {
		if step == "" {
			return false
		}
	}
	return true
}

func pathComponentString(s string) string {
	if isIdent(s) {
		return s
	}
	data, _ := json.Marshal(s)
	return string(data)
}

func pathString(path []string) string {
	if len(path) == 0 {
		return ""
	}
	var str strings.Builder
	str.WriteString(path[0])
	for _, step := range path[1:] {
		str.WriteByte('.')
		str.WriteString(pathComponentString(step))
	}
	return str.String()
}

func (t tokval) String() string {
	switch t.Type {
	case identToken, keywordToken, stringToken, numberToken:
		return fmt.Sprintf(`%s(%s)`, t.Type.String(), t.Value)
	default:
		return t.Type.String()
	}
}

func (tt toktype) String() string {
	switch tt {
	case eofToken:
		return "EOF"
	case identToken:
		return "Ident"
	case keywordToken:
		return "Keyword"
	case numberToken:
		return "Number"
	case lparenToken:
		return "LParen"
	case rparenToken:
		return "RParen"
	case lbrackToken:
		return "LBracket"
	case rbrackToken:
		return "RBracket"
	case lbraceToken:
		return "LBrace"
	case rbraceToken:
		return "RBrace"
	case dotToken:
		return "."
	case colonToken:
		return ":"
	case commaToken:
		return ","
	case semicolonToken:
		return ";"
	case equalToken:
		return "="
	case stringToken:
		return "String"
	default:
		panic("unreachable")
	}
}

func tokerr(t tokval, format string, args ...any) error {
	return Error{
		err:    fmt.Errorf(format, args...),
		Line:   t.Pos.Line,
		Column: t.Pos.Column,
	}
}
