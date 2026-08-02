# Rename to CypherCloud (Mechanical) — Design

## Context

This is the first of two sub-projects renaming the project from `cyphernetes` to `CypherCloud`,
requested before starting the third major sub-project (an Azure provider). It covers the
mechanical rename only: Go module path, binary names, package identifiers, and deletion of
things that no longer make sense under the new name. A second, separate sub-project covers
rewriting documentation *content* (README, `docs/docs/*.md`) — out of scope here, since it needs
a different kind of review (prose coherence, not a green build) and doesn't block the module
path change.

The repository itself was already renamed on GitHub from `TRIMTECHBR/cyphernetes` to
`TrimTechBr/cyphercloud` (confirmed via the redirect message on a recent `git push`). This
sub-project brings the codebase in line with that.

## Goals

- New Go module path: `github.com/TrimTechBr/cyphercloud`, updated everywhere it's referenced
  (root `go.mod`, `cmd/kubectl-cypher/go.mod`'s replace directive, and every Go file that
  imports it).
- `cmd/cyphernetes/` renamed to `cmd/cyphercloud/`; its binary and cobra `Use:` string become
  `cyphercloud`.
- `cmd/kubectl-cypher/` deleted entirely — it exists solely to be discovered as a `kubectl`
  plugin (kubectl plugins are binaries named `kubectl-<verb>`, invoked as `kubectl <verb>`), and
  the project no longer targets Kubernetes. The standalone `cyphercloud` binary is the one CLI
  going forward.
- Everything that only existed to support `kubectl-cypher` or the (already-deleted) Kubernetes
  operator is deleted alongside it: `.krew/cypher.yaml` (krew plugin manifest),
  `cmd/cyphernetes/manifests/*.yaml` (13 files — operator install manifests, orphaned since the
  operator CLI command was deleted in the previous sub-project and nothing embeds them anymore),
  `artifacthub-repo.yml` (Helm chart metadata for the deleted operator).
- `.github/workflows/release.yml` and `Makefile` updated: operator Docker/Helm build steps and
  `kubectl-plugin` build steps removed (the former already reference a deleted `operator/`
  directory and are currently broken), remaining binary names renamed to `cyphercloud`.
- `web/package.json`'s `name` field and `.vscode/launch.json`'s cyphernetes-flavored entries
  updated.
- The local `origin` git remote updated to the canonical `github.com/TrimTechBr/cyphercloud.git`
  URL instead of relying on GitHub's redirect indefinitely.

## Non-Goals

- Rewriting documentation content (README.md, `docs/docs/*.md`, `LANGUAGE.md`,
  `cmd/kubectl-cypher/README.md`'s replacement or removal note) — separate sub-project.
- Any change to `pkg/core`, `pkg/config`, `pkg/provider` behavior — this is a pure rename/deletion
  pass, no logic changes.
- Building the Azure provider or anything else from the roadmap — this sub-project exists only to
  clear naming debt before that work starts.

## What Gets Deleted

- `cmd/kubectl-cypher/` (entire directory, separate Go module)
- `.krew/cypher.yaml`
- `cmd/cyphernetes/manifests/` (entire directory, 13 files) — moves with the `cmd/cyphernetes` →
  `cmd/cyphercloud` rename, i.e. gets deleted rather than renamed-and-kept
- `artifacthub-repo.yml`

## What Gets Renamed

- `go.mod`: `module github.com/avitaltamir/cyphernetes` → `module github.com/TrimTechBr/cyphercloud`
- `cmd/cyphernetes/` (directory) → `cmd/cyphercloud/`
- Every Go file importing `github.com/avitaltamir/cyphernetes/...`: `cmd/cyphernetes/*.go` (10
  files, moving to `cmd/cyphercloud/`), `pkg/config/*.go` (5 files), `pkg/core/engine.go`,
  `pkg/provider/fake/*.go` (2 files) — import paths updated to
  `github.com/TrimTechBr/cyphercloud/...`. (`cmd/kubectl-cypher/main.go` also currently imports
  this path but is deleted, not renamed.)
- `cmd/cyphernetes/root.go`: cobra `Use: "cyphernetes"` → `Use: "cyphercloud"`
- `Makefile`: `BINARY_NAME=cyphernetes` → `BINARY_NAME=cyphercloud`; all `cmd/cyphernetes` path
  references → `cmd/cyphercloud`; `KUBECTL_PLUGIN_NAME` and its build targets removed; the
  `-C operator docker-build`/`docker-push` targets removed (already broken — `operator/` doesn't
  exist)
- `.github/workflows/release.yml`: operator Docker/Helm build-and-push steps removed,
  `build-kubectl-plugin-all-platforms` step removed, `dist/cyphernetes-*` asset names →
  `dist/cyphercloud-*`
- `web/package.json`: `"name": "cyphernetes-web"` → `"name": "cyphercloud-web"`
- `.vscode/launch.json`: update any `cyphernetes`-named debug configuration entries to
  `cyphercloud`
- Local git remote: `origin` URL → `https://github.com/TrimTechBr/cyphercloud.git`

## What's Explicitly Untouched

`pkg/core`, `pkg/config`, `pkg/provider` package names themselves (`package core`, `package
config`, `package provider`) don't reference the project name and don't change. `docs/`
(Docusaurus site) and `README.md`, `LANGUAGE.md` content are covered by the second sub-project,
not this one — but if this sub-project's file moves break a path Docusaurus or a build script
reference (e.g. `docs/docs/*.md` linking to `cmd/cyphernetes/`), fix only the broken path, not
the surrounding prose.

## Testing

No behavior changes, so no new tests. Acceptance bar:
- `go build ./...` clean with the new module path (root module).
- Build the `cyphercloud` binary directly (`cd cmd/cyphercloud && go build -o cyphercloud .`)
  and run `./cyphercloud --version` / `--help` to confirm it reports the right name and runs.
- `go test ./...` passing (same 337-test baseline as the previous sub-project's final state).
- `grep -r "avitaltamir/cyphernetes"` across the whole repository (excluding `.git/`) returns
  zero matches — confirms no import or reference was missed.
- `grep -ril "kubectl-cypher"` returns zero matches outside of git history.
