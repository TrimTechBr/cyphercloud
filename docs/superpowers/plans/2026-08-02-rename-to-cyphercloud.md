# Rename to CypherCloud (Mechanical) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Rename the project from `cyphernetes` to `cyphercloud` at the mechanical level — Go
module path, binary names, directory structure — and delete everything that only existed to
support the kubectl-plugin form factor or the already-deleted Kubernetes operator.

**Architecture:** Delete first (kubectl-cypher and its supporting infra, orphaned operator
remnants), then rename (module path, directory, imports, identifiers), then verify. No behavior
changes anywhere — this is a pure identifier/structure rename.

**Tech Stack:** Go 1.24 (existing module). No new dependencies.

## Global Constraints

- New module path: `github.com/TrimTechBr/cyphercloud` (matches the GitHub repository's actual
  current location — confirmed via a redirect message on a recent `git push`).
- No behavior changes anywhere in this plan — every task is rename/delete only.
- Documentation *content* (README.md, `docs/docs/*.md`, `LANGUAGE.md`) is explicitly out of
  scope — a separate sub-project. Only fix a doc file's path/link if this plan's directory move
  breaks it; do not touch surrounding prose.
- Acceptance bar for the whole plan: `go build ./...` clean, `go test ./...` passing (same
  332-test baseline across 6 packages as before this plan), zero remaining matches for
  `avitaltamir/cyphernetes` or `kubectl-cypher` anywhere in the repository (excluding `.git/`
  and this plan's own docs, which reference the old name historically/by design).

## File Structure

**Deleted:** `cmd/kubectl-cypher/` (whole directory), `.krew/cypher.yaml`,
`cmd/cyphernetes/manifests/` (13 files, moves-by-deletion during the directory rename),
`artifacthub-repo.yml`.

**Renamed:** `cmd/cyphernetes/` → `cmd/cyphercloud/` (git mv), `go.mod` (module line), every Go
file's import statements, `cmd/cyphercloud/root.go`'s cobra `Use:` string, `Makefile`,
`.github/workflows/release.yml`, `web/package.json` (name field), `.vscode/launch.json`.

**Untouched:** everything under `docs/`, `README.md`, `LANGUAGE.md`, and all `pkg/*` package
names (`package core`, `package config`, `package provider` don't reference the project name).

---

### Task 1: Delete the kubectl plugin and its supporting infrastructure

**Files:**
- Delete: `cmd/kubectl-cypher/` (entire directory, separate Go module)
- Delete: `.krew/cypher.yaml`
- Modify: `Makefile` (remove kubectl-plugin build targets)
- Modify: `.github/workflows/release.yml` (remove kubectl-plugin build/package/upload steps)

**Interfaces:**
- Consumes: nothing.
- Produces: nothing. The `cyphercloud`/`cyphernetes` binary (built from `cmd/cyphernetes`, not
  touched in this task) is unaffected.

- [ ] **Step 1: Delete the plugin directory and krew manifest**

```bash
rm -rf cmd/kubectl-cypher/
rm -rf .krew/
```

- [ ] **Step 2: Remove kubectl-plugin targets from the Makefile**

Open `Makefile`. Remove:
- The line `KUBECTL_PLUGIN_NAME=kubectl-cypher` (near the top, alongside `BINARY_NAME=...`).
- The entire `build-kubectl-plugin:` target (the recipe block starting at that target name and
  ending right before the next `.PHONY`-adjacent target or blank-line-separated block — find it
  with `grep -n "^build-kubectl-plugin:" Makefile` and read enough context to see where the
  recipe ends).
- The entire `build-kubectl-plugin-all-platforms:` target, same approach
  (`grep -n "^build-kubectl-plugin-all-platforms:" Makefile`).
- Remove `build-kubectl-plugin build-kubectl-plugin-all-platforms` from the `.PHONY:` line.
- Remove `build-kubectl-plugin` from the `.SILENT:` line.
- Remove the two `@echo` lines in the `help`-style target that describe
  `build-kubectl-plugin`/`build-kubectl-plugin-all-platforms` (search for
  `"build-kubectl-plugin"` in an `@echo` line).

- [ ] **Step 3: Remove kubectl-plugin steps from the release workflow**

Open `.github/workflows/release.yml`. Remove:
- `build-kubectl-plugin-all-platforms` from the `make operator-manifests build-all-platforms
  build-kubectl-plugin-all-platforms` line (leave the rest of that command intact for now —
  Task 2 handles `operator-manifests`).
- The entire step named `Package kubectl-cypher for release` (search
  `grep -n "Package kubectl-cypher for release" .github/workflows/release.yml` and remove that
  step's full YAML block, from its `- name:` line to the line before the next `- name:`).
- All six `Upload Release Asset - kubectl-cypher <Platform> <Arch>` steps (Linux AMD64/ARM64,
  Darwin AMD64/ARM64, Windows AMD64/ARM64) — search
  `grep -n "kubectl-cypher" .github/workflows/release.yml` to find each, remove each step's full
  YAML block the same way.

- [ ] **Step 4: Verify**

Run: `grep -rn "kubectl-cypher\|kubectl-plugin" Makefile .github/workflows/release.yml`
Expected: no output.

Run: `find . -iname "*kubectl-cypher*" -not -path "./.git/*"`
Expected: no output.

- [ ] **Step 5: Commit**

```bash
git add -A -- cmd/kubectl-cypher/ .krew/ Makefile .github/workflows/release.yml
git commit -m "chore: remove kubectl plugin and its supporting infrastructure

cmd/kubectl-cypher only exists to be discovered as a kubectl plugin
(binaries named kubectl-<verb>), and the project no longer targets
Kubernetes. The standalone cyphernetes/cyphercloud binary (renamed in
a later task) is the one CLI going forward."
```

---

### Task 2: Delete orphaned operator remnants

**Files:**
- Delete: `cmd/cyphernetes/manifests/` (13 files)
- Delete: `artifacthub-repo.yml`
- Modify: `Makefile` (remove operator Docker/Helm targets)
- Modify: `.github/workflows/release.yml` (remove operator build/push/helm steps)

**Interfaces:**
- Consumes: nothing.
- Produces: nothing.

**Context:** the Kubernetes operator itself (`operator/` directory) was already deleted in a
previous sub-project. These files are what's left over: manifests the deleted `operator` CLI
command used to embed (verified: no `//go:embed` directive anywhere references `manifests/`
anymore, and no Go code references the directory at all), and Helm/ArtifactHub metadata for the
now-nonexistent Helm chart.

- [ ] **Step 1: Delete the orphaned files**

```bash
rm -rf cmd/cyphernetes/manifests/
rm -f artifacthub-repo.yml
```

- [ ] **Step 2: Remove operator targets from the Makefile**

Open `Makefile`. Remove:
- The `docker-build:` and `docker-push:` targets (or whatever they're actually named — search
  `grep -n "operator docker-build\|operator docker-push" Makefile`) that invoke
  `$(MAKE) -C operator docker-build` / `$(MAKE) -C operator docker-push` — these reference the
  deleted `operator/` directory and are already broken.
- Any other target invoking `$(MAKE) -C operator ...` (search `grep -n "\-C operator" Makefile`
  for the complete list — there may be more than the two docker ones, e.g. an
  `operator-manifests` or `operator-test` target).
- Remove any now-dangling references to these targets from `.PHONY:`/`.SILENT:` lines and the
  `help`-style `@echo` descriptions, the same way Task 1 did for the kubectl-plugin targets.

- [ ] **Step 3: Remove operator steps from the release workflow**

Open `.github/workflows/release.yml`. Remove:
- `operator-manifests` from the `make operator-manifests build-all-platforms
  build-kubectl-plugin-all-platforms` line (Task 1 already removed the kubectl-plugin part of
  this line — this step removes what's left besides `build-all-platforms`, which stays).
- The step named `Build and push operator image` (search
  `grep -n "Build and push operator image" .github/workflows/release.yml`), including its
  `IMG: fatliverfreddy/cyphernetes-operator:...` env and the docker build/tag/push commands.
- Any step that packages or pushes the Helm chart (search
  `grep -n "helm package\|helm push\|cyphernetes-operator" .github/workflows/release.yml` for
  the full list — there may be more than one step).

- [ ] **Step 4: Verify**

Run: `grep -rn "operator" Makefile .github/workflows/release.yml`
Expected: no output (or only unrelated false-positive substring matches if any exist — inspect
anything that shows up before concluding it's fine).

Run: `find . -iname "artifacthub-repo.yml" -o -path "*/cmd/cyphernetes/manifests*"`
Expected: no output.

- [ ] **Step 5: Commit**

```bash
git add -A -- cmd/cyphernetes/manifests/ artifacthub-repo.yml Makefile .github/workflows/release.yml
git commit -m "chore: remove orphaned operator remnants

The Kubernetes operator itself was already deleted in a previous
sub-project. This removes what was left behind: the CLI's embedded
operator install manifests (nothing embeds them anymore), Helm/
ArtifactHub metadata for the now-nonexistent chart, and CI steps that
build/push the operator Docker image and Helm chart — already broken
since they reference the deleted operator/ directory."
```

---

### Task 3: Core Go rename — module path, directory, imports

**Files:**
- Modify: `go.mod` (module line)
- Rename (git mv): `cmd/cyphernetes/` → `cmd/cyphercloud/`
- Modify: every Go file importing the module (list below)

**Interfaces:**
- Consumes: nothing from Tasks 1-2 directly, but must run after them so the import-path sweep in
  Step 3 doesn't need to also touch `cmd/kubectl-cypher/main.go` (deleted in Task 1).
- Produces: the module now resolves as `github.com/TrimTechBr/cyphercloud`; every internal
  import reflects that.

- [ ] **Step 1: Rename the module**

Open `go.mod`. Change the first line from:
```
module github.com/avitaltamir/cyphernetes
```
to:
```
module github.com/TrimTechBr/cyphercloud
```

- [ ] **Step 2: Rename the CLI directory**

```bash
git mv cmd/cyphernetes cmd/cyphercloud
```

- [ ] **Step 3: Update every remaining Go import of the old module path**

Run this to see the full list before editing (should be 18 files — the 19 found during design
minus `cmd/kubectl-cypher/main.go`, deleted in Task 1):

```bash
grep -rl "github.com/avitaltamir/cyphernetes" --include="*.go" .
```

Bulk-replace across all of them:

```bash
grep -rl "github.com/avitaltamir/cyphernetes" --include="*.go" . | \
  xargs sed -i 's|github.com/avitaltamir/cyphernetes|github.com/TrimTechBr/cyphercloud|g'
```

- [ ] **Step 4: Update the CLI's displayed name**

In `cmd/cyphercloud/root.go`, find:
```go
	Use:   "cyphernetes",
```
Change to:
```go
	Use:   "cyphercloud",
```

- [ ] **Step 5: Verify**

Run: `grep -rn "github.com/avitaltamir/cyphernetes" --include="*.go" .`
Expected: no output.

Run: `go build ./... 2>&1`
Expected: zero errors.

Run: `go vet ./...`
Expected: clean.

- [ ] **Step 6: Commit**

```bash
git add -A -- go.mod cmd/cyphercloud/ cmd/cyphernetes/ pkg/
git commit -m "refactor: rename module to github.com/TrimTechBr/cyphercloud

Renames the Go module path, moves cmd/cyphernetes to cmd/cyphercloud,
and updates every import and the CLI's displayed name to match."
```

---

### Task 4: Remaining identifier renames

**Files:**
- Modify: `Makefile` (`BINARY_NAME`, remaining `cmd/cyphernetes` path references)
- Modify: `.github/workflows/release.yml` (binary asset names)
- Modify: `web/package.json` (`name` field)
- Modify: `.vscode/launch.json` (program paths)
- Modify: local git remote `origin` URL

**Interfaces:**
- Consumes: Task 3's directory rename (`cmd/cyphercloud/` must already exist).
- Produces: nothing new — this is the last identifier-renaming task.

- [ ] **Step 1: Update the Makefile's binary name and paths**

Open `Makefile`. Change:
```
BINARY_NAME=cyphernetes
```
to:
```
BINARY_NAME=cyphercloud
```

Then find every remaining reference to `cmd/cyphernetes` (search `grep -n "cmd/cyphernetes"
Makefile`) and change each to `cmd/cyphercloud`. Also find every `dist/cyphernetes` reference
(search `grep -n "dist/cyphernetes" Makefile`) and change each to `dist/cyphercloud`.

- [ ] **Step 2: Update the release workflow's binary asset names**

In `.github/workflows/release.yml`, find every `dist/cyphernetes-*` / `cyphernetes-<platform>-<arch>`
asset path/name reference (search `grep -n "cyphernetes-linux\|cyphernetes-darwin\|cyphernetes-windows"
.github/workflows/release.yml`) and rename each occurrence from `cyphernetes-` to `cyphercloud-`
(e.g. `dist/cyphernetes-linux-amd64` → `dist/cyphercloud-linux-amd64`, asset name
`cyphernetes-linux-amd64` → `cyphercloud-linux-amd64`, and the Windows `.exe` variants).

- [ ] **Step 3: Update web/package.json**

In `web/package.json`, change:
```json
  "name": "cyphernetes-web",
```
to:
```json
  "name": "cyphercloud-web",
```

- [ ] **Step 4: Update .vscode/launch.json**

In `.vscode/launch.json`, every `"program": "${workspaceFolder}/cmd/cyphernetes"` entry (there
are 4) becomes `"program": "${workspaceFolder}/cmd/cyphercloud"`.

- [ ] **Step 5: Update the local git remote**

```bash
git remote set-url origin https://github.com/TrimTechBr/cyphercloud.git
```

- [ ] **Step 6: Verify**

Run: `grep -rn "cmd/cyphernetes\|BINARY_NAME=cyphernetes\|dist/cyphernetes" Makefile .github/workflows/release.yml`
Expected: no output.

Run: `grep -n "cyphernetes" web/package.json .vscode/launch.json`
Expected: no output.

Run: `git remote -v`
Expected: `origin` shows `https://github.com/TrimTechBr/cyphercloud.git` for both fetch and push.

- [ ] **Step 7: Commit**

```bash
git add -A -- Makefile .github/workflows/release.yml web/package.json .vscode/launch.json
git commit -m "chore: rename remaining cyphernetes identifiers to cyphercloud

Makefile binary name and paths, release workflow asset names,
web/package.json, and .vscode/launch.json. Also repoints the local
origin remote at the repository's actual current location."
```

(The `git remote set-url` in Step 5 is a local config change, not part of the commit — it has no
file to stage.)

---

### Task 5: Final verification

**Files:** none (verification only).

**Interfaces:** none.

- [ ] **Step 1: Full build**

Run: `go build ./... 2>&1`
Expected: zero errors.

- [ ] **Step 2: Build and run the renamed binary directly**

```bash
cd cmd/cyphercloud && go build -o cyphercloud . && ./cyphercloud --version && ./cyphercloud --help | head -5
cd ../..
rm cmd/cyphercloud/cyphercloud
```

Expected: `--version` output and `--help` output both work without error (the exact version
string doesn't matter — this is confirming the binary builds and runs, not testing version
logic). Remove the built binary afterward so it doesn't get accidentally committed.

- [ ] **Step 3: Full test suite**

Run: `go test ./... 2>&1 | tail -40`
Expected: same passing baseline as before this plan (332 tests across 6 packages).

- [ ] **Step 4: gofmt and vet**

Run: `gofmt -l .` — expected: no new entries beyond the pre-existing CRLF-related ones already
present before this plan started (compare against `git log` if anything looks new).
Run: `go vet ./...` — expected: clean.

- [ ] **Step 5: Repo-wide sweep for anything left behind**

Run: `grep -rn "avitaltamir/cyphernetes" --exclude-dir=.git .`
Expected: no output.

Run: `grep -rin "kubectl-cypher" --exclude-dir=.git .`
Expected: no output (or only matches inside `docs/superpowers/specs/` or
`docs/superpowers/plans/` files, which reference the old name historically/by design as part of
this plan's own documentation — those are fine).

- [ ] **Step 6: If everything is clean, no commit needed for this task** — it's
  verification-only. If any step surfaces a problem, fix it in the file(s) it names, re-run the
  failing step, and commit the fix with a message describing what was missed.
