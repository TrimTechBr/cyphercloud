[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)

# CypherCloud

CypherCloud turns this: 😣
```bash
az graph query -q "Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project name, resourceGroup, location"
```

Into this: 🤩
```cypher
MATCH (v:vm) RETURN v.name, v.resourceGroup, v.location;
```

CypherCloud is a **Cypher-inspired query language for Azure**. It compiles a small,
graph-shaped query language into [Azure Resource Graph](https://learn.microsoft.com/azure/governance/resource-graph/overview)
KQL, so you can ask for resources *and the relationships between them* — a VM's NIC,
a NIC's subnet, a resource group's contents — without hand-writing joins.

CypherCloud is **read-only by design**. There is no CREATE, SET, or DELETE — it only
queries the resources you already have.

## How?

```cypher
// Every VM in a resource group, with its attached NIC
MATCH (rg:resourcegroup {name: "prod-eastus"})-[:CONTAINS]->(v:vm)-[:CONTAINS]->(n:nic)
RETURN v.name, n.properties.ipConfigurations;

// Filter by an Azure tag whose key isn't a plain identifier
MATCH (v:vm) WHERE v.tags["Centro de Custo"] = "20010" RETURN v.name;

// Walk the management group hierarchy down to a subscription
MATCH (mg:managementgroup {name: "platform"})-[:CONTAINS]->(s:subscription)
RETURN s.displayName;
```

Resource kinds can be written as their full ARM type (`Microsoft.Compute/virtualMachines`)
or as a short alias — `vm`, `nic`, `nsg`, `kv`, `aks`, `sql`, and hundreds more, following
[Microsoft's Cloud Adoption Framework abbreviation list](https://learn.microsoft.com/azure/cloud-adoption-framework/ready/azure-best-practices/resource-abbreviations)
(see `pkg/provider/azure/resourcetypes.go` for the full table). `resourcegroup`,
`subscription`, and `managementgroup` are first-class graph nodes too, each with a
`CONTAINS` relationship to what sits below it.

There are three ways to run a query:

1. **Web UI** — `cyphercloud web`, then visit `http://localhost:8080`. Type a query,
   see the results and an interactive graph of what came back.
2. **Interactive shell** — `cyphercloud shell`, a REPL with history and syntax highlighting.
3. **Single query from the command line** — `cyphercloud query "MATCH (v:vm) RETURN v.name"`,
   for scripting and CI/CD.

## Get CypherCloud

```bash
go install github.com/TrimTechBr/cyphercloud/cmd/cyphercloud@latest
```

Or build from source — see [Development](#development) below.

## Getting started

CypherCloud authenticates using the standard Azure SDK credential chain
([`DefaultAzureCredential`](https://learn.microsoft.com/azure/developer/go/azure-sdk-authentication)) —
the simplest path is to already be logged in with the Azure CLI:

```bash
az login
```

Tell CypherCloud which cloud to use (only `azure` exists today, but the provider
interface is cloud-agnostic):

```bash
cyphercloud config set-cloud azure
```

This writes `~/.cyphercloud/config`. `--cloud`/`--profile` flags on any command
override the config file for that one invocation, and `CYPHERCLOUD_CLOUD`/
`CYPHERCLOUD_PROFILE` environment variables override the config file too. By default
a profile's queries run against every subscription the active credential can see;
`cyphercloud config set-profile <name>` and a profile's `subscription_filter` narrow
that down.

Then run a query:

```bash
cyphercloud query "MATCH (v:vm) RETURN v.name, v.location"
```

## Development

```
.
├── cmd/cyphercloud      # CLI entrypoint + embedded web client (go:embed web/*)
├── pkg/core             # Lexer/parser for the Cypher-inspired query language
├── pkg/compiler/kql     # AST -> KQL compiler (relationships, WHERE, RETURN, aggregates)
├── pkg/provider         # Provider interface; pkg/provider/azure is the only
│   └── azure               implementation today (auth, resource-type aliases, KQL execution)
├── pkg/executor          # Orchestrates parse -> compile -> execute -> reshape into a graph
├── pkg/config            # Profile/cloud config file (~/.cyphercloud/config)
├── web                   # React + TypeScript frontend for `cyphercloud web`
└── scripts               # Platform build scripts the Makefile dispatches to
```

### Prerequisites

* Go 1.25+
* Make
* Node.js (latest LTS) and pnpm 9+, for the web client

### Building

```bash
make            # web-build, then build the Go binary, then run the test suite
make build      # just the Go binary (dist/cyphercloud[.exe])
make web-build  # just the frontend (embedded into the Go binary on the next `make build`)
make web-test   # frontend test suite
make test       # Go test suite
make help       # every available target
```

### Contributing

Contributions are welcome — issues, pull requests, and feedback all help.

## License

CypherCloud is open-sourced under the [Apache 2.0 license](LICENSE).

## Acknowledgments

CypherCloud's query language is a fork of [Cyphernetes](https://github.com/AvitalTamir/cyphernetes)
by Avital Tamir, reworked from a Kubernetes query tool into a read-only Azure Resource
Graph query tool. Thanks to [Neo4j](https://neo4j.com/) for the inspiration behind the
original Cypher query language.
