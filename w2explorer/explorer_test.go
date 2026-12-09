package w2explorer_test

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dv1x3r/w2go/w2explorer"
	_ "modernc.org/sqlite"
)

func openDB(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestSQLExecQuery(t *testing.T) {
	ctx := context.Background()
	db := openDB(t, ":memory:")
	db.SetMaxOpenConns(1) // the app and the explorer share one connection, like the example

	if _, err := db.Exec(`
		CREATE TABLE a (id INT, name TEXT);
		CREATE TABLE b (a_id INT, name TEXT);
		INSERT INTO a VALUES (1, 'alice');
		INSERT INTO b VALUES (1, 'bob');
	`); err != nil {
		t.Fatal(err)
	}

	t.Run("DuplicateColumnNames", func(t *testing.T) {
		res, err := w2explorer.SQLExecQuery(ctx, db, `SELECT a.name, b.name FROM a JOIN b ON b.a_id = a.id`, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Records[0][0].V + "," + res.Records[0][1].V; got != "alice,bob" {
			t.Fatalf("got %q, want %q", got, "alice,bob")
		}
	})

	t.Run("OpenTransactionIsRolledBack", func(t *testing.T) {
		if _, err := w2explorer.SQLExecQuery(ctx, db, `BEGIN`, 0); err != nil {
			t.Fatal(err)
		}
		tx, err := db.Begin()
		if err != nil {
			t.Fatalf("app transaction after explorer BEGIN: %v", err)
		}
		tx.Rollback()
	})

	t.Run("RowLimit", func(t *testing.T) {
		const query = `WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM n LIMIT 10001) SELECT x FROM n`
		for _, test := range []struct {
			Limit     int
			Total     int
			Truncated string
		}{
			{0, 10000, "rows"}, // default
			{500, 500, "rows"},
			{-1, 10001, ""}, // unlimited
		} {
			res, err := w2explorer.SQLExecQuery(ctx, db, query, test.Limit)
			if err != nil {
				t.Fatal(err)
			}
			if res.Truncated != test.Truncated || res.Total != test.Total {
				t.Fatalf("limit %d: got truncated=%q total=%d, want %q %d", test.Limit, res.Truncated, res.Total, test.Truncated, test.Total)
			}
		}
	})

	t.Run("SizeLimit", func(t *testing.T) {
		// each row is a cut value of 8000 NUL bytes, 48007 bytes as JSON, so not all 2000 rows fit in 50 MB
		res, err := w2explorer.SQLExecQuery(ctx, db, `
			WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM n LIMIT 2000)
			SELECT zeroblob(20000) FROM n`, -1)
		if err != nil {
			t.Fatal(err)
		}
		if want := (50 << 20) / len(`["`+strings.Repeat(`\u0000`, 8000)+`..."]`); res.Truncated != "size" || res.Total != want {
			t.Fatalf("got truncated=%q total=%d, want size %d", res.Truncated, res.Total, want)
		}
	})

	t.Run("LongValuesCut", func(t *testing.T) {
		res, err := w2explorer.SQLExecQuery(ctx, db, `
			SELECT zeroblob(17 << 20), hex(zeroblob(10000)), replace(hex(zeroblob(6000)), '0', 'я'), x'000102', 'short', NULL`, 0)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, len(res.Records[0]))
		for i, field := range res.Records[0] {
			got[i] = field.String()
		}
		want := []string{
			strings.Repeat("\x00", 8000) + "...", // binary
			strings.Repeat("0", 8000) + "...",    // text
			strings.Repeat("я", 8000) + "...",    // counted in characters, not bytes
			"\x00\x01\x02",
			"short",
			"<nil>",
		}
		if !slices.Equal(got, want) || res.Truncated != "" {
			t.Fatalf("got %.40q truncated=%q, want %.40q", got, res.Truncated, want)
		}
	})
}

func TestExecHandlerRequiresJSON(t *testing.T) {
	db := openDB(t, ":memory:")
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE t (id INT); INSERT INTO t VALUES (1)`); err != nil {
		t.Fatal(err)
	}

	// a cross-site form or fetch can send text/plain without a CORS preflight
	req := httptest.NewRequest(http.MethodPost, "/sql", strings.NewReader(`{"query":"DELETE FROM t"}`))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	w2explorer.ExecHandler(db)(rec, req)

	var n int
	db.QueryRow(`SELECT count(*) FROM t`).Scan(&n)
	if rec.Code != http.StatusUnsupportedMediaType || n != 1 {
		t.Fatalf("got status %d and %d rows, want %d and 1 row", rec.Code, n, http.StatusUnsupportedMediaType)
	}
}

func TestSQLiteSelectSchemaMissingModule(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db := openDB(t, path)
	if _, err := db.Exec(`
		CREATE TABLE ok (id INT);
		PRAGMA writable_schema = ON;
		INSERT INTO sqlite_schema VALUES ('table', 'vt', 'vt', 0, 'CREATE VIRTUAL TABLE vt USING nosuchmodule(a)');
		PRAGMA writable_schema = OFF;
	`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	schema, err := w2explorer.SQLiteSelectSchema(context.Background(), openDB(t, path))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(schema, `"name":"ok"`) || !strings.Contains(schema, `"name":"vt","columns":[]`) {
		t.Fatalf("unexpected schema: %s", schema)
	}
}
