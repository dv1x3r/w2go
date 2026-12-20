package w2sql_test

import (
	"database/sql"
	"slices"
	"testing"

	"github.com/dv1x3r/w2go/w2"
	"github.com/dv1x3r/w2go/w2sql"
	"github.com/huandu/go-sqlbuilder"
	_ "modernc.org/sqlite"
)

func TestWhere(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1) // the pragma is per connection

	// case_sensitive_like makes SQLite LIKE match case like PostgreSQL does,
	// so the text cases also check that search stays case-insensitive there
	if _, err := db.Exec(`
		PRAGMA case_sensitive_like = ON;
		CREATE TABLE t (id INT, name TEXT, qty INT);
		INSERT INTO t VALUES (1, 'abcabc', 1), (2, 'xABC', 2), (3, 'abc', 3), (4, 'ab', NULL),
			(5, '50%', 9), (6, '500', 9), (7, 'a_b', 9), (8, 'axb', 9), (9, 'x!y', 9), (10, 'In Progress', 9);
	`); err != nil {
		t.Fatal(err)
	}

	mapping := map[string]string{"id": "id", "name": "name", "qty": "qty"}

	tests := []struct {
		Name     string
		Search   []w2.GridSearch
		Logic    string
		Expected []int
	}{
		{"Is", []w2.GridSearch{{Field: "qty", Operator: "is", Value: 2}}, "AND", []int{2}},
		{"More", []w2.GridSearch{{Field: "qty", Operator: "more", Value: 1}}, "AND", []int{2, 3, 5, 6, 7, 8, 9, 10}},
		{"Less", []w2.GridSearch{{Field: "qty", Operator: "less", Value: 2}}, "AND", []int{1}},
		{"Between", []w2.GridSearch{{Field: "qty", Operator: "between", Value: []any{2, 3}}}, "AND", []int{2, 3}},
		{"Null", []w2.GridSearch{{Field: "qty", Operator: "null"}}, "AND", []int{4}},
		{"NotNull", []w2.GridSearch{{Field: "qty", Operator: "not null"}}, "AND", []int{1, 2, 3, 5, 6, 7, 8, 9, 10}},
		{"Begins", []w2.GridSearch{{Field: "name", Operator: "begins", Value: "AB"}}, "AND", []int{1, 3, 4}},
		{"Contains", []w2.GridSearch{{Field: "name", Operator: "contains", Value: "bc"}}, "AND", []int{1, 2, 3}},
		{"Ends", []w2.GridSearch{{Field: "name", Operator: "ends", Value: "abc"}}, "AND", []int{1, 2, 3}},
		{"ContainsPercentLiteral", []w2.GridSearch{{Field: "name", Operator: "contains", Value: "0%"}}, "AND", []int{5}},
		{"BeginsUnderscoreLiteral", []w2.GridSearch{{Field: "name", Operator: "begins", Value: "a_"}}, "AND", []int{7}},
		{"EndsEscapeCharLiteral", []w2.GridSearch{{Field: "name", Operator: "ends", Value: "!y"}}, "AND", []int{9}},
		{"ContainsTrimsSpaces", []w2.GridSearch{{Field: "name", Operator: "contains", Value: " bc\t"}}, "AND", []int{1, 2, 3}},
		{"ContainsOnlySpacesIgnored", []w2.GridSearch{{Field: "name", Operator: "contains", Value: "  "}}, "AND", []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}},
		{"ContainsIgnoresCase", []w2.GridSearch{{Field: "name", Operator: "contains", Value: "PROGRESS"}}, "AND", []int{10}},
		{"In", []w2.GridSearch{{Field: "id", Operator: "in", Value: []any{map[string]any{"id": 1}, map[string]any{"id": 4}}}}, "AND", []int{1, 4}},
		{"NotIn", []w2.GridSearch{{Field: "id", Operator: "not in", Value: []any{map[string]any{"id": 1}}}}, "AND", []int{2, 3, 4, 5, 6, 7, 8, 9, 10}},
		{"InPlainValues", []w2.GridSearch{{Field: "id", Operator: "in", Value: []any{float64(2), "3"}}}, "AND", []int{2, 3}},
		{"InSingleValue", []w2.GridSearch{{Field: "id", Operator: "in", Value: float64(4)}}, "AND", []int{4}},
		{"NotInPlainValues", []w2.GridSearch{{Field: "id", Operator: "not in", Value: []any{float64(1), "2"}}}, "AND", []int{3, 4, 5, 6, 7, 8, 9, 10}},
		{"UnknownFieldIgnored", []w2.GridSearch{{Field: "id; DROP TABLE t", Operator: "is", Value: 1}}, "AND", []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}},
		{"Or", []w2.GridSearch{{Field: "id", Operator: "is", Value: 1}, {Field: "id", Operator: "is", Value: 3}}, "OR", []int{1, 3}},
		{"And", []w2.GridSearch{{Field: "name", Operator: "begins", Value: "ab"}, {Field: "qty", Operator: "more", Value: 1}}, "AND", []int{3}},
	}

	for _, test := range tests {
		t.Run(test.Name, func(t *testing.T) {
			sb := sqlbuilder.Select("id").From("t").OrderByAsc("id")
			sb.SetFlavor(sqlbuilder.SQLite)
			w2sql.Where(sb, w2.GetGridRequest{SearchLogic: test.Logic, Search: test.Search}, mapping)
			query, args := sb.Build()

			rows, err := db.Query(query, args...)
			if err != nil {
				t.Fatalf("%s: %v", query, err)
			}
			defer rows.Close()

			var got []int
			for rows.Next() {
				var id int
				if err := rows.Scan(&id); err != nil {
					t.Fatal(err)
				}
				got = append(got, id)
			}

			if !slices.Equal(got, test.Expected) {
				t.Fatalf("%s %v: got %v, want %v", query, args, got, test.Expected)
			}
		})
	}
}
