package kql

import "strings"

// kqlStringLiteral escapes a value for safe embedding in a KQL string literal.
// Backslashes are escaped before quotes so the two replacements don't interact.
func kqlStringLiteral(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}
