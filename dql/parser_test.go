package dql_test

import (
	"errors"
	"testing"

	"github.com/birdie-ai/golibs/dql"
	"github.com/google/go-cmp/cmp"
)

func TestParser(t *testing.T) {
	type testcase struct {
		name string
		in   string
		out  dql.Program
		err  error
	}

	for _, tc := range []testcase{
		{
			name: "minimal stmt",
			in:   `SEARCH feedbacks;`, // valid stmt
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "feedbacks",
					},
				},
			},
		},
		{
			name: "minimal stmt with LIMIT",
			in:   `SEARCH feedbacks LIMIT 10;`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "feedbacks",
						Limit:  ptr(10),
					},
				},
			},
		},
		{
			name: "multiple stmts",
			in:   `SEARCH feedbacks; SEARCH orders;`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "feedbacks",
					},
					{
						Op:     dql.SEARCH,
						Entity: "orders",
					},
				},
			},
		},
		{
			name: "stmt with columns",
			in:   `SEARCH feedbacks id, UPPER(text);`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "feedbacks",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
							dql.NewFncallExpr("UPPER", dql.NewVarExpr("text")),
						},
					},
				},
			},
		},
		// TODO(i4k): test columns with literals
		{
			name: "stmt with simple WHERE clause",
			in:   `SEARCH feedbacks id, UPPER(text) WHERE id=1 AND text="value";`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "feedbacks",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
							dql.NewFncallExpr("UPPER", dql.NewVarExpr("text")),
						},
						Where: &dql.QueryExpr{
							Type: dql.AND,
							Children: []*dql.QueryExpr{
								{
									LHS: dql.Path("id"),
									RHS: dql.NewNumberExpr(1),
									OP:  dql.Eq,
								},
								{
									LHS: dql.Path("text"),
									RHS: dql.NewStringExpr("value"),
									OP:  dql.Eq,
								},
							},
						},
					},
				},
			},
		},
		{
			name: "WHERE clause with LIMIT",
			in:   `SEARCH feedbacks id WHERE id=1 AND text="value" LIMIT 10;`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "feedbacks",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
						},
						Where: &dql.QueryExpr{
							Type: dql.AND,
							Children: []*dql.QueryExpr{
								{
									LHS: dql.Path("id"),
									RHS: dql.NewNumberExpr(1),
									OP:  dql.Eq,
								},
								{
									LHS: dql.Path("text"),
									RHS: dql.NewStringExpr("value"),
									OP:  dql.Eq,
								},
							},
						},
						Limit: ptr(10),
					},
				},
			},
		},
		{
			name: "stmt with single WHERE predicate must avoid logical predicate",
			in: `SEARCH feedbacks
					id
				 WHERE id="abc"
				 LIMIT 10;`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "feedbacks",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
						},
						Where: &dql.QueryExpr{
							LHS: dql.Path("id"),
							RHS: dql.NewStringExpr("abc"),
							OP:  dql.Eq,
						},
						Limit: ptr(10),
					},
				},
			},
		},
		{
			name: "stmt dot-traversal paths",
			in:   `SEARCH orders id, feedbacks.id, feedbacks.text WHERE feedbacks.text="value";`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "orders",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
							dql.NewPathExpr(dql.NewVarExpr("feedbacks"), dql.NewFieldStep("id")),
							dql.NewPathExpr(dql.NewVarExpr("feedbacks"), dql.NewFieldStep("text")),
						},
						Where: &dql.QueryExpr{
							LHS: dql.Path("feedbacks", "text"),
							RHS: dql.NewStringExpr("value"),
							OP:  dql.Eq,
						},
					},
				},
			},
		},
		{
			name: "stmt with legacy query",
			in: `SEARCH orders id WHERE {
				"$and": [
					{"feedbacks.text": "value"},
					{"other": 1}
				]
			};`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "orders",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
						},
						Where: &dql.QueryExpr{
							Type: dql.AND,
							Children: []*dql.QueryExpr{
								{
									LHS: dql.Path("feedbacks", "text"),
									RHS: dql.NewStringExpr("value"),
									OP:  dql.Eq,
								},
								{
									LHS: dql.Path("other"),
									RHS: dql.NewNumberExpr(1),
									OP:  dql.Eq,
								},
							},
						},
					},
				},
			},
		},
		{
			name: "native WHERE with space in unquoted path step",
			in:   `SEARCH orders WHERE custom_fields.my field = 1;`,
			err:  dql.ErrSyntax,
		},
		{
			name: "projection with space in unquoted path step",
			in:   `SEARCH orders custom_fields.my field;`,
			err:  dql.ErrSyntax,
		},
		{
			name: "legacy WHERE with literal quotes in field name",
			in:   `SEARCH orders WHERE {"$and":[{"custom_fields.\"my field\"":1}]};`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "orders",
						Where: &dql.QueryExpr{
							Type: dql.AND,
							Children: []*dql.QueryExpr{
								{
									LHS: dql.Path("custom_fields", `"my field"`),
									OP:  dql.Eq,
									RHS: dql.NewNumberExpr(1),
								},
							},
						},
					},
				},
			},
		},
		{
			name: "stmt with single $and using object",
			in:   `SEARCH feedbacks id WHERE {"$and": {"id": 1}};`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "feedbacks",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
						},
						Where: &dql.QueryExpr{
							Type: dql.AND,
							Children: []*dql.QueryExpr{
								{
									LHS: dql.Path("id"),
									RHS: dql.NewNumberExpr(1),
									OP:  dql.Eq,
								},
							},
						},
					},
				},
			},
		},
		{
			name: "exists query",
			in: `SEARCH orders id WHERE {
				"$and": [
					{"$exists": "some.field"},
					{"other": 1},
					{
						"$or": [
							{"other": 1},
							{"$exists": "some.thing"}
						]
					}
				]
			};`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "orders",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
						},
						Where: &dql.QueryExpr{
							Type: dql.AND,
							Children: []*dql.QueryExpr{
								{
									LHS: dql.Path("some", "field"),
									OP:  dql.Exists,
								},
								{
									LHS: dql.Path("other"),
									RHS: dql.NewNumberExpr(1),
									OP:  dql.Eq,
								},
								{
									Type: dql.OR,
									Children: []*dql.QueryExpr{
										{
											LHS: dql.Path("other"),
											RHS: dql.NewNumberExpr(1),
											OP:  dql.Eq,
										},
										{
											LHS: dql.Path("some", "thing"),
											OP:  dql.Exists,
										},
									},
								},
							},
						},
					},
				},
			},
		},
		{

			name: "$missing query",
			in: `SEARCH orders id WHERE {
				"$and": [
					{"$missing": "some.field"},
					{"other": 1},
					{
						"$or": [
							{"other": 1},
							{"$missing": "some.thing"}
						]
					}
				]
			};`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "orders",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
						},
						Where: &dql.QueryExpr{
							Type: dql.AND,
							Children: []*dql.QueryExpr{
								{
									LHS: dql.Path("some", "field"),
									OP:  dql.Missing,
								},
								{
									LHS: dql.Path("other"),
									RHS: dql.NewNumberExpr(1),
									OP:  dql.Eq,
								},
								{
									Type: dql.OR,
									Children: []*dql.QueryExpr{
										{
											LHS: dql.Path("other"),
											RHS: dql.NewNumberExpr(1),
											OP:  dql.Eq,
										},
										{
											LHS: dql.Path("some", "thing"),
											OP:  dql.Missing,
										},
									},
								},
							},
						},
					},
				},
			},
		},
		{
			name: "stmt with advanced legacy query",
			in: `SEARCH orders id WHERE {
				"$or": [
					{"feedbacks.text": "value"},
					{"$and": [
						{"custom_fields.abc": "test"},
						{"test": 1}
					]}
				]
			};`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "orders",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
						},
						Where: &dql.QueryExpr{
							Type: dql.OR,
							Children: []*dql.QueryExpr{
								{
									LHS: dql.Path("feedbacks", "text"),
									RHS: dql.NewStringExpr("value"),
									OP:  dql.Eq,
								},
								{
									Type: dql.AND,
									Children: []*dql.QueryExpr{
										{
											LHS: dql.Path("custom_fields", "abc"),
											RHS: dql.NewStringExpr("test"),
											OP:  dql.Eq,
										},
										{
											LHS: dql.Path("test"),
											RHS: dql.NewNumberExpr(1),
											OP:  dql.Eq,
										},
									},
								},
							},
						},
					},
				},
			},
		},
		{
			name: "lists in RHS become OP=In",
			in: `SEARCH orders id WHERE {
				"$and": [
					{"id": [1, 2, 3]},
					{"b": true}
				]
			};`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "orders",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
						},
						Where: &dql.QueryExpr{
							Type: dql.AND,
							Children: []*dql.QueryExpr{
								{
									LHS: dql.Path("id"),
									OP:  dql.In,
									RHS: dql.NewListExpr([]dql.Expr{
										dql.NewNumberExpr(1),
										dql.NewNumberExpr(2),
										dql.NewNumberExpr(3),
									}),
								},
								{
									LHS: dql.Path("b"),
									OP:  dql.Eq,
									RHS: dql.NewBoolExpr(true),
								},
							},
						},
					},
				},
			},
		},
		{
			name: "explicit op=$in",
			in: `SEARCH orders id WHERE {
				"$and": [
					{"id": {
						"$in": myvar.docs
					}}
				]
			};`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "orders",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
						},
						Where: &dql.QueryExpr{
							Type: dql.AND,
							Children: []*dql.QueryExpr{
								{
									LHS: dql.Path("id"),
									OP:  dql.In,
									RHS: dql.NewPathExpr(dql.NewVarExpr("myvar"), dql.NewFieldStep("docs")),
								},
							},
						},
					},
				},
			},
		},
		{
			name: "stmt with single NOT",
			in: `SEARCH orders id WHERE {
				"$not": {
					"feedbacks.text": "value"
				}
			};`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "orders",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
						},
						Where: &dql.QueryExpr{
							Type: dql.NOT,
							Children: []*dql.QueryExpr{
								{
									LHS: dql.Path("feedbacks", "text"),
									RHS: dql.NewStringExpr("value"),
									OP:  dql.Eq,
								},
							},
						},
					},
				},
			},
		},
		{
			name: "stmt with NOT and advanced legacy query",
			in: `SEARCH orders id WHERE {
				"$not": [
					{"feedbacks.text": "value"},
					{"$and": [
						{"custom_fields.abc": "test"},
						{"status": false}
					]}
				]
			};`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "orders",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
						},
						Where: &dql.QueryExpr{
							Type: dql.NOT,
							Children: []*dql.QueryExpr{
								{
									LHS: dql.Path("feedbacks", "text"),
									RHS: dql.NewStringExpr("value"),
									OP:  dql.Eq,
								},
								{
									Type: dql.AND,
									Children: []*dql.QueryExpr{
										{
											LHS: dql.Path("custom_fields", "abc"),
											RHS: dql.NewStringExpr("test"),
											OP:  dql.Eq,
										},
										{
											LHS: dql.Path("status"),
											RHS: dql.NewBoolExpr(false),
											OP:  dql.Eq,
										},
									},
								},
							},
						},
					},
				},
			},
		},
		{
			name: "stmt with range individual range queries",
			in: `SEARCH feedbacks id WHERE {
				"$and": [
					{
    					"posted_at": {
        					"$gte": "2022-08-12T15:30:00Z"
    					}
					},
					{
    					"posted_at": {
        					"$lt": "2026-08-12T15:30:00Z"
    					}
					}
				]
			};`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "feedbacks",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
						},
						Where: &dql.QueryExpr{
							Type: dql.AND,
							Children: []*dql.QueryExpr{
								{
									LHS: dql.Path("posted_at"),
									OP:  dql.Range,
									Lower: dql.Bound{
										Set: true,
										OP:  dql.Gte,
										Val: dql.NewStringExpr("2022-08-12T15:30:00Z"),
									},
								},
								{
									LHS: dql.Path("posted_at"),
									OP:  dql.Range,
									Upper: dql.Bound{
										Set: true,
										OP:  dql.Lt,
										Val: dql.NewStringExpr("2026-08-12T15:30:00Z"),
									},
								},
							},
						},
					},
				},
			},
		},
		{
			name: "stmt with range query",
			in: `SEARCH feedbacks id WHERE {
				"$and": [
					{
    					"posted_at": {
        					"$gte": "2022-08-12T15:30:00Z",
							"$lt": "2026-08-12T15:30:00Z"
    					}
					}
				]
			};`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "feedbacks",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
						},
						Where: &dql.QueryExpr{
							Type: dql.AND,
							Children: []*dql.QueryExpr{
								{
									LHS: dql.Path("posted_at"),
									OP:  dql.Range,
									Lower: dql.Bound{
										Set: true,
										OP:  dql.Gte,
										Val: dql.NewStringExpr("2022-08-12T15:30:00Z"),
									},
									Upper: dql.Bound{
										Set: true,
										OP:  dql.Lt,
										Val: dql.NewStringExpr("2026-08-12T15:30:00Z"),
									},
								},
							},
						},
					},
				},
			},
		},
		{
			name: "PAGINATE",
			in:   `SEARCH feedbacks PAGINATE;`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:       dql.SEARCH,
						Entity:   "feedbacks",
						Paginate: true,
					},
				},
			},
		},
		{
			name: "ORDER BY field",
			in:   `SEARCH feedbacks LIMIT 10 ORDER BY posted_at PAGINATE;`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:       dql.SEARCH,
						Entity:   "feedbacks",
						Limit:    ptr(10),
						Paginate: true,
						OrderBy: []dql.OrderBy{
							{Field: dql.Path("posted_at")},
						},
					},
				},
			},
		},
		{
			name: "ORDER BY field DESC",
			in:   `SEARCH feedbacks LIMIT 10 ORDER BY posted_at DESC PAGINATE;`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:       dql.SEARCH,
						Entity:   "feedbacks",
						Limit:    ptr(10),
						Paginate: true,
						OrderBy: []dql.OrderBy{
							{Field: dql.Path("posted_at"), Sort: dql.DESC},
						},
					},
				},
			},
		},
		{
			name: "ORDER BY field with path",
			in:   `SEARCH orders LIMIT 10 ORDER BY feedbacks.posted_at DESC PAGINATE;`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:       dql.SEARCH,
						Entity:   "orders",
						Limit:    ptr(10),
						Paginate: true,
						OrderBy: []dql.OrderBy{
							{Field: dql.Path("feedbacks", "posted_at"), Sort: dql.DESC},
						},
					},
				},
			},
		},
		{
			name: "multiple ORDER BY clauses",
			in:   `SEARCH orders LIMIT 10 ORDER BY feedbacks.posted_at DESC, id PAGINATE;`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:       dql.SEARCH,
						Entity:   "orders",
						Limit:    ptr(10),
						Paginate: true,
						OrderBy: []dql.OrderBy{
							{Field: dql.Path("feedbacks", "posted_at"), Sort: dql.DESC},
							{Field: dql.Path("id")},
						},
					},
				},
			},
		},
		{
			name: "multiple ORDER BY clauses with direction",
			in:   `SEARCH orders LIMIT 10 ORDER BY feedbacks.posted_at DESC, id DESC PAGINATE;`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:       dql.SEARCH,
						Entity:   "orders",
						Limit:    ptr(10),
						Paginate: true,
						OrderBy: []dql.OrderBy{
							{Field: dql.Path("feedbacks", "posted_at"), Sort: dql.DESC},
							{Field: dql.Path("id"), Sort: dql.DESC},
						},
					},
				},
			},
		},
		{
			name: "simplest PAGINATE stmt",
			in:   `PAGINATE feedbacks CONTEXT {};`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:      dql.PAGINATE,
						Entity:  "feedbacks",
						Context: ptr(dql.NewObjectExpr(map[string]dql.Expr{})),
					},
				},
			},
		},
		{
			name: "advanced PAGINATE stmt",
			in: `AS something PAGINATE feedbacks
					id, text
				WHERE {
					"$and":[{"text": "test"}]
				}
				LIMIT 1000
				ORDER BY created_at ASC, id ASC
				CONTEXT {
					"a": 1,
					"b": 2
				};`,
			out: dql.Program{
				Stmts: dql.Stmts{
					{
						Name:   "something",
						Op:     dql.PAGINATE,
						Entity: "feedbacks",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"), dql.NewVarExpr("text"),
						},
						Where: &dql.QueryExpr{
							Type: dql.AND,
							Children: []*dql.QueryExpr{
								{
									OP:  dql.Eq,
									LHS: dql.Path("text"),
									RHS: dql.NewStringExpr("test"),
								},
							},
						},
						Limit: ptr(1000),
						OrderBy: []dql.OrderBy{
							{Field: dql.Path("created_at")},
							{Field: dql.Path("id")},
						},
						Context: ptr(dql.NewObjectExpr(map[string]dql.Expr{
							"a": dql.NewNumberExpr(1),
							"b": dql.NewNumberExpr(2),
						})),
					},
				},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := dql.Parse(tc.in)
			if !errors.Is(err, tc.err) {
				t.Fatalf("err mismatch: [%v] != [%v]", err, tc.err)
			}
			if tc.err != nil {
				return
			}
			if diff := cmp.Diff(got, tc.out); diff != "" {
				t.Fatal(diff)
			}
		})
	}
}

