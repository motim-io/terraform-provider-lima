# Terraform/OpenTofu Compatibility Matrix Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Validate the provider against a pinned set of OpenTofu and Terraform CLI versions locally, with a dormant CI matrix workflow ready for publication.

**Architecture:** A shell script downloads pinned CLI binaries (cached under `.cache/compat/`), builds the provider once, and runs `fmt -check` + `validate` over `examples/` per CLI version via `dev_overrides` (no init — validate resolves the schema from the dev override, as the `examples` CI job does). A make target wraps it; a dormant GitHub Actions workflow reuses the script.

**Tech Stack:** Bash, Go 1.27.4 (provider build), OpenTofu/Terraform release binaries, GitHub Actions (dormant).

**Spec:** `docs/superpowers/specs/2026-12-10-compatibility-matrix-design.md`

**Pinned versions (resolved 2026-12-10, policy = latest stable + previous minor):** OpenTofu `1.13.11`, `1.12.13`; Terraform `1.17.3`, `1.16.7`.

## Global Constraints

- Conventional Commits (`type(scope): description`), English, no AI trailers.
- `dev_overrides` mode: NEVER run `tofu init`/`terraform init` — init fails for a provider not published in a registry; `validate` resolves the schema from the dev override without it.
- CLI binaries from official release endpoints only.
- `.cache/` is gitignored (verified) — the download cache stays local.
- `scripts/` is currently gitignored by the inverted whitelist (verified: `*` excludes the directory and `!*.sh` cannot re-include files inside an excluded directory) — Task 1 adds the whitelist entry following the existing `!examples/` pattern.
- New shell code: `make lint` unaffected (Go-only); the script is verified by running it (Task 1 Step 3).
- Execute in a dedicated worktree per AGENTS.md; finish with `make automation-merge` + `make automation-worktree-remove`.

## Review Focus

- Any failing version must fail the whole run (non-zero exit) — a silently green matrix is worse than none.
- Platform binary selection: `darwin_arm64` on the dev host, `linux_amd64` in CI — a wrong-arch download fails obscurely.
- Cache integrity: download to a `.part` file then move — a re-run must never serve a partial download.
- The dormant workflow must not interact with the live `ci.yaml` (separate file, separate concurrency group).
- No `init` anywhere in the script or workflow (dev_overrides requirement above).

---

### Task 1: versions file + compat script

**Files:**
- Modify: `.gitignore` (add `!scripts/` + `!scripts/**/` after the `!templates/` block, matching the existing directory-whitelist pattern)
- Create: `scripts/compat-versions.txt`
- Create: `scripts/compat.sh`

**Interfaces:**
- Consumes: `make build` (produces `bin/terraform-provider-lima`), `examples/*/`.
- Produces: `scripts/compat.sh` (executable; runs the full matrix, exit 0 = all pass, 1 = any failure); `scripts/compat-versions.txt` (one `tool version` pair per line: `tofu 1.13.11`, `tofu 1.12.13`, `terraform 1.17.3`, `terraform 1.16.7`).

- [ ] **Step 1: Add the `scripts/` whitelist entry to `.gitignore`**

After the `!templates/` / `!templates/**/` lines add:

```
!scripts/
!scripts/**/
```

Verify: `git check-ignore scripts/compat.sh` exits non-zero (not ignored).

- [ ] **Step 2: Write `scripts/compat-versions.txt`**

```
tofu 1.13.11
tofu 1.12.13
terraform 1.17.3
terraform 1.16.7
```

- [ ] **Step 3: Write `scripts/compat.sh`**

Behavior (pinned):

