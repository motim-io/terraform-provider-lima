# Examples Language Compliance Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Translate all 8 `examples/` files to English and add an ASCII-only language guard to the CI `examples` job.

**Architecture:** Text-only change to `examples/*/main.tf` (comments, output descriptions, `message` attributes) — no semantic change. The guard is a grep step in `.github/workflows/ci.yaml` failing on any non-ASCII character in `examples/**/*.tf`, using the portable pattern `LC_ALL=C grep -rn '[^ -~]'` (BSD and GNU grep compatible; `\x` escapes inside bracket expressions are NOT portable).

**Tech Stack:** HCL (examples), GitHub Actions YAML, grep.

**Spec:** `docs/superpowers/specs/2026-12-11-examples-language-design.md`

## Global Constraints

- Conventional Commits (`type(scope): description`), English, no AI trailers.
- `examples/` is user-facing: English only (AGENTS.md).
- Zero semantic change to examples: same resources, same attribute values, same structure — text only.
- `tofu fmt -check` must pass on every example after translation.
- The guard must not disturb the existing `fmt -check` + `validate` steps of the `examples` job.
- Execute in a dedicated worktree per AGENTS.md; finish with `make automation-merge` + `make automation-worktree-remove`.

## Review Focus

- Translation fidelity: every Portuguese line from the audit inventory translated; no semantic drift (resource names, data-source names, attribute values, and ordering untouched).
- No non-ASCII remains in `examples/**/*.tf` (including comments, descriptions, and `message` attributes).
- The guard fails on a synthetic non-ASCII fixture and passes on the translated tree.
- The CI job structure (steps, dev_overrides comment, validate loop) unchanged apart from the added guard step.

---

### Task 1: Translate the 8 examples to English

**Files:**
- Modify: `examples/basic/main.tf`, `examples/data-sources/main.tf`, `examples/disks/main.tf`, `examples/k8s/main.tf`, `examples/mounts/main.tf`, `examples/multi-host/main.tf`, `examples/provisioning/main.tf`, `examples/snapshot/main.tf`

**Interfaces:**
- Consumes: the audit inventory (lines with Portuguese text) in `docs/superpowers/plans/2026-12-10-examples-network-audit.md` (finding 1).
- Produces: 8 fully English example files.

- [ ] **Step 1: Translate every file**

Read each file in full; translate every Portuguese comment, output `description`, and `message` attribute into natural English. Preserve structure, resource/data-source names, attribute values, and ordering exactly. The audit inventory lists the affected lines per file — use it as a checklist, but read each file completely (the inventory may miss lines; e.g. `examples/multi-host/main.tf` has Portuguese on lines the inventory lists as 5, 8, 10, 14, 40, 43–44, 67, 73, 78 but the header block starts at line 1).

- [ ] **Step 2: Verify no non-ASCII remains**

Run: `LC_ALL=C grep -rn '[^ -~]' examples/ --include='*.tf'`
Expected: no output, exit code 1 (grep found nothing).

- [ ] **Step 3: Verify formatting**

Run: `for dir in examples/*/; do tofu -chdir="$dir" fmt -check || exit 1; done`
Expected: all pass (no output). If `tofu` is unavailable locally, note it and leave formatting validation to CI.

- [ ] **Step 4: Verify validation (if the environment allows)**

With the provider built (`make build`) and dev_overrides configured as in the CI `examples` job, run `tofu validate` per example dir. If the local environment cannot run tofu, note it and leave validation to CI.

- [ ] **Step 5: Commit**

```bash
git add examples/
git commit -m "docs(examples): translate comments and descriptions to english"
```

---

### Task 2: CI language guard

**Files:**
- Modify: `.github/workflows/ci.yaml` (`examples` job)

**Interfaces:**
- Consumes: the ASCII-only rule from the spec (portable grep pattern).
- Produces: a guard step failing the `examples` job on any non-ASCII character in `examples/**/*.tf`.

- [ ] **Step 1: Add the guard step**

Add a step to the `examples` job, before the "Validate examples" step, named "Language guard (English-only examples)". It runs the portable grep and fails with a clear message pointing at the English-only rule (AGENTS.md):

```yaml
      - name: Language guard (English-only examples)
        run: |
          if LC_ALL=C grep -rn '[^ -~]' examples/ --include='*.tf'; then
            echo "::error::Non-ASCII characters found in examples — user-facing docs must be English (AGENTS.md)."
            exit 1
          fi
```

- [ ] **Step 2: Verify the guard logic**

Run the guard command against the translated tree: expected pass (exit 1 from grep, step succeeds). Then create a temporary fixture with a non-ASCII character (e.g. `examples/basic/tmp-guard-fixture.tf` containing `# çãõ`), run the guard command: expected fail (grep exits 0, listing the fixture). Remove the fixture and re-verify pass.

- [ ] **Step 3: Commit**

```bash
git add .github/workflows/ci.yaml
git commit -m "ci(examples): add ascii-only language guard"
```