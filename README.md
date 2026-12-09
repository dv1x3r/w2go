# Go bindings for w2ui

Build admin screens with [w2ui](https://github.com/vitmalina/w2ui) grids and forms, backed by Go and `database/sql`.

w2ui draws the UI in the browser. w2go does the server side: it reads w2ui's requests, turns search, sort and paging into safe SQL, and sends back the JSON w2ui expects. It works with `net/http`, Echo, Fiber, or any other router.

<table>
  <tr>
    <td width="50%">
      <img
        src="./example/screenshots/w2grid-light.png"
        alt="Todo grid example in light theme"
      />
    </td>
    <td width="50%">
      <img
        src="./example/screenshots/w2grid-dark.png"
        alt="Todo grid example in dark theme"
      />
    </td>
  </tr>
  <tr>
    <td align="center"><em>Todo grid in light theme</em></td>
    <td align="center"><em>Todo grid in dark theme</em></td>
  </tr>
</table>

## Install

```shell
go get github.com/dv1x3r/w2go
```

## Quick start

A grid with search, sorting and paging over a `todo` table.

**1. Serve the w2ui files** (they are embedded in `w2lib`) **and set your SQL dialect** (the default is MySQL):

```go
router.Handle("GET /lib/", http.StripPrefix("/lib/", w2lib.FileServerFS()))
router.HandleFunc("GET /api/todo", getTodos)

w2db.SetFlavor(sqlbuilder.SQLite)
```

**2. Add the grid to your page.** `helpers.w2init()` puts w2ui in JSON mode, which w2go expects.

```html
<link rel="stylesheet" href="/lib/w2ui.min.css">
<div id="grid" style="height: 400px"></div>

<script type="module">
import { w2grid } from "/lib/w2ui.es6.min.js";
import * as helpers from "/lib/w2ui.helpers.js";

helpers.w2init();

new w2grid({
  name: "todoGrid",
  box: "#grid",
  url: "/api/todo",
  recid: "id",
  show: { toolbar: true, footer: true },
  columns: [
    { field: "id", text: "ID", sortable: true },
    { field: "name", text: "Name", sortable: true, searchable: "text" },
  ],
});
</script>
```

**3. Answer the grid's request:**

```go
type Todo struct {
    ID   int    `json:"id"`
    Name string `json:"name"`
}

func getTodos(w http.ResponseWriter, r *http.Request) {
    req, err := w2.ParseGetGridRequest(r.URL.Query().Get("request"))
    if err != nil {
        w2.NewErrorResponse(err.Error()).Write(w, http.StatusBadRequest)
        return
    }

    res, err := w2db.GetGrid(db, req, w2db.GetGridOptions[Todo]{
        From:    "todo",
        Select:  []string{"id", "name"},
        Where:   map[string]string{"name": "name"},             // fields users may search
        OrderBy: map[string]string{"id": "id", "name": "name"}, // fields users may sort
        Scan: func(rows *sql.Rows, t *Todo) error {
            return rows.Scan(&t.ID, &t.Name)
        },
    })
    if err != nil {
        w2.NewErrorResponse(err.Error()).Write(w, http.StatusInternalServerError)
        return
    }

    res.Write(w)
}
```

`Where` and `OrderBy` map grid field names to SQL columns. Only the fields listed there can be searched or sorted, so users can't inject SQL.

## Everything else

Every other action works the same way: parse the request, call one function, write the reply.

| w2ui action           | Parse                        | Run                           | Reply                                            |
| --------------------- | ---------------------------- | ----------------------------- | ------------------------------------------------ |
| Grid: load rows       | `w2.ParseGetGridRequest`     | `w2db.GetGrid`                | `res.Write(w)`                                   |
| Grid: save edits      | `w2.ParseSaveGridRequest[T]` | `w2db.SaveGrid`               | `w2.NewSuccessResponse().Write(w, http.StatusOK)` |
| Grid: delete rows     | `w2.ParseRemoveGridRequest`  | `w2db.RemoveGrid`             | `w2.NewSuccessResponse().Write(w, http.StatusOK)` |
| Grid: drag to reorder | `w2.ParseReorderGridRequest` | `w2db.ReorderGrid`            | `w2.NewSuccessResponse().Write(w, http.StatusOK)` |
| Form: load record     | `w2.ParseGetFormRequest`     | `w2db.GetForm`                | `res.Write(w)`                                   |
| Form: save record     | `w2.ParseSaveFormRequest[T]` | `w2db.Insert` / `w2db.Update` | `w2.NewSaveFormResponse(id).Write(w)`            |
| Dropdown options      | `w2.ParseGetDropdownRequest` | `w2db.GetDropdown`            | `res.Write(w)`                                   |

[example/main.go](./example/main.go) has a complete handler for each one, and [example/index.html](./example/index.html) shows the matching page code.

### Inline edits and `w2.Field[T]`

When a user edits grid cells, w2ui sends only the cells that changed. Wrap editable fields in `w2.Field[T]`, and w2go updates only the columns that were sent:

```go
type Todo struct {
    ID          int              `json:"id"`
    Description w2.Field[string] `json:"description"`
}

_, err = w2db.SaveGrid(db, req, w2db.SaveGridOptions[Todo]{
    BuildOptions: func(change Todo) w2db.UpdateOptions {
        return w2db.UpdateOptions{
            Update: "todo",
            Values: map[string]any{"description": change.Description},
            Where:  map[string]any{"id": change.ID},
        }
    },
})
```

A cleared cell is saved as `NULL`. Use `change.Description.NotNull()` to save an empty string instead.

### SQL Explorer

A query tool for development: a schema tree, an editor and a result grid.

```go
router.HandleFunc("GET /api/sql", w2explorer.SQLiteSchemaHandler(db))
router.HandleFunc("POST /api/sql", w2explorer.ExecHandler(db))
```

```js
import { createSqlExplorerLayout } from "/lib/w2ui.widgets.js";
createSqlExplorerLayout({ url: "/api/sql" }).render("#container");
```

> **Warning:** it runs any SQL it receives. Never expose it to untrusted users.

<img src="./example/screenshots/sql-explorer.png" alt="Built-in SQL explorer widget" />

### Without database/sql

Not using `database/sql`? `w2` (parse and reply) and `w2sql` (search and sort for [go-sqlbuilder](https://github.com/huandu/go-sqlbuilder)) work on their own.

## Example app

A complete todo app with inline editing, a form, dropdowns, drag-and-drop and the SQL Explorer:

```shell
go run ./example
```

Then open `http://localhost:3000`.

## License

Licensed under the MIT license.