1. `set -euo pipefail`; repo root = script dir's parent.
2. Platform detection: `uname -s`/`uname -m` → `darwin_arm64`, `darwin_amd64`, `linux_amd64`, `linux_arm64`; error out on unknown combos.
3. For each line of `scripts/compat-versions.txt`: resolve the binary under `.cache/compat/<version>/` — download only when missing, to a `.part` file then `mv` (cache integrity). URLs: OpenTofu `https://github.com/opentofu/opentofu/releases/download/v<V>/tofu_<V>_<PLATFORM>.tar.gz`; Terraform `https://releases.hashicorp.com/terraform/<V>/terraform_<V>_<PLATFORM>.zip`. Extract with `tar`/`unzip` into the cache dir.
4. `make build` once (provider into `bin/`).
5. Write a temp `terraform.rc` with `provider_installation { dev_overrides { "motim/lima" = "<repo>/bin" } direct {} }` and export `TF_CLI_CONFIG_FILE` (same shape as the `examples` CI job). No `init`, ever.
6. For each version × each `examples/*/` dir: run `<cli> -chdir=<dir> fmt -check` then `<cli> -chdir=<dir> validate`; record PASS/FAIL.
7. Print a matrix report (version × example dir); exit 1 if any cell failed.

- [ ] **Step 4: Run it and verify the report**

Run: `bash scripts/compat.sh`
Expected: report with 4 versions × every example dir, all PASS, exit 0. (First run downloads ~4 CLI archives; subsequent runs reuse `.cache/compat/`.)

- [ ] **Step 5: Commit**

```bash
git add .gitignore scripts/compat-versions.txt scripts/compat.sh
git commit -m "feat(repo): add local Terraform/OpenTofu compatibility matrix script"
```

---

### Task 2: make targets

**Files:**
- Modify: `Makefile` (new `compat` and `compat-update` targets near `docs`)

**Interfaces:**
- Consumes: `scripts/compat.sh`, `scripts/compat-versions.txt`.
- Produces: `make compat` (runs the script); `make compat-update` (prints latest vs pinned — the operator edits the versions file).

- [ ] **Step 1: Add the targets**

```make
.PHONY: compat
compat: ## Validate examples against pinned Terraform/OpenTofu versions
	@bash scripts/compat.sh

.PHONY: compat-update
compat-update: ## Show latest stable Terraform/OpenTofu vs the pinned versions
```

`compat-update` body: `curl -s https://api.github.com/repos/opentofu/opentofu/releases/latest` and `.../repos/hashicorp/terraform/releases/latest`, extract `tag_name` with `grep`/`sed` (no jq dependency), print pinned vs latest per tool. Informational only — it never edits the versions file.

- [ ] **Step 2: Verify**

Run: `make compat` → exit 0 (reuses cache). Run: `make compat-update` → prints latest tags for both tools.

- [ ] **Step 3: Commit**

```bash
git add Makefile
git commit -m "feat(make): add compat and compat-update targets"
```

---

### Task 3: dormant CI matrix workflow

**Files:**
- Create: `.github/workflows/compat.yaml`

**Interfaces:**
- Consumes: `scripts/compat.sh`, `scripts/compat-versions.txt` (single source of truth — the workflow reads the file, no duplicated version list).
- Produces: dormant workflow (repository not on GitHub; activates automatically on publication).

- [ ] **Step 1: Write the workflow**

Structure (pinned): `name: compatibility`; triggers `pull_request` + `workflow_dispatch`; `permissions: contents: read`; `concurrency: group: compat-${{ github.ref }}, cancel-in-progress: true`. Job 1 `matrix`: reads `scripts/compat-versions.txt`, emits the version list as JSON via `$GITHUB_OUTPUT`. Job 2 `validate`: `needs: matrix`, `strategy.matrix` from that JSON (`fromJSON`), `runs-on: ubuntu-latest`, `actions/setup-go@v6` with `go-version-file: go.mod`, runs `bash scripts/compat.sh` (the script downloads `linux_amd64` binaries and builds the provider itself). Comments note the workflow is dormant until the repository is live on GitHub.

- [ ] **Step 2: Verify**

Run: `python3 -c "import yaml,sys; yaml.safe_load(open('.github/workflows/compat.yaml'))"` → no error. Structural review against `ci.yaml` conventions (permissions, concurrency, pinned action versions).

- [ ] **Step 3: Commit**

```bash
git add .github/workflows/compat.yaml
git commit -m "ci(repo): add dormant compatibility matrix workflow"
```