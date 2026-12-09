package dql

import (
	"errors"
	"slices"
	"strconv"
)

// parser errors
var (
	ErrSyntax = errors.New("syntax error")
)

// Parse the input program.
func Parse(in string) (Program, error) {
	l := newlexer(in)

	prog := Program{}

	for {
		tok, err := l.Peek()
		if err != nil {
			return Program{}, err
		}

		switch tok.Type {
		default:
			return Program{}, errUnexpectedToken(tok, "Keyword(AS)|Keyword(SEARCH)|Keyword(RETURN)")
		case eofToken:
			return prog, nil
		case keywordToken:
			switch tok.Value {
			case "AS", "SEARCH", "PAGINATE":
				stmt, err := parseStmt(l)
				if err != nil {
					return Program{}, err
				}
				prog.Stmts = append(prog.Stmts, stmt)
			case "RETURN":
				l.Eat(1)
				ret, err := parseReturn(l)
				if err != nil {
					return Program{}, err
				}
				prog.Return = ret
			default:
				return Program{}, errUnexpectedToken(tok, "Keyword(AS)|Keyword(SEARCH)|Keyword(RETURN)")
			}
		}
	}
}

func parseStmt(l *lexer) (Stmt, error) {
	stmt := Stmt{}
	tok, err := l.Next()
	if err != nil {
		return Stmt{}, err
	}
	if tok.Value == "AS" {
		nametok, err := l.Next()
		if err != nil {
			return Stmt{}, err
		}
		if nametok.Type != identToken {
			return Stmt{}, errUnexpectedToken(tok, "IDENT(varName)")
		}
		stmt.Name = nametok.Value
		tok, err = l.Next()
		if err != nil {
			return Stmt{}, err
		}
		if tok.Type != keywordToken {
			return Stmt{}, errUnexpectedToken(tok, `SEARCH | PAGINATE`)
		}
	}
	switch tok.Value {
	default:
		return Stmt{}, errUnexpectedToken(tok, "SEARCH | PAGINATE")
	case "SEARCH":
		stmt.Op = SEARCH
	case "PAGINATE":
		stmt.Op = PAGINATE
	}
	tok, err = l.Next()
	if err != nil {
		return Stmt{}, err
	}
	if tok.Type != identToken {
		return Stmt{}, errUnexpectedToken(tok, "IDENT(entityName)")
	}
	stmt.Entity = tok.Value

	tok, err = l.Peek()
	if err != nil {
		return Stmt{}, err
	}

	if tok.Type == semicolonToken {
		l.Eat(1)
		return stmt, nil
	}

	if tok.Type != keywordToken {
		stmt.Fields, err = parseExprList(l)
		if err != nil {
			return Stmt{}, err
		}
	}

	tok, err = l.Peek()
	if err != nil {
		return Stmt{}, err
	}
	if tok.Type == semicolonToken {
		l.Eat(1)
		return stmt, nil
	}

	if tok.Type == keywordToken {
		switch tok.Value {
		default:
			return Stmt{}, errUnexpectedToken(tok, "WHERE | ORDER BY | LIMIT | AGGS | PAGINATE | CONTEXT;")
		case "WHERE", "AGGS", "LIMIT", "ORDER", "PAGINATE", "CONTEXT":
		}

		if tok.Value == "WHERE" {
			l.Eat(1)
			stmt.Where, err = parseWhere(l)
			if err != nil {
				return Stmt{}, err
			}
			tok, err = l.Peek()
			if err != nil {
				return Stmt{}, err
			}
		}
		if tok.Value == "LIMIT" {
			l.Eat(1)
			tok, err = l.Next()
			if err != nil {
				return Stmt{}, err
			}
			if tok.Type != numberToken {
				return Stmt{}, errUnexpectedToken(tok, `NUMBER`)
			}
			limit, err := strconv.Atoi(tok.Value)
			if err != nil {
				return Stmt{}, err
			}
			stmt.Limit = &limit
			tok, err = l.Peek()
			if err != nil {
				return Stmt{}, err
			}
		}
		if tok.Value == "ORDER" {
			l.Eat(1)
			tok, err = l.Next()
			if err != nil {
				return Stmt{}, err
			}
			if tok.Type != keywordToken || tok.Value != "BY" {
				return Stmt{}, errUnexpectedToken(tok, `BY`)
			}
			vals := make([]OrderBy, 0, 1)
			for {
				field, err := parseStaticPath(l)
				if err != nil {
					return Stmt{}, err
				}
				orderBy := OrderBy{Field: field}
				tok, err = l.Peek()
				if err != nil {
					return Stmt{}, err
				}
				if tok.Type == keywordToken && (tok.Value == "ASC" || tok.Value == "DESC") {
					if tok.Value == "DESC" {
						orderBy.Sort = DESC
					} else {
						orderBy.Sort = ASC
					}
					l.Eat(1)
					tok, err = l.Peek()
					if err != nil {
						return Stmt{}, err
					}
				}
				vals = append(vals, orderBy)
				if tok.Type != commaToken {
					break
				}
				l.Eat(1)
			}
			stmt.OrderBy = vals
		}
		if tok.Value == "PAGINATE" {
			l.Eat(1)
			stmt.Paginate = true
			tok, err = l.Peek()
			if err != nil {
				return Stmt{}, err
			}
		}
		if tok.Value == "CONTEXT" {
			l.Eat(1)
			tok, err := l.Peek()
			if err != nil {
				return Stmt{}, err
			}
			if tok.Type != lbraceToken {
				return Stmt{}, errUnexpectedToken(tok, `{`)
			}
			obj, err := parseObjectExpr(l)
			if err != nil {
				return Stmt{}, err
			}
			stmt.Context = &obj
		}
		if tok.Value == "AGGS" {
			l.Eat(1)
			stmt.Aggs, err = parseAggs(l)
			if err != nil {
				return Stmt{}, err
			}
			tok, err = l.Peek()
			if err != nil {
				return Stmt{}, err
			}
		}
	}

	// TODO(i4k): rest

	tok, err = l.Next()
	if err != nil {
		return Stmt{}, err
	}
	if tok.Type != semicolonToken {
		return Stmt{}, errUnexpectedToken(tok, ";")
	}
	return stmt, nil
}

