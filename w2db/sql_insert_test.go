package w2db_test

import (
	"testing"

	"github.com/dv1x3r/w2go/w2"
	"github.com/dv1x3r/w2go/w2db"
	"github.com/huandu/go-sqlbuilder"
	_ "modernc.org/sqlite"
)

func TestInsertSkipsNotProvided(t *testing.T) {
	db := openDB(t, `CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT, status TEXT NOT NULL DEFAULT 'new')`)

	id, err := w2db.Insert(db, w2db.InsertOptions{
		Into: "t",
		Values: map[string]any{
			"name":   "a",
			"status": w2.Field[string]{}, // not sent by the client
		},
		Flavor: sqlbuilder.SQLite,
	})
	if err != nil {
		t.Fatal(err)
	}

	var status string
	if err := db.QueryRow(`SELECT status FROM t WHERE id = ?`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "new" {
		t.Fatalf("got status %q, want the column default %q", status, "new")
	}
}

func TestInsertReturning(t *testing.T) {
	db := openDB(t, `CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT); INSERT INTO t VALUES (41, 'x')`)

	// RETURNING reads the ID from the INSERT itself, for drivers without LastInsertId
	id, err := w2db.Insert(db, w2db.InsertOptions{
		Into:      "t",
		Values:    map[string]any{"name": "a"},
		Returning: "id",
		Flavor:    sqlbuilder.SQLite,
	})
	if err != nil {
		t.Fatal(err)
	}
	if id != 42 {
		t.Fatalf("got id %d, want 42", id)
	}
}

func TestInsertReturningMySQLWritesNothing(t *testing.T) {
	db := openDB(t, `CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT)`)

	_, err := w2db.Insert(db, w2db.InsertOptions{
		Into:      "t",
		Values:    map[string]any{"name": "a"},
		Returning: "id",
		Flavor:    sqlbuilder.MySQL,
	})
	if err == nil {
		t.Fatal("want an error for Returning on MySQL")
	}

	var n int
	db.QueryRow(`SELECT count(*) FROM t`).Scan(&n)
	if n != 0 {
		t.Fatalf("got %d rows, want none written", n)
	}
}
