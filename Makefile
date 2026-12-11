BINARY := terraform-provider-lima
VERSION := 0.1.0
HOSTNAME := motim
ADDRESS := registry.opentofu.org/$(HOSTNAME)/lima
TARGET := $(shell go env GOOS)_$(shell go env GOARCH)
INSTALL_DIR := $(HOME)/.local/share/opentofu/plugins/$(ADDRESS)/$(VERSION)/$(TARGET)

.PHONY: build
build:
	go build -ldflags "-X main.version=$(VERSION)" -o bin/$(BINARY) .

.PHONY: lint
lint:
	@out=$$(gofmt -l $$(git ls-files '*.go')); \
	if [ -n "$$out" ]; then \
		echo "gofmt: unformatted files (run make fix):"; \
		echo "$$out"; \
		exit 1; \
	fi
	golangci-lint run ./...

# Vulnerability scanning is a separate concern from lint (style/quality
# gating), so it gets its own target instead of being folded into lint.
.PHONY: vulncheck
vulncheck: ## Scan for known vulnerabilities (govulncheck)
	@govulncheck ./...

.PHONY: fix
fix:
	go mod tidy
	gofmt -w .
	golangci-lint run ./... --fix

.PHONY: docs
docs: ## Regenerate docs/ from templates/ and the provider schema
	@# docs/ is generated; templates/ is the source.
	@#
	@# The split matters: the attribute reference comes from the schema, so a
	@# description can no longer drift from the code, while the narrative
	@# sections — usage, provider configuration, the snapshot support caveat —
	@# stay hand-written in templates/, because no generator derives reasoning
	@# from a schema.
	@#
	@# tfplugindocs is pinned as a tool dependency in go.mod, so this runs the
	@# same version everywhere and its checksum is in go.sum.
	@#
	@# cmd/docgen then injects the schema-derived mutability table into every
	@# page, so docs/ stays fully generated end to end.
	go tool tfplugindocs generate --provider-name lima
	go run ./cmd/docgen

.PHONY: docs-check
docs-check: ## Fail if docs/ is not what templates/ and the schema produce
	@# The anti-drift gate: a schema description change nobody regenerated,
	@# or a hand edit to docs/, stops the build instead of shipping.
	@#
	@# Deliberately compares docs/ against a fresh regeneration rather than
	@# against git. A `git diff` gate conflates two different things — "docs are
	@# stale" and "docs are correctly regenerated but not yet committed" — so it
	@# fails on a developer's working tree in the middle of exactly the change
	@# that fixes it. Snapshot-and-compare answers only the question asked, in
	@# any git state, including a dirty tree or a detached HEAD in CI.
	@set -e; \
	before="$$(mktemp -d)"; \
	trap 'rm -rf "$$before"' EXIT; \
	cp -R docs/. "$$before/"; \
	$(MAKE) --no-print-directory docs >/dev/null; \
	if ! diff -r -u "$$before" docs >/tmp/docs-drift.diff 2>&1; then \
		echo "docs/ is not what templates/ and the schema produce:"; \
		echo; \
		cat /tmp/docs-drift.diff; \
		echo; \
		echo "Run 'make docs' and commit the result. Do not edit docs/ by hand;"; \
		echo "edit the matching file under templates/."; \
		exit 1; \
	fi; \
	echo "docs/ is up to date"; \
	rm -f /tmp/docs-drift.diff

# Local Terraform/OpenTofu compatibility matrix: validates examples/*/ against
# every CLI version pinned in scripts/compat-versions.txt using dev_overrides
# (no init, ever). compat-update is informational only: it prints the latest
# stable releases next to the pinned versions and never edits the versions file.
.PHONY: compat
compat: ## Validate examples against pinned Terraform/OpenTofu versions
	@bash scripts/compat.sh