func parseReturn(l *lexer) (ret Return, err error) {
	tok, err := l.Peek()
	if err != nil {
		return Return{}, err
	}
	if tok.Type == identToken && tok.Value == "format" {
		next, err := l.PeekNext()
		if err != nil {
			return Return{}, err
		}
		if next.Type == equalToken {
			l.Eat(2)
			next, err = l.Next()
			if err != nil {
				return Return{}, err
			}
			if next.Type != identToken {
				return Return{}, errUnexpectedToken(tok, `IDENT(actual_format)`)
			}
			ret.Format = next.Value
		}
	}
	expr, err := parseExpr(l)
	if err != nil {
		return Return{}, err
	}
	next, err := l.Next()
	if err != nil {
		return Return{}, err
	}
	if next.Type != semicolonToken {
		return Return{}, errUnexpectedToken(tok, `;`)
	}
	ret.Expr = expr
	return ret, nil
}

func parseExprList(l *lexer) (exprs []Expr, err error) {
	expr, err := parseExpr(l)
	if err != nil {
		return nil, err
	}
	next, err := l.Peek()
	if err != nil {
		return nil, err
	}
	exprs = append(exprs, expr)
	for next.Type == commaToken {
		l.Eat(1)
		expr, err = parseExpr(l)
		if err != nil {
			return nil, err
		}
		exprs = append(exprs, expr)
		next, err = l.Peek()
		if err != nil {
			return nil, err
		}
	}
	return exprs, nil
}

func parseExpr(l *lexer) (expr Expr, err error) {
	tok, err := l.Peek()
	if err != nil {
		return nil, err
	}
	errExpr := errUnexpectedToken(tok, "IDENT(expr)|NUMBER|STRING|IDENT(true)|IDENT(false)|{|[")
	switch tok.Type {
	default:
		return nil, errExpr
	case numberToken:
		expr, err = parseNumberExpr(l)
	case stringToken:
		expr, err = parseStringExpr(l)
	case lbraceToken:
		expr, err = parseObjectExpr(l)
	case lbrackToken:
		expr, err = parseListExpr(l)
	case identToken:
		switch tok.Value {
		case "true", "false":
			expr, err = parseBoolExpr(l)
		default:
			var next tokval
			next, err = l.PeekNext()
			if err != nil {
				return nil, err
			}
			if next.Type == lparenToken {
				expr, err = parseFncallExpr(l)
			} else {
				l.Eat(1)
				// TODO(i4k): handle path traversals, indexing, etc
				expr = NewVarExpr(tok.Value)
			}
		}
	}
	if err != nil {
		return nil, err
	}

	// we have to check if the expr is succeeded by DOT because if so it's a PathExpr.
	next, err := l.Peek()
	if err != nil {
		return nil, err
	}
	if next.Type != dotToken {
		return expr, nil
	}

	// PathExpr
	return parsePathExpr(l, expr)
}

