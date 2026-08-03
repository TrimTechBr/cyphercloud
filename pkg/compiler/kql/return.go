package kql

import (
	"fmt"
	"strings"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
)

var returnAliasSanitizer = strings.NewReplacer(".", "_", "[", "_", "]", "_")

// compileReturnClause compiles a RETURN clause into the trailing KQL pipeline:
// projection or aggregation, then order by, skip, and limit, in that order.
func compileReturnClause(rc *core.ReturnClause) (string, error) {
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
				return "", fmt.Errorf("RETURN item %q has no aggregate but appears alongside an aggregated item — mixing plain and aggregated RETURN items is not supported", item.JsonPath)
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

	if rc.Skip != nil {
		stages = append(stages, "serialize", "extend __rn = row_number()", fmt.Sprintf("where __rn > %d", *rc.Skip))
	}

	if rc.Limit != nil {
		stages = append(stages, fmt.Sprintf("take %d", *rc.Limit))
	}

	return strings.Join(stages, " | "), nil
}