.PHONY: compat-update
compat-update: ## Show latest stable Terraform/OpenTofu vs the pinned versions
	@set -e; \
	versions_file=scripts/compat-versions.txt; \
	[ -f "$$versions_file" ] || { echo "compat-update: missing versions file: $$versions_file" >&2; exit 1; }; \
	tofu_latest=$$(curl -s https://api.github.com/repos/opentofu/opentofu/releases/latest | grep '"tag_name"' | head -1 | sed 's/.*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/' | sed 's/^v//'); \
	tf_latest=$$(curl -s https://api.github.com/repos/hashicorp/terraform/releases/latest | grep '"tag_name"' | head -1 | sed 's/.*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/' | sed 's/^v//'); \
	tofu_pinned=$$(grep '^tofu ' "$$versions_file" | sed 's/^tofu //' | paste -sd ' ' -); \
	tf_pinned=$$(grep '^terraform ' "$$versions_file" | sed 's/^terraform //' | paste -sd ' ' -); \
	echo "compat-update: latest stable releases vs pinned versions"; \
	echo "  informational only - edit $$versions_file to change the pins"; \
	echo; \
	echo "opentofu/opentofu:"; \
	echo "  latest: $${tofu_latest:-<unavailable>}"; \
	echo "  pinned: $${tofu_pinned:-<none>}"; \
	echo; \
	echo "hashicorp/terraform:"; \
	echo "  latest: $${tf_latest:-<unavailable>}"; \
	echo "  pinned: $${tf_pinned:-<none>}"

.PHONY: update-go
update-go:
	go get -u ./...

.PHONY: update-mise
update-mise:
	mise trust ./mise.toml
	mise upgrade

.PHONY: update-brew
update-brew:
	brew bundle install

.PHONY: update
update: update-brew update-mise update-go

.PHONY: version-sync-go
version-sync-go:
	@V=$$(mise current go 2>/dev/null || go env GOVERSION | sed 's/^go//'); \
	if [ -n "$$V" ]; then \
		sed -i '' "s/^go .*/go $$V/" go.mod; \
		sed -i '' "s/^go = .*/go = \"$$V\"/" mise.toml; \
		echo "go.mod and mise.toml pinned to go $$V"; \
	else \
		echo "version-sync-go: could not determine Go version"; exit 1; \
	fi

.PHONY: version-sync-lima
version-sync-lima:
	@V=$$(limactl --version 2>/dev/null | grep -oE '[0-9]+\.[0-9]+\.[0-9]+' | head -1); \
	if [ -n "$$V" ]; then \
		sed -i '' "s/maxTestedLimactlVersion = \".*\"/maxTestedLimactlVersion = \"$$V\"/" internal/lima/consts.go; \
		echo "maxTestedLimactlVersion -> $$V"; \
	else \
		echo "version-sync-lima: could not determine Lima version"; exit 1; \
	fi

.PHONY: version-sync-submodules
version-sync-submodules:
	git submodule update --init external/lima-source external/reference-provider
	@cd external/lima-source && git fetch --tags 2>/dev/null || true; \
	V=$$(limactl --version 2>/dev/null | grep -oE '[0-9]+\.[0-9]+\.[0-9]+' | head -1); \
	if [ -n "$$V" ] && git rev-parse -q --verify "refs/tags/v$$V" >/dev/null 2>&1; then git checkout "v$$V"; fi
	@cd external/reference-provider && git fetch --tags 2>/dev/null || true; \
	T=$$(git tag -l | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$$' | sort -V | tail -1); \
	if [ -n "$$T" ]; then git checkout "$$T"; fi
	git add external/lima-source external/reference-provider

.PHONY: version-sync
version-sync: version-sync-go version-sync-lima version-sync-submodules

# --- Automation: worktree-based jobs ---
# All automation-* targets run from the main repo checkout, which must stay on
# the dev branch. master is protected: it never receives direct edits or local
# merges (only remote PRs). Each job works in a dedicated worktree on a
# dedicated branch based on dev, merges back into dev, then cleans up.
# Worktrees always live under .worktrees/ inside the project folder - never at
# the repo root or outside the project. AUTOMATION_WORKTREE is the worktree
# NAME (no slashes); every target resolves it to .worktrees/<name> via
# AUTOMATION_WORKTREE_PATH.
# Per-job overrides: AUTOMATION_WORKTREE (name), AUTOMATION_BRANCH (required
# by automation-worktree-add), AUTOMATION_COMMIT_MSG, AUTOMATION_BASE.
# Project operations inside the worktree are invoked as
# make -C $(AUTOMATION_WORKTREE_PATH) <target>.
AUTOMATION_WORKTREE ?= automation-tf-lima-update
AUTOMATION_WORKTREE_DIR ?= .worktrees
AUTOMATION_WORKTREE_PATH = $(AUTOMATION_WORKTREE_DIR)/$(AUTOMATION_WORKTREE)
AUTOMATION_BASE ?= dev
AUTOMATION_COMMIT_MSG ?= chore(repo): automation update

.PHONY: automation-worktree-clean
automation-worktree-clean:
	@B=$$(git -C $(AUTOMATION_WORKTREE_PATH) branch --show-current 2>/dev/null); \
	git worktree remove --force $(AUTOMATION_WORKTREE_PATH) 2>/dev/null || true; \
	if [ -n "$$B" ]; then git branch -D $$B 2>/dev/null || true; fi

.PHONY: automation-worktree-add
automation-worktree-add:
	@if [ -z "$(AUTOMATION_BRANCH)" ]; then \
		echo "automation-worktree-add: AUTOMATION_BRANCH is required"; exit 1; \
	fi; \
	case "$(AUTOMATION_WORKTREE)" in \
		""|*/*) echo "automation-worktree-add: AUTOMATION_WORKTREE must be a plain name (no slashes, not empty); worktrees are always created under $(AUTOMATION_WORKTREE_DIR)/"; exit 1;; \
	esac; \
	git rev-parse --verify $(AUTOMATION_BASE) >/dev/null 2>&1 || { \
		echo "automation-worktree-add: base branch $(AUTOMATION_BASE) not found"; exit 1; }; \
	git worktree add -b $(AUTOMATION_BRANCH) $(AUTOMATION_WORKTREE_PATH) $(AUTOMATION_BASE)

.PHONY: automation-commit
automation-commit:
	@git -C $(AUTOMATION_WORKTREE_PATH) add -A
	@if git -C $(AUTOMATION_WORKTREE_PATH) diff --cached --quiet; then \
		echo "automation-commit: nothing to commit"; \
	else \
		git -C $(AUTOMATION_WORKTREE_PATH) commit -m "$(AUTOMATION_COMMIT_MSG)"; \
	fi

.PHONY: automation-merge
automation-merge:
	@B=$$(git -C $(AUTOMATION_WORKTREE_PATH) branch --show-current 2>/dev/null); \
	if [ -z "$$B" ]; then \
		echo "automation-merge: worktree $(AUTOMATION_WORKTREE_PATH) not found"; exit 1; \
	fi; \
	git checkout $(AUTOMATION_BASE); \
	git merge --no-edit $$B

.PHONY: automation-sync-main
automation-sync-main:
	git submodule update --init --recursive

.PHONY: automation-worktree-remove
automation-worktree-remove:
	@B=$$(git -C $(AUTOMATION_WORKTREE_PATH) branch --show-current 2>/dev/null); \
	git worktree remove --force $(AUTOMATION_WORKTREE_PATH); \
	if [ -n "$$B" ]; then git branch -D $$B; fi

.PHONY: test_unit
test_unit: clean_coverage
	TF_TEST_TARGET=unit go test -race -coverprofile .coverage.out ./internal/... -v

.PHONY: test_acc
test_acc: clean_coverage clean_lima
	TF_TEST_TARGET=acc go test -race -coverprofile .coverage.out ./internal/... -v -failfast -timeout 10m

.PHONY: test
test: clean_coverage clean_lima
	go test -race -coverprofile .coverage.out ./internal/... -v -failfast -timeout 10m

.PHONY: coverage_view
coverage_view:
	go tool cover -html=.coverage.out

.PHONY: install
install: build
	mkdir -p $(INSTALL_DIR)
	cp bin/$(BINARY) $(INSTALL_DIR)/$(BINARY)

.PHONY: uninstall
uninstall: clean
	rm $(INSTALL_DIR)/$(BINARY)

.PHONY: clean_lima
clean_lima:
	limactl list --json | jq -r '.name | select(startswith("tf-lima-"))' | xargs -I {} limactl delete -f {}
	limactl disk list --json | jq -r '.name | select(startswith("tf-lima-"))' | xargs -I {} limactl disk delete -f {}
	limactl network list --json | jq -r '.name | select(startswith("tf-lima-"))' | xargs -I {} limactl network delete -f {}

.PHONY: clean_bin
clean_bin: 
	rm -rf bin

.PHONY: clean_coverage
clean_coverage:
	rm -rf *.out 
	rm -fr coverage_* 
	rm -fr coverage.*
	rm -fr .*.out

.PHONY: clean_misc
clean_misc:
	rm -fr *.test

.PHONY: clean_cache
clean_cache:
	go clean -testcache

.PHONY: clean
clean: clean_bin clean_lima clean_coverage clean_cache clean_misc

# --- Inspect: list tf-lima-* resources via limactl JSON output (jq) ---
# Uses the same JSON forms the provider decodes (list / disk list / network
# list --json, one JSON object per line); never parses the human-oriented
# table. Requires jq (see Brewfile).

.PHONY: inspect_instance
inspect_instance:
	limactl list --json | jq -r 'select(.name | startswith("tf-lima-")) | .name'

.PHONY: inspect_disk
inspect_disk:
	limactl disk list --json | jq -r 'select(.name | startswith("tf-lima-")) | .name'

.PHONY: inspect_network
inspect_network:
	limactl network list --json | jq -r 'select(.name | startswith("tf-lima-")) | .name'

.PHONY: inspect
inspect: inspect_instance inspect_disk inspect_network

.PHONY: cloc
cloc:
	printf "Go Test\n    filter remove_matches ^\s*//\n    filter call_regexp_common C\n    extension go_test_custom\n    3rd_gen_scale 2.50\n" > /tmp/cloc_def.txt && \
	cloc --quiet --vcs=git --read-lang-def=/tmp/cloc_def.txt --match-f='_test\.go$$' --force-lang="Go Test,go" --report-file=/tmp/cloc_t.txt . && \
	cloc --quiet --vcs=git --not-match-f='_test\.go$$' --report-file=/tmp/cloc_p.txt . && \
	cloc --quiet --read-lang-def=/tmp/cloc_def.txt --sum-reports /tmp/cloc_p.txt /tmp/cloc_t.txt && \
	rm -f /tmp/cloc_*