func parseFncallExpr(l *lexer) (fn FncallExpr, err error) {
	nametok, err := l.Next()
	if err != nil {
		return FncallExpr{}, err
	}
	fn.Name = nametok.Value
	l.Eat(1) // skip `(`
	fn.Args, err = parseExprList(l)
	if err != nil {
		return FncallExpr{}, err
	}
	next, err := l.Next()
	if err != nil {
		return FncallExpr{}, err
	}
	if next.Type != rparenToken {
		return FncallExpr{}, errUnexpectedToken(next, `")"`)
	}
	return fn, nil
}

func parsePathExpr(l *lexer, base Expr) (path PathExpr, err error) {
	path.Base = base

	for {
		next, err := l.Peek()
		if err != nil {
			return PathExpr{}, err
		}
		// in the first iteration it's always DOT
		if next.Type != dotToken {
			break
		}
		l.Eat(1)
		next, err = l.Peek()
		if err != nil {
			return PathExpr{}, err
		}
		switch next.Type {
		default:
			return PathExpr{}, errUnexpectedToken(next, "IDENT(field) | STRING(field) | `[`")
		case identToken, keywordToken, stringToken:
			field, err := parsePathStep(l)
			if err != nil {
				return PathExpr{}, err
			}
			path.Steps = append(path.Steps, NewFieldStep(field))
		case lbrackToken:
			l.Eat(1)
			expr, err := parseExpr(l)
			if err != nil {
				return PathExpr{}, err
			}
			path.Steps = append(path.Steps, NewIndexStep(expr))
			next, err := l.Next()
			if err != nil {
				return PathExpr{}, err
			}
			if next.Type != rbrackToken {
				return PathExpr{}, errUnexpectedToken(next, "`]`")
			}
		}
	}
	return path, nil
}

func parseNumberExpr(l *lexer) (NumberExpr, error) {
	tok, err := l.Next()
	if err != nil {
		return NumberExpr{}, err
	}
	// TODO(i4k): parse number as float64
	val, err := strconv.Atoi(tok.Value)
	if err != nil {
		return NumberExpr{}, err
	}
	return NewNumberExpr(float64(val)), nil
}

func parseInt(l *lexer) (int, error) {
	tok, err := l.Next()
	if err != nil {
		return 0, err
	}
	val, err := strconv.Atoi(tok.Value)
	if err != nil {
		return 0, err
	}
	return val, nil
}

func parseStringExpr(l *lexer) (StringExpr, error) {
	tok, err := l.Next()
	if err != nil {
		return StringExpr{}, err
	}
	return NewStringExpr(tok.Value), nil
}

func parseBoolExpr(l *lexer) (BoolExpr, error) {
	tok, err := l.Next()
	if err != nil {
		return BoolExpr{}, err
	}
	if tok.Type != identToken {
		panic("sanity check")
	}
	switch tok.Value {
	case "true":
		return NewBoolExpr(true), nil
	case "false":
		return NewBoolExpr(false), nil
	default:
		return BoolExpr{}, errUnexpectedToken(tok, `IDENT(true)|IDENT(false)`)
	}
}

func parseStaticPath(l *lexer) (StaticPath, error) {
	tok, err := l.Next()
	if err != nil {
		return nil, err
	}
	if !isPathIdent(tok) {
		return nil, errUnexpectedToken(tok, `IDENT`)
	}
	path := StaticPath{tok.Value}
	for {
		tok, err = l.Peek()
		if err != nil {
			return nil, err
		}
		if tok.Type != dotToken {
			break
		}
		l.Eat(1)
		step, err := parsePathStep(l)
		if err != nil {
			return nil, err
		}
		path = append(path, step)
	}
	return path, nil
}

func parsePathString(s string) (StaticPath, error) {
	l := newlexer(s)
	path, err := parseStaticPath(l)
	if err != nil {
		return nil, err
	}
	tok, err := l.Next()
	if err != nil {
		return nil, err
	}
	if tok.Type != eofToken {
		return nil, errUnexpectedToken(tok, `EOF`)
	}
	return path, nil
}

func parsePathStep(l *lexer) (string, error) {
	tok, err := l.Next()
	if err != nil {
		return "", err
	}
	switch tok.Type {
	case identToken, keywordToken:
		return tok.Value, nil
	case stringToken:
		if tok.Value == "" {
			return "", errUnexpectedToken(tok, `non-empty STRING(path)`)
		}
		return tok.Value, nil
	default:
		return "", errUnexpectedToken(tok, `IDENT | STRING(path)`)
	}
}

