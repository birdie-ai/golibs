package dql_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/birdie-ai/golibs/dql"
	"github.com/google/go-cmp/cmp"
)

func TestEncoder(t *testing.T) {
	t.Parallel()
	type testcase struct {
		name   string
		in     dql.Program
		out    string
		shape  string
		values []dql.Expr
		err    error
	}

	dotted, err := dql.Parse(`SEARCH items WHERE content."a.b" = 1;
		SEARCH items WHERE content.a.b = 2 OR content."a.b" = 3;`)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []testcase{
		{
			name: "empty program",
			in:   dql.Program{},
		},
		{
			name: "mostly empty stmt",
			in: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "test",
					},
				},
			},
			out:   `SEARCH test;`,
			shape: `SEARCH test;`,
		},
		{
			name: "named stmt",
			in: dql.Program{
				Stmts: dql.Stmts{
					{
						Name:   "something",
						Op:     dql.SEARCH,
						Entity: "test",
					},
				},
			},
			out:   `AS something SEARCH test;`,
			shape: `SEARCH test;`,
		},
		{
			name: "stmt with only columns",
			in: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "test",
						Fields: []dql.Expr{
							dql.NewVarExpr("id"),
							dql.NewPathExpr(dql.NewVarExpr("feedbacks"), dql.NewFieldStep("text")),
							dql.NewStringExpr("test"),
							dql.NewBoolExpr(false),
							dql.NewListExpr([]dql.Expr{dql.NewStringExpr("test")}),
						},
					},
				},
			},
			out:   `SEARCH test id,feedbacks.text,"test",false,["test"];`,
			shape: `SEARCH test id,feedbacks.text,"test",false,["test"];`,
		},
		{
			name: "stmt with simple WHERE",
			in: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "test",
						Where: &dql.QueryExpr{
							LHS: dql.Path("text"),
							OP:  dql.Eq,
							RHS: dql.NewStringExpr("test"),
						},
					},
				},
			},
			out:   `SEARCH test WHERE {"text":{"$eq":"test"}};`,
			shape: `SEARCH test WHERE {"text":{"$eq":$1}};`,
			values: []dql.Expr{
				dql.NewStringExpr("test"),
			},
		},
		{
			name: "legacy WHERE for dotted path steps",
			in:   dotted,
			out: `SEARCH items WHERE {"content.a.b":{"$eq":1}};` +
				`SEARCH items WHERE {"$or":[{"content.a.b":{"$eq":2}},{"content.a.b":{"$eq":3}}]};`,
			shape: `SEARCH items WHERE {"content.a.b":{"$eq":$1}};` +
				`SEARCH items WHERE {"$or":[{"content.a.b":{"$eq":$2}},{"content.a.b":{"$eq":$3}}]};`,
			values: []dql.Expr{
				dql.NewNumberExpr(1),
				dql.NewNumberExpr(2),
				dql.NewNumberExpr(3),
			},
		},
		{
			name: "stmt with advanced WHERE",
			in: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "operating_systems",
						Where: &dql.QueryExpr{
							Type: dql.AND,
							Children: []*dql.QueryExpr{
								{
									Type: dql.NOT,
									Children: []*dql.QueryExpr{
										{
											LHS: dql.Path("type"),
											OP:  dql.Eq,
											RHS: dql.NewStringExpr("unix"),
										},
									},
								},
								{
									LHS: dql.Path("active"),
									OP:  dql.Eq,
									RHS: dql.NewBoolExpr(false),
								},
								{
									LHS: dql.Path("kernel"),
									OP:  dql.Eq,
									RHS: dql.NewStringExpr("hybrid"),
								},
								{
									LHS: dql.Path("release_date"),
									OP:  dql.Range,
									Lower: dql.Bound{
										Set: true,
										OP:  dql.Gte,
										Val: dql.NewStringExpr("1990-01-01"),
									},
								},
								{
									LHS: dql.Path("release_date"),
									OP:  dql.Range,
									Upper: dql.Bound{
										Set: true,
										OP:  dql.Lte,
										Val: dql.NewStringExpr("1991-01-01"),
									},
								},
								{
									Type: dql.OR,
									Children: []*dql.QueryExpr{
										{
											LHS: dql.Path("author", "name"),
											OP:  dql.Eq,
											RHS: dql.NewStringExpr("Rob Pike"),
										},
										{
											LHS: dql.Path("author", "name"),
											OP:  dql.Eq,
											RHS: dql.NewStringExpr("Ken Thompson"),
										},
										{
											LHS: dql.Path("author", "name"),
											OP:  dql.Eq,
											RHS: dql.NewPathExpr(dql.NewVarExpr("other"), dql.NewFieldStep("name")),
										},
										{
											LHS: dql.Path("release_date"),
											OP:  dql.Range,
											Lower: dql.Bound{
												Set: true,
												OP:  dql.Gte,
												Val: dql.NewStringExpr("1990-01-01"),
											},
											Upper: dql.Bound{
												Set: true,
												OP:  dql.Lte,
												Val: dql.NewStringExpr("1991-01-01"),
											},
										},
									},
								},
							},
						},
					},
				},
			},
			out:   `SEARCH operating_systems WHERE {"$and":[{"$not":[{"type":{"$eq":"unix"}}]},{"active":{"$eq":false}},{"kernel":{"$eq":"hybrid"}},{"release_date":{"$gte":"1990-01-01"}},{"release_date":{"$lte":"1991-01-01"}},{"$or":[{"author.name":{"$eq":"Rob Pike"}},{"author.name":{"$eq":"Ken Thompson"}},{"author.name":{"$eq":other.name}},{"release_date":{"$gte":"1990-01-01","$lte":"1991-01-01"}}]}]};`,
			shape: `SEARCH operating_systems WHERE {"$and":[{"$not":[{"type":{"$eq":$1}}]},{"active":{"$eq":$2}},{"kernel":{"$eq":$3}},{"release_date":{"$gte":$4}},{"release_date":{"$lte":$5}},{"$or":[{"author.name":{"$eq":$6}},{"author.name":{"$eq":$7}},{"author.name":{"$eq":$8}},{"release_date":{"$gte":$9,"$lte":$10}}]}]};`,
			values: []dql.Expr{
				dql.NewStringExpr("unix"),
				dql.NewBoolExpr(false),
				dql.NewStringExpr("hybrid"),
				dql.NewStringExpr("1990-01-01"),
				dql.NewStringExpr("1991-01-01"),
				dql.NewStringExpr("Rob Pike"),
				dql.NewStringExpr("Ken Thompson"),
				dql.NewPathExpr(dql.NewVarExpr("other"), dql.NewFieldStep("name")),
				dql.NewStringExpr("1990-01-01"),
				dql.NewStringExpr("1991-01-01"),
			},
		},
		{
			name: "stmt with LIMIT",
			in: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "test",
						Where: &dql.QueryExpr{
							LHS: dql.Path("text"),
							OP:  dql.Eq,
							RHS: dql.NewStringExpr("test"),
						},
						Limit: ptr(100),
					},
				},
			},
			out:   `SEARCH test WHERE {"text":{"$eq":"test"}} LIMIT 100;`,
			shape: `SEARCH test WHERE {"text":{"$eq":$1}} LIMIT 100;`,
			values: []dql.Expr{
				dql.NewStringExpr("test"),
			},
		},
		{
			name: "stmt with IN predicate",
			in: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "test",
						Where: &dql.QueryExpr{
							LHS: dql.Path("labels"),
							OP:  dql.In,
							RHS: dql.NewListExpr([]dql.Expr{dql.NewStringExpr("label-1"), dql.NewStringExpr("label-2")}),
						},
					},
				},
			},
			out:   `SEARCH test WHERE {"labels":{"$in":["label-1","label-2"]}};`,
			shape: `SEARCH test WHERE {"labels":{"$in":$1}};`,
			values: []dql.Expr{
				dql.NewListExpr([]dql.Expr{dql.NewStringExpr("label-1"), dql.NewStringExpr("label-2")}),
			},
		},
		{
			name: "stmt with $exists over a dotted path step",
			in: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "test",
						Where: &dql.QueryExpr{
							LHS: dql.Path("content", "a.b"),
							OP:  dql.Exists,
						},
					},
				},
			},
			out:   `SEARCH test WHERE {"$exists":"content.a.b"};`,
			shape: `SEARCH test WHERE {"$exists":"content.a.b"};`,
		},
		{
			name: "stmt with $missing predicate",
			in: dql.Program{
				Stmts: dql.Stmts{
					{
						Op:     dql.SEARCH,
						Entity: "test",
						Where: &dql.QueryExpr{
							LHS: dql.Path("some", "field"),
							OP:  dql.Missing,
						},
					},
				},
			},
			out:   `SEARCH test WHERE {"$missing":"some.field"};`,
			shape: `SEARCH test WHERE {"$missing":"some.field"};`,
		},
		{
			name: "SEARCH request PAGINATE statement",
			in: dql.Program{
				Stmts: dql.Stmts{
					{
						Name:     "some_data",
						Op:       dql.SEARCH,
						Entity:   "test",
						Fields:   []dql.Expr{dql.NewVarExpr("id")},
						Paginate: true,
					},
				},
			},
			out:   `AS some_data SEARCH test id PAGINATE;`,
			shape: `SEARCH test id PAGINATE;`,
		},
		{
			name: "PAGINATE statement",
			in: dql.Program{
				Stmts: dql.Stmts{
					{
						Name:   "some_data",
						Op:     dql.PAGINATE,
						Entity: "test",
						Fields: []dql.Expr{dql.NewVarExpr("id")},
						Context: ptr(dql.NewObjectExpr(map[string]dql.Expr{
							"something": dql.NewNumberExpr(1),
						})),
					},
				},
			},
			out:   `AS some_data PAGINATE test id CONTEXT {"something":1};`,
			shape: `PAGINATE test id;`,
		},
		{
			name: "PAGINATE statement with WHERE",
			in: dql.Program{
				Stmts: dql.Stmts{
					{
						Name:   "some_data",
						Op:     dql.PAGINATE,
						Entity: "test",
						Fields: []dql.Expr{dql.NewVarExpr("id")},
						Where: &dql.QueryExpr{
							LHS: dql.Path("some", "field"),
							OP:  dql.Missing,
						},
						Context: ptr(dql.NewObjectExpr(map[string]dql.Expr{
							"something": dql.NewNumberExpr(1),
						})),
					},
				},
			},
			out:   `AS some_data PAGINATE test id WHERE {"$missing":"some.field"} CONTEXT {"something":1};`,
			shape: `PAGINATE test id WHERE {"$missing":"some.field"};`,
		},
		{
			name: "PAGINATE statement with ORDER BY",
			in: dql.Program{
				Stmts: dql.Stmts{
					{
						Name:   "some_data",
						Op:     dql.PAGINATE,
						Entity: "test",
						Fields: []dql.Expr{dql.NewVarExpr("id")},
						Where: &dql.QueryExpr{
							LHS: dql.Path("some", "field"),
							OP:  dql.Missing,
						},
						OrderBy: []dql.OrderBy{
							{
								Field: dql.Path("created_at"),
								Sort:  dql.DESC,
							},
							{
								Field: dql.Path("id"),
								Sort:  dql.DESC,
							},
						},
						Context: ptr(dql.NewObjectExpr(map[string]dql.Expr{
							"something": dql.NewNumberExpr(1),
						})),
					},
				},
			},
			out:   `AS some_data PAGINATE test id WHERE {"$missing":"some.field"} ORDER BY created_at DESC,id DESC CONTEXT {"something":1};`,
			shape: `PAGINATE test id WHERE {"$missing":"some.field"} ORDER BY created_at DESC,id DESC;`,
		},
		{
			name: "PAGINATE statement with ORDER BY AND LIMIT",
			in: dql.Program{
				Stmts: dql.Stmts{
					{
						Name:   "some_data",
						Op:     dql.PAGINATE,
						Entity: "test",
						Fields: []dql.Expr{dql.NewVarExpr("id")},
						Where: &dql.QueryExpr{
							LHS: dql.Path("some", "field"),
							OP:  dql.Missing,
						},
						Limit: ptr(10000),
						OrderBy: []dql.OrderBy{
							{
								Field: dql.Path("created_at"),
								Sort:  dql.DESC,
							},
							{
								Field: dql.Path("id"),
								Sort:  dql.DESC,
							},
						},
						Context: ptr(dql.NewObjectExpr(map[string]dql.Expr{
							"something": dql.NewNumberExpr(1),
						})),
					},
				},
			},
			out:   `AS some_data PAGINATE test id WHERE {"$missing":"some.field"} LIMIT 10000 ORDER BY created_at DESC,id DESC CONTEXT {"something":1};`,
			shape: `PAGINATE test id WHERE {"$missing":"some.field"} LIMIT 10000 ORDER BY created_at DESC,id DESC;`,
		},
	} {
		// normal encoding
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			enc := dql.NewEncoder(&buf)
			err := enc.Encode(tc.in)
			if !errors.Is(err, tc.err) {
				t.Fatalf("err mismatch want [%v] != expected [%v]", tc.err, err)
				return
			}
			if tc.err != nil {
				return
			}
			if diff := cmp.Diff(buf.String(), tc.out); diff != "" {
				t.Log(buf.String())
				t.Fatal(diff)
			}
		})

		// shape encoding
		t.Run(tc.name+"(shape)", func(t *testing.T) {
			var buf bytes.Buffer
			enc := dql.NewEncoder(&buf, dql.OnlyShape())
			err := enc.Encode(tc.in)
			if !errors.Is(err, tc.err) {
				t.Fatalf("err mismatch want [%v] != expected [%v]", tc.err, err)
				return
			}
			if tc.err != nil {
				return
			}
			if diff := cmp.Diff(buf.String(), tc.shape); diff != "" {
				t.Log(buf.String())
				t.Fatal(diff)
			}
			if diff := cmp.Diff(enc.Values(), tc.values); diff != "" {
				t.Fatal(diff)
			}
		})
	}
}

