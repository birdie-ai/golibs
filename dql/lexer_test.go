package dql

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestLexer(t *testing.T) {
	t.Parallel()

	type testcase struct {
		name string
		in   string
		out  tokvals
		err  error
		// errLine and errCol are the position the error reports.
		errLine, errCol int
	}

	for _, tc := range []testcase{
		{
			name: "empty",
			out:  tokvals{token(eofToken, "", 0, 0, 1)},
		},
		{
			name: "basic SEARCH stmt",
			in:   `SEARCH feedbacks id WHERE id=1;`,
			out: tokvals{
				token(keywordToken, "SEARCH", 0, 0, 1),
				token(identToken, "feedbacks", 7, 0, 8),
				token(identToken, "id", 17, 0, 18),
				token(keywordToken, "WHERE", 20, 0, 21),
				token(identToken, "id", 26, 0, 27),
				token(equalToken, "=", 28, 0, 29),
				token(numberToken, "1", 29, 0, 30),
				token(semicolonToken, ";", 30, 0, 31),
				token(eofToken, "", 31, 0, 32),
			},
		},
		{
			name: "advanced statement",
			in: `
				AS s1
					SEARCH orders
						   id, labels, custom_fields.abc.xyz
					WHERE {
						"$and": [
							{"text": "something"},
							{"$or": [{"posted_at": {"$gte": "2026-01-01"}}, {"custom_fields.abc": "abc"}]}
						]
					}
					ORDER BY posted_at ASC
					LIMIT 10000
					AGGS {
						filtered: filter({"custom_fields.xyz": "test"}) {
							value: count(labels)
						}
					}
					PAGINATE;
			`,
			out: tokvals{
				token(keywordToken, "AS", 5, 1, 4),
				token(identToken, "s1", 8, 1, 7),
				token(keywordToken, "SEARCH", 16, 2, 5),
				token(identToken, "orders", 23, 2, 12),
				token(identToken, "id", 39, 3, 9),
				token(commaToken, ",", 41, 3, 11),
				token(identToken, "labels", 43, 3, 13),
				token(commaToken, ",", 49, 3, 19),
				token(identToken, "custom_fields", 51, 3, 21),
				token(dotToken, ".", 64, 3, 34),
				token(identToken, "abc", 65, 3, 35),
				token(dotToken, ".", 68, 3, 38),
				token(identToken, "xyz", 69, 3, 39),
				token(keywordToken, "WHERE", 78, 4, 5),
				token(lbraceToken, "{", 84, 4, 11),
				token(stringToken, "$and", 92, 5, 6),
				token(colonToken, ":", 98, 5, 12),
				token(lbrackToken, "[", 100, 5, 14),
				token(lbraceToken, "{", 109, 6, 7),
				token(stringToken, "text", 110, 6, 8),
				token(colonToken, ":", 116, 6, 14),
				token(stringToken, "something", 118, 6, 16),
				token(rbraceToken, "}", 129, 6, 27),
				token(commaToken, ",", 130, 6, 28),
				token(lbraceToken, "{", 139, 7, 7),
				token(stringToken, "$or", 140, 7, 8),
				token(colonToken, ":", 145, 7, 13),
				token(lbrackToken, "[", 147, 7, 15),
				token(lbraceToken, "{", 148, 7, 16),
				token(stringToken, "posted_at", 149, 7, 17),
				token(colonToken, ":", 160, 7, 28),
				token(lbraceToken, "{", 162, 7, 30),
				token(stringToken, "$gte", 163, 7, 31),
				token(colonToken, ":", 169, 7, 37),
				token(stringToken, "2026-01-01", 171, 7, 39),
				token(rbraceToken, "}", 183, 7, 51),
				token(rbraceToken, "}", 184, 7, 52),
				token(commaToken, ",", 185, 7, 53),
				token(lbraceToken, "{", 187, 7, 55),
				token(stringToken, "custom_fields.abc", 188, 7, 56),
				token(colonToken, ":", 207, 7, 75),
				token(stringToken, "abc", 209, 7, 77),
				token(rbraceToken, "}", 214, 7, 82),
				token(rbrackToken, "]", 215, 7, 83),
				token(rbraceToken, "}", 216, 7, 84),
				token(rbrackToken, "]", 224, 8, 6),
				token(rbraceToken, "}", 231, 9, 5),
				token(keywordToken, "ORDER", 238, 10, 5),
				token(keywordToken, "BY", 244, 10, 11),
				token(identToken, "posted_at", 247, 10, 14),
				token(keywordToken, "ASC", 257, 10, 24),
				token(keywordToken, "LIMIT", 266, 11, 5),
				token(numberToken, "10000", 272, 11, 11),
				token(keywordToken, "AGGS", 283, 12, 5),
				token(lbraceToken, "{", 288, 12, 10),
				token(identToken, "filtered", 296, 13, 6),
				token(colonToken, ":", 304, 13, 14),
				token(identToken, "filter", 306, 13, 16),
				token(lparenToken, "(", 312, 13, 22),
				token(lbraceToken, "{", 313, 13, 23),
				token(stringToken, "custom_fields.xyz", 314, 13, 24),
				token(colonToken, ":", 333, 13, 43),
				token(stringToken, "test", 335, 13, 45),
				token(rbraceToken, "}", 341, 13, 51),
				token(rparenToken, ")", 342, 13, 52),
				token(lbraceToken, "{", 344, 13, 54),
				token(identToken, "value", 353, 14, 7),
				token(colonToken, ":", 358, 14, 12),
				token(identToken, "count", 360, 14, 14),
				token(lparenToken, "(", 365, 14, 19),
				token(identToken, "labels", 366, 14, 20),
				token(rparenToken, ")", 372, 14, 26),
				token(rbraceToken, "}", 380, 15, 6),
				token(rbraceToken, "}", 387, 16, 5),
				token(keywordToken, "PAGINATE", 394, 17, 5),
				token(semicolonToken, ";", 402, 17, 13),
				token(eofToken, "", 407, 18, 3),
			},
		},
		{
			name: "ident with BCP 47 language tag",
			in:   `content.pt-BR`,
			out: tokvals{
				token(identToken, "content", 0, 0, 1),
				token(dotToken, ".", 7, 0, 8),
				token(identToken, "pt-BR", 8, 0, 9),
				token(eofToken, "", 13, 0, 14),
			},
		},
		{
			name: "dashed idents",
			in:   `SEARCH some-dashed-entity a--b_c LIMIT 100`,
			out: tokvals{
				token(keywordToken, "SEARCH", 0, 0, 1),
				token(identToken, "some-dashed-entity", 7, 0, 8),
				token(identToken, "a--b_c", 26, 0, 27),
				token(keywordToken, "LIMIT", 33, 0, 34),
				token(numberToken, "100", 39, 0, 40),
				token(eofToken, "", 42, 0, 43),
			},
		},
		{
			name: "string with JSON escapes",
			in:   `"\" \\ \/ \b \f \n \r \t \u003c\u00e9"`,
			out: tokvals{
				token(stringToken, "\" \\ / \b \f \n \r \t <\u00e9", 0, 0, 1),
				token(eofToken, "", 38, 0, 39),
			},
		},
		{
			name: "string with surrogate pair and lone surrogate",
			in:   `"\ud83d\ude00 \ud83d"`,
			out: tokvals{
				token(stringToken, "\U0001F600 \uFFFD", 0, 0, 1),
				token(eofToken, "", 21, 0, 22),
			},
		},
		{
			name: "lone surrogate keeps the following escape",
			in:   "\"\\udc00\\u0041\\ud83d\\u0042\"",
			out: tokvals{
				token(stringToken, "�A�B", 0, 0, 1),
				token(eofToken, "", 26, 0, 27),
			},
		},
		{
			name:    "dash must precede a letter or digit",
			in:      `content.pt-`,
			err:     errUnexpectedChar,
			errLine: 0,
			errCol:  11,
		},
		{
			name: "ident with repeated dash",
			in:   `content.a--b`,
			out: tokvals{
				token(identToken, "content", 0, 0, 1),
				token(dotToken, ".", 7, 0, 8),
				token(identToken, "a--b", 8, 0, 9),
				token(eofToken, "", 12, 0, 13),
			},
		},
		{
			name: "ident with dash outside a path step",
			in:   `LIMIT-1`,
			out: tokvals{
				token(identToken, "LIMIT-1", 0, 0, 1),
				token(eofToken, "", 7, 0, 8),
			},
		},
		{
			name:    "unexpected character",
			in:      `id & 1`,
			err:     errUnexpectedChar,
			errLine: 0,
			errCol:  4,
		},
		{
			name:    "unfinished string",
			in:      `"abc`,
			err:     ErrSyntax,
			errLine: 0,
			errCol:  5,
		},
		{
			name:    "unfinished escape",
			in:      `"abc\`,
			err:     ErrSyntax,
			errLine: 0,
			errCol:  6,
		},
		{
			name:    "unknown escape",
			in:      `"\x"`,
			err:     ErrSyntax,
			errLine: 0,
			errCol:  3,
		},
		{
			name:    "invalid unicode escape",
			in:      `"\u12g4"`,
			err:     ErrSyntax,
			errLine: 0,
			errCol:  6,
		},
		{
			name:    "short unicode escape",
			in:      `"\u12`,
			err:     ErrSyntax,
			errLine: 0,
			errCol:  6,
		},
		{
			name:    "escaped newline",
			in:      "\"\\\n\"",
			err:     ErrSyntax,
			errLine: 0,
			errCol:  3,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newlexer(tc.in)
			var got tokvals
			var errs []error
			for {
				tok, err := l.Next()
				errs = append(errs, err)
				got = append(got, tok)
				if err != nil || tok.Type == eofToken {
					break
				}
			}
			if goterr := errors.Join(errs...); !errors.Is(goterr, tc.err) {
				t.Fatalf("unexpected err[%v], want[%v]", goterr, tc.err)
			}
			if tc.err != nil {
				var lexErr Error
				if !errors.As(errors.Join(errs...), &lexErr) {
					t.Fatalf("err[%v] is not an Error", errors.Join(errs...))
				}
				if lexErr.Line != tc.errLine || lexErr.Column != tc.errCol {
					t.Fatalf("err at %d:%d, want %d:%d", lexErr.Line, lexErr.Column, tc.errLine, tc.errCol)
				}
				return
			}
			if diff := cmp.Diff(got, tc.out); diff != "" {
				t.Fatal(diff)
			}
		})
	}
}

func token(t toktype, val string, pos, line, col int) tokval {
	return tokval{
		Type:  t,
		Value: val,
		Pos: Pos{
			Byte:   pos,
			Line:   line,
			Column: col,
		},
	}
}
