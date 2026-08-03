package kql

import (
	"fmt"
	"strings"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
)

var returnAliasSanitizer = strings.NewReplacer(".", "_", "[", "_", "]", "_")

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
func compileReturnClause(rc *core.ReturnClause) (returnCompilation, error) {
	var stages []string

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
				parts = append(parts, fmt.Sprintf("%s = count()", alias))
			case "SUM":
				alias := item.Alias
				if alias == "" {
					alias = "sum"
				}
				parts = append(parts, fmt.Sprintf("%s = sum(%s)", alias, item.JsonPath))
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
				alias = returnAliasSanitizer.Replace(item.JsonPath)
			}
			parts = append(parts, fmt.Sprintf("%s = %s", alias, item.JsonPath))
		}
		stages = append(stages, "project "+strings.Join(parts, ", "))
	}

	if len(rc.OrderBy) > 0 {
		var parts []string
		for _, ob := range rc.OrderBy {
			dir := "asc"
			if strings.EqualFold(ob.Direction, "DESC") {
				dir = "desc"
			}
			parts = append(parts, fmt.Sprintf("%s %s", ob.Field, dir))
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
