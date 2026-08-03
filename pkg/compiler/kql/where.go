package kql

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
)

var operatorSymbols = map[string]string{
	"EQUALS":              "==",
	"NOT_EQUALS":          "!=",
	"GREATER_THAN":        ">",
	"LESS_THAN":           "<",
	"GREATER_THAN_EQUALS": ">=",
	"LESS_THAN_EQUALS":    "<=",
	"REGEX_COMPARE":       "matches regex",
	"CONTAINS":            "contains",
}

// compileValue renders a non-nil KeyValuePair.Value/Property.Value as a KQL literal.
func compileValue(v interface{}) (string, error) {
	switch val := v.(type) {
	case string:
		return kqlStringLiteral(val), nil
	case int:
		return strconv.Itoa(val), nil
	case float64:
		return strconv.FormatFloat(val, 'g', -1, 64), nil
	case bool:
		if val {
			return "true", nil
		}
		return "false", nil
	case *core.TemporalExpression:
		return compileTemporalExpression(val)
	default:
		return "", fmt.Errorf("unsupported WHERE value type %T", v)
	}
}

// compilePredicate compiles a fully-qualified KQL predicate ("v.location ==
// 'eastus'") from a path that already includes its variable prefix.
func compilePredicate(path string, value interface{}, operator string, negated bool) (string, error) {
	if value == nil {
		switch operator {
		case "EQUALS":
			if negated {
				return fmt.Sprintf("isnotnull(%s)", path), nil
			}
			return fmt.Sprintf("isnull(%s)", path), nil
		case "NOT_EQUALS":
			if negated {
				return fmt.Sprintf("isnull(%s)", path), nil
			}
			return fmt.Sprintf("isnotnull(%s)", path), nil
		default:
			return "", fmt.Errorf("operator %q cannot be combined with a nil value", operator)
		}
	}
	symbol, ok := operatorSymbols[operator]
	if !ok {
		return "", fmt.Errorf("unsupported WHERE operator %q", operator)
	}
	valueLiteral, err := compileValue(value)
	if err != nil {
		return "", err
	}
	predicate := fmt.Sprintf("%s %s %s", path, symbol, valueLiteral)
	if negated {
		predicate = fmt.Sprintf("not(%s)", predicate)
	}
	return predicate, nil
}

// compileKeyValuePair compiles a WHERE condition. kv.Key is already fully
// qualified by the parser (e.g. "v.location") — used as-is, no prefixing.
func compileKeyValuePair(kv *core.KeyValuePair) (string, error) {
	return compilePredicate(kv.Key, kv.Value, kv.Operator, kv.IsNegated)
}

// compileInlineProperty compiles one inline node-pattern property ({key: val})
// as an implicit equality condition. Unlike KeyValuePair.Key, Property.Key is
// NOT prefixed by the parser, so varName is prepended here.
func compileInlineProperty(varName string, prop *core.Property) (string, error) {
	path := fmt.Sprintf("%s.%s", varName, prop.Key)
	return compilePredicate(path, prop.Value, "EQUALS", false)
}

// compileTemporalExpression renders a datetime()/duration() AST node as a KQL
// datetime literal or an ago()-style relative expression. Only two shapes are
// supported: a bare datetime("...") literal, and datetime() - duration("...")
// ("N units ago"), each with a single-unit ISO-8601 duration (hours or days).
func compileTemporalExpression(t *core.TemporalExpression) (string, error) {
	if t.Function == "datetime" && t.Operation == "" && t.RightExpr == nil {
		return fmt.Sprintf("datetime(%s)", t.Argument), nil
	}
	if t.Function == "datetime" && t.Operation == "-" && t.RightExpr != nil && t.RightExpr.Function == "duration" {
		timespan, err := iso8601DurationToKQLTimespan(t.RightExpr.Argument)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("ago(%s)", timespan), nil
	}
	return "", fmt.Errorf("unsupported temporal expression shape (function=%q operation=%q)", t.Function, t.Operation)
}

// iso8601DurationToKQLTimespan converts a single-unit ISO-8601 duration
// ("PT24H" or "P7D") into a KQL timespan literal ("24h" or "7d"). Combined
// durations (e.g. "P1DT12H") and other units are a compile error.
func iso8601DurationToKQLTimespan(iso string) (string, error) {
	if strings.HasPrefix(iso, "PT") && strings.HasSuffix(iso, "H") {
		hours := strings.TrimSuffix(strings.TrimPrefix(iso, "PT"), "H")
		if _, err := strconv.Atoi(hours); err != nil {
			return "", fmt.Errorf("invalid duration %q: %w", iso, err)
		}
		return hours + "h", nil
	}
	if strings.HasPrefix(iso, "P") && !strings.HasPrefix(iso, "PT") && strings.HasSuffix(iso, "D") {
		days := strings.TrimSuffix(strings.TrimPrefix(iso, "P"), "D")
		if _, err := strconv.Atoi(days); err != nil {
			return "", fmt.Errorf("invalid duration %q: %w", iso, err)
		}
		return days + "d", nil
	}
	return "", fmt.Errorf("unsupported duration format %q — only PT<n>H (hours) and P<n>D (days) are supported", iso)
}
