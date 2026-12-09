package w2explorer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strings"

	"github.com/dv1x3r/w2go/w2"
)

// SQLExecRow is one SQL explorer result row, in the same order as SQLExecResult.Columns.
//
// Rows are arrays because a query can return several columns with the same name.
type SQLExecRow []w2.Field[string]

const (
	// SQLExecDefaultLimit is the row limit used when a request does not set one.
	SQLExecDefaultLimit = 10000

	// sqlExecMaxBytes caps the JSON size of the returned rows, so a large result
	// cannot exhaust server or browser memory, even without a row limit.
	sqlExecMaxBytes = 50 << 20

	// sqlExecMaxChars is how many characters of each value are returned, followed by "...".
	sqlExecMaxChars = 8000
)

// SQLExecResult is the JSON response returned by SQL explorer query execution.
type SQLExecResult struct {
	// Status is w2.StatusSuccess.
	Status w2.Status `json:"status"`

	// Columns contains the result column names in display order.
	Columns []string `json:"columns"`

	// Records contains the scanned query rows.
	Records []SQLExecRow `json:"records"`

	// Total is the number of result rows.
	Total int `json:"total"`

	// Truncated says why rows were cut off: "rows" for the row limit, "size" for the 50 MB limit.
	// It is empty when all rows were returned.
	Truncated string `json:"truncated,omitempty"`
}

// SQLExecRequest is the JSON request body for SQL explorer query execution.
type SQLExecRequest struct {
	// Query is the SQL text to execute.
	Query string `json:"query"`

	// Limit is the maximum number of rows to return.
	// Zero means SQLExecDefaultLimit, and a negative value means no row limit.
	Limit int `json:"limit"`
}

// Write sends the SQL explorer result as application/json.
func (res SQLExecResult) Write(w http.ResponseWriter) error {
	data, err := json.Marshal(res)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	_, err = w.Write(data)
	return err
}

// ExecHandler returns an http.HandlerFunc for SQL explorer query execution.
//
// The handler writes JSON error responses for malformed requests and query failures.
// Requests must use Content-Type: application/json.
func ExecHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// browsers send a CORS preflight before a cross-site JSON POST,
		// so requiring JSON stops other websites from running SQL through the explorer
		if mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mediaType != "application/json" {
			res := w2.NewErrorResponse("content type must be application/json")
			res.Write(w, http.StatusUnsupportedMediaType)
			return
		}

		var req SQLExecRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			res := w2.NewErrorResponse(err.Error())
			res.Write(w, http.StatusBadRequest)
			return
		}

		res, err := SQLExecQuery(r.Context(), db, req.Query, req.Limit)
		if err != nil {
			res := w2.NewErrorResponse(err.Error())
			res.Write(w, http.StatusInternalServerError)
			return
		}

		res.Write(w)
	}
}

// SQLExecQuery executes query and scans the returned rows for the SQL explorer.
//
// Empty queries return an error. The query text is executed as-is, so callers
// must restrict access to this function when query text comes from a user.
//
// The query runs on its own pooled connection, and any transaction it leaves
// open is rolled back afterwards. Connection state such as PRAGMA settings,
// ATTACH and TEMP tables still stays on that pooled connection.
//
// At most limit rows are returned (zero means SQLExecDefaultLimit, negative means
// no limit), and at most 50 MB of JSON. Truncated reports which limit cut the result.
// Values longer than 8000 characters are cut (as in SSMS) and end with "..."
func SQLExecQuery(ctx context.Context, db *sql.DB, query string, limit int) (SQLExecResult, error) {
	if strings.TrimSpace(query) == "" {
		return SQLExecResult{}, errors.New("query is empty")
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return SQLExecResult{}, err
	}
	defer conn.Close()
	// runs after rows.Close, so a BEGIN without COMMIT cannot leak into the app's next query
	defer conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK")

	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return SQLExecResult{}, err
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return SQLExecResult{}, err
	}

	if columns == nil {
		columns = []string{}
	}

	if limit == 0 {
		limit = SQLExecDefaultLimit
	}

	records := []SQLExecRow{}
	truncated := ""
	size := 0

	for rows.Next() {
		if limit > 0 && len(records) == limit {
			truncated = "rows"
			break
		}

		record := make(SQLExecRow, len(columns))
		valuePtrs := make([]any, len(columns))
		for i := range record {
			valuePtrs[i] = &record[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return SQLExecResult{}, err
		}

		for i := range record {
			record[i].V = cut(record[i].V)
		}

		// measured as JSON, because escaping makes binary bytes and characters like < up to 6 bytes each
		encoded, err := json.Marshal(record)
		if err != nil {
			return SQLExecResult{}, err
		}
		size += len(encoded)

		if size > sqlExecMaxBytes {
			truncated = "size"
			break
		}

		records = append(records, record)
	}

	if err := rows.Err(); err != nil {
		return SQLExecResult{}, err
	}

	return SQLExecResult{
		Status:    w2.StatusSuccess,
		Columns:   columns,
		Records:   records,
		Total:     len(records),
		Truncated: truncated,
	}, nil
}

