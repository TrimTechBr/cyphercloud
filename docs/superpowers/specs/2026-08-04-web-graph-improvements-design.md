# Web Graph Improvements — Design

**Status:** Approved
**Sub-project:** 6 (follow-on to CLI wiring)

## Context

The CLI-wiring sub-project (sub-project 5) wired the real Azure provider and AST→KQL compiler into `cmd/cyphercloud`, including a final-review fix round that made `core.Graph{Nodes,Edges}` reconstruction actually reach the web API and shell correctly on the Go side (`pkg/executor`, `cmd/cyphercloud/graph.go`).

Manual testing of the web UI against real Azure surfaced five problems, none caused by that fix round — the entire `web/` frontend (`App.tsx`, `GraphVisualization.tsx`, `ResultsDisplay.tsx`) is untouched Kubernetes-era code that was never part of any of this rewrite's five sub-projects, and it assumes a node/data shape the backend no longer produces:

1. The graph disappears when clicking certain nodes.
2. The left panel (meant to show node properties) has a double scrollbar.
3. Node properties aren't shown at all when a node is clicked/hovered.
4. Resource groups aren't modeled — there's no way to ask "what does this resource group contain."
5. Relationship lines between nodes never render.

Investigation traced #1, #3, and #5 to a single root cause, plus a separate CSS bug for #2, and two genuine feature gaps for #4 and a related, explicitly requested icon feature.

## Part 1: Frontend node/link ID matching (bugs #1, #3, #5)

**Root cause:** `GraphVisualization.tsx` builds each node's `id` as `` `${node.Kind}/${node.Name}` `` (the pre-rewrite Kubernetes convention) and matches links to nodes by reconstructing that same string. The backend (`pkg/executor/result.go`, sub-project 5) sets `Node.Id` and `Edge.From`/`Edge.To` to the **full Azure resource ID** instead. The reconstructed `Kind/Name` string never matches a link's `From`/`To`, so:

