package kql

// NodeShape describes one MATCH node variable's identity for graph reconstruction.
type NodeShape struct {
	Variable string // the Cypher variable name, e.g. "v"
	Kind     string // the resolved canonical type, e.g. "Microsoft.Compute/virtualMachines" --
	// empty for a kindless node
}

// RelationshipShape describes one MATCH relationship for graph reconstruction.
type RelationshipShape struct {
	FromVariable string
	ToVariable   string
	Kind         string // the relationship label as written, e.g. "CONTAINS" -- cosmetic only,
	// never consulted for join lookup (matching the existing
	// label-independent relationship-table design)
}

// QueryShape describes a compiled query's MATCH pattern well enough for a caller to reconstruct
// a Nodes/Edges graph from the compiled query's flat result rows, using the hidden
// __shape_<var>_id/__shape_<var>_name columns Compile injects for every node variable (see
// compileReturnClause). Empty for aggregate (COUNT/SUM) queries, which collapse to one summary
// row with no per-row node identity.
type QueryShape struct {
	Nodes         []NodeShape
	Relationships []RelationshipShape
}