func TestEncoderRoundTrip(t *testing.T) {
	t.Parallel()

	// Strings are encoded with json.Marshal, so every JSON escape it emits must parse back.
	for _, in := range []string{
		`SEARCH test content.pt-BR WHERE {"$and":[{"content.pt-BR":"a \"quoted\" <b> & c\nd \\ é 😀"}]};`,
		`SEARCH test WHERE {"$and":[{"text":"line\u2028sep\ttab"}]};`,
	} {
		want, err := dql.Parse(in)
		if err != nil {
			t.Fatalf("parsing %s: %v", in, err)
		}
		var buf bytes.Buffer
		if err := dql.NewEncoder(&buf).Encode(want); err != nil {
			t.Fatal(err)
		}
		got, err := dql.Parse(buf.String())
		if err != nil {
			t.Fatalf("parsing encoded %s: %v", buf.String(), err)
		}
		if diff := cmp.Diff(got, want); diff != "" {
			t.Fatalf("encoded %s: %s", buf.String(), diff)
		}
	}
}

func TestPathStepSpelling(t *testing.T) {
	t.Parallel()

	const src = `SEARCH items content."_id", content.   spaced, content."123"
		WHERE content."_id" = 1 AND content."123" = 2
		ORDER BY content.   spaced, content."_id", content."123";
		SEARCH items WHERE {"$and":[{"$exists":"content.   spaced"}]};`
	const want = `SEARCH items content."_id",content.spaced,content."123"` +
		` WHERE {"$and":[{"content._id":{"$eq":1}},{"content.123":{"$eq":2}}]}` +
		` ORDER BY content.spaced ASC,content."_id" ASC,content."123" ASC;` +
		`SEARCH items WHERE {"$and":[{"$exists":"content.   spaced"}]};`

	prog, err := dql.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := dql.NewEncoder(&buf).Encode(prog); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); got != want {
		t.Fatalf("encoded %q, want %q", got, want)
	}
	decoded, err := dql.Parse(buf.String())
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(prog, decoded); diff != "" {
		t.Fatal(diff)
	}
}