- `react-force-graph-2d`'s underlying `d3-force` engine can never resolve a link's `source`/`target` to an actual node object (it matches by `node.id`), so edges silently fail to render → **bug #5**.
- Nodes that are never successfully linked into the simulation can end up with non-finite positions; `handleNodeClick`'s zoom-to-node math (`Math.hypot(node.x, node.y, node.z)`, `fgRef.current.centerAt(...)`) then operates on `NaN`, which is the most likely explanation for **bug #1** (clicking such a node breaks the viewport).
- `App.tsx`'s `handleNodeHover` filters the left panel's displayed data by checking `if (highlightedNode.dataRefId === key)` against `resultData`'s keys — but `resultData` (the query's `Data` field) is now keyed `row_0`, `row_1`, ... (sub-project 5's row-based convention), never a resource ID, and each row's value is an object, not an array, so `Array.isArray(value)` is always false and the filtered-down result is always `{}` → **bug #3**.

**Fix:** use `node.Id` (the full resource ID, already captured but unused as `dataRefId`) as the node's `id` field throughout `GraphVisualization.tsx`, and match links directly against it — no string reconstruction needed, since `edge.From`/`edge.To` already are that same ID. `handleNodeHover`'s old Kind-keyed filtering logic is superseded entirely by Part 3 below (clicking a node now fetches that resource's own properties directly, rather than filtering the query's row data by a reconstructed key).

## Part 2: Bug #2 — double scroll in the left panel

Independent CSS layout bug: the left panel has two nested elements both scrolling (`ResultsDisplay`'s `.results-content` — which wraps a `SyntaxHighlighter` that manages its own internal scroll — and a parent container that also scrolls). Fix scopes `overflow` to exactly one level in `ResultsDisplay.css`/`App.css`; no functional/data changes.

## Part 3: Node click → full Azure resource JSON (bug #3's resolution, feature)

Clicking a node fetches and displays that resource's full properties (like the Azure Portal's JSON view), fetched on demand rather than embedded in every query response.

**Backend:**
- `pkg/executor.Executor` gains `GetResourceProperties(ctx context.Context, kind, id string) (json.RawMessage, error)`. It resolves `kind` to a canonical type via the existing `ResourceTypeResolver`, picks the KQL table via `kqlTableFor` (Part 4 below — shared with the resource-group work), and runs `"<table> | where type =~ '<type>' | where id =~ '<id>' | project properties = pack_all()"` through the same scope-resolution and `NativeQuery` path `Execute` already uses.
- `cmd/cyphercloud/api.go` gains `GET /api/resource?kind=<kind>&id=<id>`, backed by a small interface (analogous to `queryExecutor`) that `*executor.Executor` satisfies.
- Not exposed in the CLI shell — this is a click-driven, web-only interaction.

**Frontend:**
- `web/src/api/queryApi.ts` gains a `fetchResourceProperties(kind, id)` call.
- Clicking a node (in addition to the existing highlight/zoom behavior) triggers this fetch and swaps the left panel to show the returned JSON, with a loading state while in flight and a way to return to the original query results. Reuses the existing JSON/YAML syntax-highlighted viewer component rather than introducing a new one.

## Part 4: Resource groups as a first-class kind + generic CONTAINS

Resource groups become a normal queryable kind, not a special case bolted onto existing pairs.

**`pkg/provider/azure`:** add `resourcegroup`/`rg` → `Microsoft.Resources/subscriptions/resourceGroups` to `resourceTypeAliases`.

**`pkg/compiler/kql`:** every node/relationship stage currently hardcodes the KQL table name as the literal `"Resources"` (~10 call sites in `match.go` and `relationships.go`). A new `kqlTableFor(canonicalType string) string` returns `"ResourceContainers"` for the resource-group type and `"Resources"` for everything else, and every hardcoded `"Resources"` prefix is replaced with a call to it. This is what makes `MATCH (rg:resourcegroup) RETURN rg.name, rg.location` return real Resource-Graph data (location, tags, subscription) instead of nothing — `ResourceContainers` is where Azure Resource Graph actually holds resource-group-level (and subscription-level) entities; `Resources` never did.

**CONTAINS relationship:** unlike the existing six pair-specific rules in `relationshipTable` (each hand-written for one exact `(FromType, ToType)` pair via reference-ID joins or `mv-expand`), resource-group containment applies to *every* kind uniformly, and Azure Resource Graph already exposes it directly: every row in `Resources` has a native `resourceGroup` column (confirmed live: `MATCH (a:aks) RETURN a.resourceGroup` already works today, unrelated to this change). So the join needs no ID parsing — just `ResourceContainers.name` against `Resources.resourceGroup`. `compileRelationship` gets a special-cased check *before* the existing `findRelationshipRule` pair lookup: if either side resolves to the resource-group type, compile the generic CONTAINS join instead of consulting the pair table. This means `MATCH (rg:resourcegroup)-[:CONTAINS]->(v:vm)` and `MATCH (v:vm)-[:CONTAINS]->(rg:resourcegroup)` both work, for any kind on the non-resource-group side, without adding per-pair table entries.

No changes needed in `pkg/executor` — once resource groups compile like any other kind, the existing `QueryShape`/graph-reconstruction machinery (sub-project 5, unchanged) handles them the same as everything else.

## Part 5: Per-kind node icons

Nodes render with the official Microsoft Azure Architecture Icon for their kind instead of (on top of) a plain colored circle.

**Assets:** the user has staged the full official icon set at `AzureIcons/` (repo root, gitignored — a reference/staging folder, not itself part of the shipped app). A curated subset — one icon per kind already in `resourceTypeAliases`, plus the new `resourcegroup` kind from Part 4 — gets copied into `web/public/icons/azure/` as committed, versioned static assets served directly by the web app (e.g. `10021-icon-service-Virtual-Machine.svg` for `vm`, `10023-icon-service-Kubernetes-Services.svg` for `aks`, `10007-icon-service-Resource-Groups.svg` for `resourcegroup`). Every current alias has a confirmed matching official icon.

**Rendering:** `ForceGraph2D` draws to an HTML canvas, not the DOM, so SVGs can't just be dropped in as `<img>` tags. Each mapped icon is pre-loaded once as an `Image` object (cached by kind, not reloaded per node/per frame) and drawn via `ctx.drawImage()` inside the existing `nodeCanvasObject` callback, centered on top of the existing colored circle (kept as a colored background, matching the Azure Portal's own icon-on-colored-tile convention). A kind with no mapped icon falls back to today's behavior (colored circle + letter abbreviation) — never a broken/missing image.

**Included alongside this:** `getNodeColor`'s kind→color map is currently 100% Kubernetes-era names (`Pod`, `Service`, `Deployment`, ...), so every Azure resource today falls through to the same gray default. Since this work already touches that function, it's updated to color by Azure service category (compute, networking, containers, storage, databases, ...) using the same kind keys as the icon map.

## Testing

- Go: `pkg/compiler/kql` gets new tests for `kqlTableFor` and the generic CONTAINS rule (both directions, plus confirming the existing six pair rules are unaffected); `pkg/executor` gets a test for `GetResourceProperties` against a fake provider.
- Frontend: `GraphVisualization.test.tsx` gets a case proving link resolution actually finds nodes by `Id` (a link whose `From`/`To` match a node's `Id` — not a reconstructed `Kind/Name` — must appear in the rendered graph data); a smoke test that a mapped kind resolves to an icon URL and an unmapped kind falls back cleanly.
- Manual/live: re-run the same live-Azure smoke queries used in sub-project 5's Task 9 (simple query, relationship query, aggregate query) through the actual web UI in a browser this time — sub-project 5 never did this, which is how bugs #1/#3/#5 went undetected. Click a node, confirm properties render. Query `MATCH (rg:resourcegroup)-[:CONTAINS]->(v:vm) RETURN rg.name, v.name` against the real subscription.

## Out of scope

- Editing/writing resources from the web UI (this project is read-only by design, unchanged).
- Icons for kinds beyond the current `resourceTypeAliases` set — adding a new alias later means adding its icon file too, not a gap in this design.
- Subscription-level nodes (`ResourceContainers` also holds subscription rows) — resource groups only, for now; subscriptions can follow the same pattern later if wanted.
