# Gateway-less Network Acceptance Coverage Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add an acceptance test proving a bridged network can be created without a gateway through the service layer, and document the mode×gateway matrix in the schema descriptions.

**Architecture:** The acceptance test lives in `internal/lima` (`package lima_test`) using the hermetic `accService(t)` pattern (private LIMA_HOME, cleanup registered immediately after creation). The matrix documentation enriches the `mode`/`gateway`/`interface` schema descriptions in `internal/provider/resource_network.go`; tfplugindocs flows them into `docs/resources/network.md`. No validation behavior change — `validateNetworkModeCombination` stays exactly as it is.

**Tech Stack:** Go 1.27.4, terraform-plugin-framework, existing acceptance-test helpers (`accService`, `registerNetworkCleanup`, `helpers.SkipTestAcc`), tfplugindocs.

**Spec:** `docs/superpowers/specs/2026-12-11-gateway-less-network-design.md`

## Global Constraints

- Conventional Commits (`type(scope): description`), English, no AI trailers.
- `//nolint:` prohibited; do not edit `.golangci.yaml`.
- Acceptance tests: hermetic LIMA_HOME via `accService(t)`; cleanup registered before any assertion; every host command bounded (liveness guard).
- `make test_unit` green; `make lint` green; `make docs-check` green after regenerating docs.
- No validation behavior change — the rules in `validateNetworkModeCombination` stay exactly as they are.
- Execute in a dedicated worktree per AGENTS.md; finish with `make automation-merge` + `make automation-worktree-remove`.

## Review Focus

- The test must prove the gateway-less path end-to-end: create with empty gateway + interface, then verify the live network lists with mode `bridged`, empty gateway, and the interface.
- Cleanup registered immediately after creation (never leaks a network); skip via `helpers.SkipTestAcc(t)`; bounded timeouts.
- Interface `en0` matches Lima's own default bridged network (`fillDefaults`); the test comment should say so.
- Schema descriptions must state the complete matrix (required-for/rejected-for per mode) and match `validateNetworkModeCombination`'s actual rules — a description that contradicts the code is worse than none.
- `make docs` regenerates `docs/resources/network.md`; `docs-check` passes; the docs-accuracy tests still pass (descriptions are not part of the mutability table, but verify).

---

### Task 1: Bridged gateway-less acceptance test

**Files:**
- Modify: `internal/lima/service_acc_test.go` (alongside the other network acceptance tests, e.g. after `TestAccServiceDeleteNetworkKeyedLock`)

**Interfaces:**
- Consumes: `accService(t)`, `registerNetworkCleanup(t, svc, &name)`, `helpers.SkipTestAcc(t)`, `randomSuffix()`, `Service.CreateNetwork(ctx, name, mode, gateway, iface)`, `Service.ListNetwork(ctx, name)`, `lima.NetworkModeCreateBridged`.
- Produces: `TestAccNetworkBridgedWithoutGateway`.

- [ ] **Step 1: Write the test**

Follow the `TestAccServiceDeleteNetworkKeyedLock` pattern (skip, parallel, `accService(t)`, `tf-lima-network-` + `randomSuffix()`, create, register cleanup immediately). Then:

```go
// TestAccNetworkBridgedWithoutGateway proves the only gateway-less mode
// works end-to-end: bridged requires an interface and rejects a gateway
// (validateNetworkModeCombination), and Lima accepts the create with no
// gateway. en0 matches Lima's own default bridged network (fillDefaults).
func TestAccNetworkBridgedWithoutGateway(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	networkName := "tf-lima-network-" + randomSuffix()

	err := svc.CreateNetwork(t.Context(), networkName, lima.NetworkModeCreateBridged, "", "en0")
	if err != nil {
		t.Fatalf("CreateNetwork() bridged without gateway error = %v", err)
	}

	// Register cleanup immediately — the body then checks the live state.
	registerNetworkCleanup(t, svc, &networkName)

	net, err := svc.ListNetwork(t.Context(), networkName)
	if err != nil {
		t.Fatalf("ListNetwork() error = %v", err)
	}

	if net.Mode != lima.NetworkModeCreateBridged {
		t.Errorf("ListNetwork() mode = %q, want %q", net.Mode, lima.NetworkModeCreateBridged)
	}

	if net.Gateway != "" {
		t.Errorf("ListNetwork() gateway = %q, want empty", net.Gateway)
	}

	if net.Interface != "en0" {
		t.Errorf("ListNetwork() interface = %q, want %q", net.Interface, "en0")
	}
}
```

The sketch matches the real `domain.Network` struct (`internal/domain/types.go:124`: `Name string`, `Mode NetworkCreateMode`, `Gateway string`, `Netmask string`, `Interface string`); `lima.NetworkModeCreateBridged` aliases the domain constant (`internal/lima/types.go:160`). Verify `ListNetwork` returns this type before writing.

- [ ] **Step 2: Verify it skips cleanly in the unit suite**

Run: `TF_TEST_TARGET=unit go test ./internal/lima -run TestAccNetworkBridgedWithoutGateway -v`
Expected: SKIP (`helpers.SkipTestAcc`).

- [ ] **Step 3: Run the acceptance test for real**

Run: `TF_TEST_TARGET=acc go test ./internal/lima -run TestAccNetworkBridgedWithoutGateway -v -timeout 5m`
Expected: PASS (bridged creation is config-level; no VM is booted). If the host lacks `en0` or Lima refuses bridged, the test must fail loudly with the limactl error — do not weaken the assertion; report the environment condition instead.

- [ ] **Step 4: Commit**

```bash
git add internal/lima/service_acc_test.go
git commit -m "test(lima): cover bridged network creation without gateway"
```

---

### Task 2: Document the mode×gateway matrix in schema descriptions

**Files:**
- Modify: `internal/provider/resource_network.go` (`attrMode`, `attrGateway`, `attrInterface` descriptions)
- Modify: `docs/resources/network.md` (regenerated)

**Interfaces:**
- Consumes: the rules in `validateNetworkModeCombination` (the source of truth).
- Produces: enriched schema descriptions; regenerated docs page.

- [ ] **Step 1: Enrich the descriptions**

Update the three descriptions so they state the complete matrix, matching `validateNetworkModeCombination` exactly. Draft wording (adjust to fit the existing style):

- `mode`: "Networking mode (`user-v2`, `host`, `shared`, `bridged`). Defaults to `user-v2`. `user-v2`, `host`, and `shared` require `gateway`; `bridged` requires `interface` and rejects `gateway`."
- `gateway`: "Gateway, e.g. `192.168.42.1/24`. Required for `user-v2`, `host`, and `shared` modes; rejected for `bridged`."
- `interface`: "Interface for bridged mode. Required for `bridged`; rejected for every other mode."

- [ ] **Step 2: Regenerate docs and verify**

Run: `make docs && make docs-check`
Expected: `docs-check` passes; `git diff docs/resources/network.md` shows the matrix text on the three attributes.

- [ ] **Step 3: Full gates**

Run: `make test_unit && make lint`
Expected: green (the docs-accuracy tests cover mutability tables, attribute coverage, and defaults — description text is not part of them, but verify nothing else pins the old strings).

- [ ] **Step 4: Commit**

```bash
git add internal/provider/resource_network.go docs/resources/network.md
git commit -m "docs(provider): document network mode gateway matrix"
```