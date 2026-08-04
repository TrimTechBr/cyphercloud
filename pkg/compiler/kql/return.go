package kql

import (
	"fmt"
	"strings"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
)

// sanitizeAlias turns an arbitrary JsonPath into a valid KQL column identifier: only
// ASCII letters, digits and underscore survive, everything else (dots, brackets, quotes,
// spaces, ...) becomes '_'. A plain replacer for just ".[]" isn't enough once JsonPath can
// embed a quoted bracket key (e.g. v.tags["Centro de Custo"]) -- its quotes and space are
// not legal in a bare Kusto identifier either.
func sanitizeAlias(jsonPath string) string {
	var b strings.Builder
	for _, r := range jsonPath {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	return b.String()
}

// returnCompilation is compileReturnClause's result: the trailing KQL stage text
// (projection/summarize/order-by, and LIMIT when SKIP is absent), plus Skip/Limit
// values that must be carried at the API level instead of KQL text whenever SKIP
// is present (Azure Resource Graph has no in-query SKIP, and silently ignores
// SKIP whenever the query text itself contains a take/limit operator — so once
// either travels via CompiledQuery's Skip/Limit fields, both must).
type returnCompilation struct {
	Stage string
	Skip  *int
	Limit *int
}

// compileReturnClause compiles a RETURN clause. See returnCompilation's doc
// comment for why SKIP never appears in Stage.
func compileReturnClause(rc *core.ReturnClause, nodes []NodeShape) (returnCompilation, error) {
	var stages []string

	// outputAlias maps every name a caller could plausibly write in ORDER BY (a
	// plain item's original JsonPath, or any item's final output alias) to that
	// item's actual output column name. This is needed because the projection/
	// summarize stage below renames columns, and by the time ORDER BY runs later
	// in the pipeline, only the renamed column exists -- referencing the original
	// JsonPath (as OrderByItem.Field always holds, per the parser) would fail.
	outputAlias := make(map[string]string)

	hasAggregate := false
	for _, item := range rc.Items {
		if item.Aggregate != "" {
			hasAggregate = true
			break
		}
	}

	if hasAggregate {
		var parts []string
		for _, item := range rc.Items {
			switch item.Aggregate {
			case "COUNT":
				alias := item.Alias
				if alias == "" {
					alias = "count"
				}
				outputAlias[alias] = alias
				parts = append(parts, fmt.Sprintf("%s = count()", alias))
			case "SUM":
				alias := item.Alias
				if alias == "" {
					alias = "sum"
				}
				outputAlias[alias] = alias
				// todouble() is required: item.JsonPath resolves off a pack_all()'d
				// dynamic-typed MATCH variable, and Azure Resource Graph's sum()
				// rejects a raw dynamic argument (confirmed live against real data).
				parts = append(parts, fmt.Sprintf("%s = sum(todouble(%s))", alias, item.JsonPath))
			default:
				return returnCompilation{}, fmt.Errorf("RETURN item %q has no aggregate but appears alongside an aggregated item — mixing plain and aggregated RETURN items is not supported", item.JsonPath)
			}
		}
		stages = append(stages, "summarize "+strings.Join(parts, ", "))
	} else {
		var parts []string
		for _, item := range rc.Items {
			alias := item.Alias
			if alias == "" {
				alias = sanitizeAlias(item.JsonPath)
			}
			outputAlias[item.JsonPath] = alias
			outputAlias[alias] = alias
			parts = append(parts, fmt.Sprintf("%s = %s", alias, item.JsonPath))
		}
		// Hidden shape columns: never part of what the user asked for, stripped by
		// the caller (pkg/executor) before building user-facing output. Must land
		// in this SAME project stage -- a later, separate project stage could no
		// longer see <var>, since the first project already dropped it.
		for _, n := range nodes {
			parts = append(parts,
				fmt.Sprintf("__shape_%s_id = %s.id", n.Variable, n.Variable),
				fmt.Sprintf("__shape_%s_name = %s.name", n.Variable, n.Variable),
			)
		}
		stages = append(stages, "project "+strings.Join(parts, ", "))
	}

	if len(rc.OrderBy) > 0 {
		var parts []string
		for _, ob := range rc.OrderBy {
			alias, ok := outputAlias[ob.Field]
			if !ok {
				return returnCompilation{}, fmt.Errorf("ORDER BY field %q does not match any RETURN item", ob.Field)
			}
			dir := "asc"
			if strings.EqualFold(ob.Direction, "DESC") {
				dir = "desc"
			}
			// tostring() is required: the referenced column is dynamic-typed (it
			// originates from a pack_all()'d MATCH variable), and Azure Resource
			// Graph's order-by rejects a raw dynamic sort key (confirmed live).
			// This produces correct lexicographic ordering for string fields (the
			// common case: name, location, resourceGroup) but not correct numeric
			// ordering for numeric fields (e.g. "10" sorts before "9" as strings)
			// -- a known, documented limitation, not something this fix solves.
			parts = append(parts, fmt.Sprintf("tostring(%s) %s", alias, dir))
		}
		stages = append(stages, "order by "+strings.Join(parts, ", "))
	}

	var result returnCompilation
	if rc.Skip != nil {
		result.Skip = rc.Skip
		if rc.Limit != nil {
			result.Limit = rc.Limit
		}
	} else if rc.Limit != nil {
		stages = append(stages, fmt.Sprintf("take %d", *rc.Limit))
	}

	result.Stage = strings.Join(stages, " | ")
	return result, nil
}