func TestInvalidIdentifiers(t *testing.T) {
	t.Parallel()

	type testcase struct {
		name string
		in   string
	}
	for _, tc := range []testcase{
		{
			name: "numeric projection step",
			in:   `SEARCH items content.123;`,
		},
		{
			name: "numeric predicate step",
			in:   `SEARCH items WHERE content.123 = 1;`,
		},
		{
			name: "numeric sort step",
			in:   `SEARCH items ORDER BY content.123;`,
		},
		{
			name: "leading underscore in alias",
			in:   `AS _result SEARCH items;`,
		},
		{
			name: "leading underscore in entity",
			in:   `SEARCH _items;`,
		},
		{
			name: "leading underscore in projection root",
			in:   `SEARCH items _id;`,
		},
		{
			name: "leading underscore in predicate root",
			in:   `SEARCH items WHERE _id = 1;`,
		},
		{
			name: "leading underscore in projection step",
			in:   `SEARCH items content._id;`,
		},
		{
			name: "leading underscore in predicate step",
			in:   `SEARCH items WHERE content._id = 1;`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := dql.Parse(tc.in); err == nil {
				t.Fatalf("expected parse error for %q", tc.in)
			}
		})
	}
}

func TestReturn(t *testing.T) {
	type testcase struct {
		name string
		in   string
		out  dql.Program
		err  error
	}

	for _, tc := range []testcase{
		{
			name: "return literal",
			in:   `RETURN 1;`,
			out: dql.Program{
				Return: dql.Return{
					Expr: dql.NewNumberExpr(1),
				},
			},
		},
		{
			name: "return literal with format",
			in:   `RETURN format=json 1;`,
			out: dql.Program{
				Return: dql.Return{
					Format: "json",
					Expr:   dql.NewNumberExpr(1),
				},
			},
		},
		{
			name: "return empty object",
			in:   `RETURN {};`,
			out: dql.Program{
				Return: dql.Return{
					Expr: dql.NewObjectExpr(map[string]dql.Expr{}),
				},
			},
		},
		{
			name: "return object",
			in: `RETURN {
				"number": 1,
				"str": "some string",
				"list": [1, 2, 3],
				"obj": {
					"a": "a",
					"b": "b"
				}
			};`,
			out: dql.Program{
				Return: dql.Return{
					Expr: dql.NewObjectExpr(map[string]dql.Expr{
						"number": dql.NewNumberExpr(1),
						"str":    dql.NewStringExpr("some string"),
						"list": dql.NewListExpr([]dql.Expr{
							dql.NewNumberExpr(1),
							dql.NewNumberExpr(2),
							dql.NewNumberExpr(3),
						}),
						"obj": dql.NewObjectExpr(map[string]dql.Expr{
							"a": dql.NewStringExpr("a"),
							"b": dql.NewStringExpr("b"),
						}),
					}),
				},
			},
		},
		{
			name: "return funcall",
			in:   `RETURN myFunc(1, "test");`,
			out: dql.Program{
				Return: dql.Return{
					Expr: dql.NewFncallExpr("myFunc", dql.NewNumberExpr(1), dql.NewStringExpr("test")),
				},
			},
		},
		{
			name: "return mixed",
			in:   `RETURN myFunc([stmt1.docs, stmt2.docs], stmt3.aggs, {"a": stmt4.aggs});`,
			out: dql.Program{
				Return: dql.Return{
					Expr: dql.NewFncallExpr("myFunc",
						dql.NewListExpr([]dql.Expr{
							dql.NewPathExpr(dql.NewVarExpr("stmt1"), dql.NewFieldStep("docs")),
							dql.NewPathExpr(dql.NewVarExpr("stmt2"), dql.NewFieldStep("docs")),
						}),
						dql.NewPathExpr(dql.NewVarExpr("stmt3"), dql.NewFieldStep("aggs")),
						dql.NewObjectExpr(map[string]dql.Expr{
							"a": dql.NewPathExpr(dql.NewVarExpr("stmt4"), dql.NewFieldStep("aggs")),
						}),
					),
				},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := dql.Parse(tc.in)
			if !errors.Is(err, tc.err) {
				t.Fatalf("err mismatch: [%v] != [%v]", err, tc.err)
			}
			if tc.err != nil {
				return
			}
			if diff := cmp.Diff(got, tc.out); diff != "" {
				t.Fatal(diff)
			}
		})
	}
}

func ptr[T any](v T) *T {
	return &v
}