func isPathIdent(tok tokval) bool {
	return tok.Type == identToken || tok.Type == keywordToken
}

func parseListExpr(l *lexer) (ListExpr, error) {
	l.Eat(1) // [
	vals := make([]Expr, 0, 10)
	next, err := l.Peek()
	if err != nil {
		return ListExpr{}, err
	}
	if next.Type == rbrackToken {
		l.Eat(1)
		return NewListExpr([]Expr{}), nil
	}
	for {
		expr, err := parseExpr(l)
		if err != nil {
			return ListExpr{}, err
		}
		vals = append(vals, expr)
		tok, err := l.Peek()
		if err != nil {
			return ListExpr{}, err
		}
		if tok.Type != commaToken {
			break
		}
		l.Eat(1)
	}
	next, err = l.Next()
	if err != nil {
		return ListExpr{}, err
	}
	if next.Type != rbrackToken {
		return ListExpr{}, errUnexpectedToken(next, `]`)
	}
	return NewListExpr(vals), nil
}

func parseObjectExpr(l *lexer) (ObjectExpr, error) {
	l.Eat(1) // {
	keyvals := map[string]Expr{}
	next, err := l.Peek()
	if err != nil {
		return ObjectExpr{}, err
	}
	if next.Type == rbraceToken {
		l.Eat(1)
		return NewObjectExpr(keyvals), nil
	}
	for {
		next, err := l.Next()
		if err != nil {
			return ObjectExpr{}, err
		}
		var key string
		switch next.Type {
		default:
			return ObjectExpr{}, errUnexpectedToken(next, `STRING | IDENT | }`)
		case stringToken, identToken:
			key = next.Value
		}
		next, err = l.Next()
		if err != nil {
			return ObjectExpr{}, err
		}
		if next.Type != colonToken {
			return ObjectExpr{}, errUnexpectedToken(next, `:`)
		}
		expr, err := parseExpr(l)
		if err != nil {
			return ObjectExpr{}, err
		}
		keyvals[key] = expr
		next, err = l.Peek()
		if err != nil {
			return ObjectExpr{}, err
		}
		if next.Type != commaToken {
			break
		}
		l.Eat(1)
	}
	next, err = l.Next()
	if err != nil {
		return ObjectExpr{}, err
	}
	if next.Type != rbraceToken {
		return ObjectExpr{}, errUnexpectedToken(next, `}`)
	}
	return NewObjectExpr(keyvals), nil
}

func parseWhere(l *lexer) (where *QueryExpr, err error) {
	tok, err := l.Peek()
	if err != nil {
		return nil, err
	}
	if tok.Type == lbraceToken {
		return parseLegacyQuery(l)
	}
	if !isPathIdent(tok) {
		return nil, errUnexpectedToken(tok, "IDENT | {")
	}
	left, err := parsePredicate(l)
	if err != nil {
		return nil, err
	}
	next, err := l.Peek()
	if err != nil {
		return nil, err
	}
	if next.Type != keywordToken || (next.Value != "AND" && next.Value != "OR") {
		return left, nil
	}
	l.Eat(1)
	right, err := parsePredicate(l)
	if err != nil {
		return nil, err
	}
	var logicalop QueryType
	if next.Value == "AND" {
		logicalop = AND
	} else {
		logicalop = OR
	}
	return &QueryExpr{
		Type:     logicalop,
		Children: []*QueryExpr{left, right},
	}, nil
}

func parsePredicate(l *lexer) (*QueryExpr, error) {
	lhs, err := parseStaticPath(l)
	if err != nil {
		return nil, err
	}
	op, err := l.Next()
	if err != nil {
		return nil, err
	}
	if op.Type != equalToken {
		return nil, errUnexpectedToken(op, `"="`)
	}
	predicate := Eq
	valexpr, err := parseExpr(l)
	if err != nil {
		return nil, err
	}
	return &QueryExpr{
		LHS: lhs,
		RHS: valexpr,
		OP:  predicate,
	}, nil
}

func anyof(typ toktype, targets ...toktype) bool {
	return slices.Contains(targets, typ)
}

func errUnexpectedToken(tok tokval, expected string) error {
	return tokerr(tok, "%w: unexpected %s (expected %s)", ErrSyntax, tok, expected)
}