// SQLiteSchemaHandler returns an http.HandlerFunc that writes the SQLite schema JSON used by the SQL explorer sidebar.
func SQLiteSchemaHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		res, err := SQLiteSelectSchema(r.Context(), db)
		if err != nil {
			res := w2.NewErrorResponse(err.Error())
			res.Write(w, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(res))
	}
}

// SQLiteSelectSchema returns SQLite database, table, and column metadata as a JSON document for the SQL explorer sidebar.
//
// If a virtual table's module is not loaded, all virtual tables are listed without columns.
func SQLiteSelectSchema(ctx context.Context, db *sql.DB) (string, error) {
	const query = `
WITH objects AS (
  SELECT
    db.[name] AS db_name,
    t.[name],
    t.[type],
    json_object(
      'name', t.[name],
      'columns', json(CASE WHEN ?1 AND t.[type] = 'virtual' THEN json_array() ELSE (
        SELECT json_group_array(
          json_object(
            'name', col.[name],
            'type', col.[type],
            'notnull', col.[notnull],
            'default', col.[dflt_value],
            'pk', col.[pk],
            'hidden', col.[hidden]
          )
        )
        FROM pragma_table_xinfo(t.[name], t.[schema]) col
      ) END)
    ) AS obj
  FROM pragma_database_list db
  JOIN pragma_table_list t
    ON t.[schema] = db.[name]
  WHERE t.[name] NOT LIKE 'sqlite_%'
)
SELECT json_object(
  'databases', (
    SELECT json_group_array(
      json_object(
        'name', db.[name],
        'tables', (
          SELECT json_group_array(json(obj) ORDER BY name)
          FROM objects
          WHERE db_name = db.[name] AND type = 'table'
        ),
        'views', (
          SELECT json_group_array(json(obj) ORDER BY name)
          FROM objects
          WHERE db_name = db.[name] AND type = 'view'
        ),
        'virtual', (
          SELECT json_group_array(json(obj) ORDER BY name)
          FROM objects
          WHERE db_name = db.[name] AND type = 'virtual'
        ),
        'shadow', (
          SELECT json_group_array(json(obj) ORDER BY name)
          FROM objects
          WHERE db_name = db.[name] AND type = 'shadow'
        )
      )
    )
    FROM pragma_database_list db
  )
) AS [schema];
		`

	var schema string
	err := db.QueryRowContext(ctx, query, false).Scan(&schema)
	if err != nil {
		// pragma_table_xinfo fails on a virtual table whose module is not loaded, so retry without virtual table columns
		err = db.QueryRowContext(ctx, query, true).Scan(&schema)
	}
	return schema, err
}

// cut shortens s to sqlExecMaxChars characters, followed by "...".
// Invalid UTF-8 bytes, as in binary values, count as one character each.
func cut(s string) string {
	if len(s) <= sqlExecMaxChars {
		return s // fewer bytes than the limit means fewer characters too
	}
	n := 0
	for i := range s {
		if n == sqlExecMaxChars {
			return s[:i] + "..."
		}
		n++
	}
	return s
}
