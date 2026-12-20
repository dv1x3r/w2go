package w2sql

import (
	"fmt"
	"strings"

	"github.com/dv1x3r/w2go/w2"
	"github.com/huandu/go-sqlbuilder"
)

// Set adds an UPDATE assignment for field when value was provided by the client.
//
// A provided and valid value writes that value. A provided but invalid value
// writes SQL NULL through w2.Field's driver.Valuer implementation. A value that
// was not provided is skipped.
func Set[T any](ub *sqlbuilder.UpdateBuilder, value w2.Field[T], field string) {
	if value.Provided {
		ub.SetMore(ub.Assign(field, value))
	}
}

// Limit applies r.Limit to sb when the request includes a non-zero limit.
func Limit(sb *sqlbuilder.SelectBuilder, r w2.GetGridRequest) {
	if r.Limit != 0 {
		sb.Limit(r.Limit)
	}
}

// Offset applies r.Offset to sb when the request includes a non-zero offset.
func Offset(sb *sqlbuilder.SelectBuilder, r w2.GetGridRequest) {
	if r.Offset != 0 {
		sb.Offset(r.Offset)
	}
}

// Where applies w2grid search filters to sb using mapping as a field whitelist.
//
// Keys in mapping are client-side field names from w2.GridSearch.Field; values
// are trusted SQL column names or expressions. Search rules whose fields are not
// present in mapping are ignored.
func Where(sb *sqlbuilder.SelectBuilder, r w2.GetGridRequest, mapping map[string]string) {
	c := make([]string, 0, len(r.Search))

	for _, s := range r.Search {
		if field, ok := mapping[s.Field]; ok {
			// spaces around pasted or typed text would otherwise find nothing
			if v, ok := s.Value.(string); ok {
				s.Value = strings.TrimSpace(v)
			}
			switch s.Operator {
			case "=", "is":
				c = append(c, sb.EQ(field, s.Value))
			case ">", "more":
				c = append(c, sb.GT(field, s.Value))
			case "<", "less":
				c = append(c, sb.LT(field, s.Value))
			case ">=":
				c = append(c, sb.GTE(field, s.Value))
			case "<=":
				c = append(c, sb.LTE(field, s.Value))
			case "null", "is null":
				c = append(c, sb.IsNull(field))
			case "not null":
				c = append(c, sb.IsNotNull(field))
			case "begins":
				if s.Value != "" {
					c = append(c, like(sb, field, "", s.Value, "%"))
				}
			case "contains":
				if s.Value != "" {
					c = append(c, like(sb, field, "%", s.Value, "%"))
				}
			case "ends":
				if s.Value != "" {
					c = append(c, like(sb, field, "%", s.Value, ""))
				}
			case "between":
				if values, ok := s.Value.([]any); ok && len(values) == 2 {
					c = append(c, sb.Between(field, values[0], values[1]))
				}
			case "in", "not in":
				values, ok := s.Value.([]any)
				if !ok {
					values = []any{s.Value} // a single-choice list sends one value
				}
				ids := make([]any, len(values))
				for i, value := range values {
					// enum fields send {id, text} objects, search-all and typed lists send plain values
					if item, ok := value.(map[string]any); ok {
						value = item["id"]
					}
					ids[i] = value
				}
				if s.Operator == "in" {
					c = append(c, sb.In(field, ids...))
				} else {
					c = append(c, sb.NotIn(field, ids...))
				}
			}
		}
	}

	if len(c) > 0 {
		if r.SearchLogic == "AND" {
			sb.Where(sb.And(c...))
		} else {
			sb.Where(sb.Or(c...))
		}
	}
}

// likeEscaper escapes LIKE wildcards with "!", which has no special meaning inside SQL string literals of any dialect.
var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

// like matches field against prefix + value + suffix, ignoring case, where value is matched literally.
// LOWER on both sides gives the same result on every database: PostgreSQL LIKE is case-sensitive.
func like(sb *sqlbuilder.SelectBuilder, field, prefix string, value any, suffix string) string {
	pattern := prefix + likeEscaper.Replace(fmt.Sprint(value)) + suffix
	return sb.Var(sqlbuilder.Buildf("LOWER(%v) LIKE LOWER(%v) ESCAPE '!'", sqlbuilder.Raw(field), pattern))
}

// OrderBy applies w2grid sort rules to sb using mapping as a field whitelist.
//
// Sort rules whose fields are not present in mapping are ignored.
func OrderBy(sb *sqlbuilder.SelectBuilder, r w2.GetGridRequest, mapping map[string]string) {
	for _, s := range r.Sort {
		if field, ok := mapping[s.Field]; ok {
			if s.Direction == "desc" {
				sb.OrderByDesc(field)
			} else {
				sb.OrderByAsc(field)
			}
		}
	}
}
