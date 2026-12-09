package w2db_test

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/dv1x3r/w2go/w2"
	"github.com/dv1x3r/w2go/w2db"
	"github.com/huandu/go-sqlbuilder"
	_ "modernc.org/sqlite"
)

func openDB(t *testing.T, schema string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestGetGridGroupedTotal(t *testing.T) {
	db := openDB(t, `
		CREATE TABLE orders (customer TEXT);
		INSERT INTO orders VALUES ('a'), ('a'), ('a'), ('a'), ('a'), ('b'), ('c');
	`)

	type row struct {
		Customer string
		Orders   int
	}

	res, err := w2db.GetGrid(db, w2.GetGridRequest{Limit: 2}, w2db.GetGridOptions[row]{
		From:   "orders",
		Select: []string{"customer", "count(*)"},
		Build: func(sb *sqlbuilder.SelectBuilder, opts w2db.GetGridBuildOptions) {
			if opts.Request.Limit != 2 {
				t.Errorf("Build got request limit %d, want 2", opts.Request.Limit)
			}
			sb.GroupBy("customer")
			if !opts.Counting {
				sb.OrderByAsc("customer")
			}
		},
		Flavor: sqlbuilder.SQLite,
		Scan:   func(rows *sql.Rows, r *row) error { return rows.Scan(&r.Customer, &r.Orders) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 3 || len(res.Records) != 2 {
		t.Fatalf("got total %d and %d records, want 3 groups and a page of 2", res.Total, len(res.Records))
	}
}

func TestSaveGridOnConnIsTransactional(t *testing.T) {
	db := openDB(t, `
		CREATE TABLE t (id INTEGER PRIMARY KEY, qty INT NOT NULL);
		INSERT INTO t VALUES (1, 1), (2, 2);
	`)

	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	type change struct {
		ID  int
		Qty w2.Field[int]
	}

	// the second change violates NOT NULL, so the first one must be rolled back too
	req := w2.SaveGridRequest[change]{Changes: []change{
		{ID: 1, Qty: w2.NewField(10)},
		{ID: 2, Qty: w2.Field[int]{Provided: true}},
	}}
	_, err = w2db.SaveGrid(conn, req, w2db.SaveGridOptions[change]{
		BuildOptions: func(c change) w2db.UpdateOptions {
			return w2db.UpdateOptions{Update: "t", Values: map[string]any{"qty": c.Qty}, Where: map[string]any{"id": c.ID}, Flavor: sqlbuilder.SQLite}
		},
	})
	if err == nil {
		t.Fatal("expected the NOT NULL error from the second change")
	}

	var qty int
	if err := conn.QueryRowContext(context.Background(), `SELECT qty FROM t WHERE id = 1`).Scan(&qty); err != nil {
		t.Fatal(err)
	}
	if qty != 1 {
		t.Fatalf("got qty %d, want the first change rolled back to 1", qty)
	}
}

func TestReorderGrid(t *testing.T) {
	db := openDB(t, `
		CREATE TABLE s (id INTEGER PRIMARY KEY, grp INT, position INT, UNIQUE (grp, position));
		INSERT INTO s VALUES (1, 1, 1), (2, 1, 2), (3, 1, 3), (4, 2, 4), (5, 2, 5), (6, NULL, 6), (7, NULL, 7);
	`)

	order := func(grp any) []int {
		rows, err := db.Query(`SELECT id FROM s WHERE grp = ? OR (grp IS NULL AND ? IS NULL) ORDER BY position`, grp, grp)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var ids []int
		for rows.Next() {
			var id int
			rows.Scan(&id)
			ids = append(ids, id)
		}
		return ids
	}

	opts := w2db.ReorderGridOptions{Update: "s", IDField: "id", SetField: "position", GroupField: "grp", Flavor: sqlbuilder.SQLite}

	if _, err := w2db.ReorderGrid(db, w2.ReorderGridRequest{RecID: 3, MoveBefore: 1}, opts); err != nil {
		t.Fatal(err)
	}
	if got := order(1); !slices.Equal(got, []int{3, 1, 2}) {
		t.Fatalf("group 1: got %v, want [3 1 2]", got)
	}

	if _, err := w2db.ReorderGrid(db, w2.ReorderGridRequest{RecID: 4, Bottom: true}, opts); err != nil {
		t.Fatal(err)
	}
	if got := order(2); !slices.Equal(got, []int{5, 4}) {
		t.Fatalf("group 2: got %v, want [5 4]", got)
	}
	if got := order(1); !slices.Equal(got, []int{3, 1, 2}) {
		t.Fatalf("group 1 changed by a group 2 move: got %v", got)
	}

	// rows without a group form their own group
	if _, err := w2db.ReorderGrid(db, w2.ReorderGridRequest{RecID: 7, MoveBefore: 6}, opts); err != nil {
		t.Fatal(err)
	}
	if got := order(nil); !slices.Equal(got, []int{7, 6}) {
		t.Fatalf("NULL group: got %v, want [7 6]", got)
	}
	if got := order(2); !slices.Equal(got, []int{5, 4}) {
		t.Fatalf("group 2 changed by a NULL group move: got %v", got)
	}
}

func TestGetDropdownSearch(t *testing.T) {
	db := openDB(t, `
		CREATE TABLE s (id INTEGER PRIMARY KEY, name TEXT, position INT);
		INSERT INTO s VALUES (1, 'Pending', 1), (2, 'In Progress', 2), (3, 'Done', 3);
	`)

	res, err := w2db.GetDropdown(db, w2.GetDropdownRequest{Search: "progress", Max: 10}, w2db.GetDropdownOptions{
		From: "s", IDField: "id", TextField: "name", OrderByField: "position", Flavor: sqlbuilder.SQLite,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Records) != 1 || res.Records[0].ID.V != 2 {
		t.Fatalf("got %+v, want only 'In Progress'", res.Records)
	}
}
