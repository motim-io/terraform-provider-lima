# Design: Gateway-less network acceptance coverage

Date: 2026-12-11
Status: approved (operator, 2026-12-11)
Roadmap: Next → Gateway-less network acceptance coverage

## Intent

The 2026-12-10 examples/network audit (finding 2) confirmed
`lima_network.gateway` is schema-optional but mandatory for `user-v2` (the
default), `host`, and `shared` modes — the provider's `ValidateConfig` and
the Lima CLI both reject a missing gateway there — and only `bridged`
creates without one (requiring `interface`). The provider's plan-time rules
are fully unit-tested (`TestNetworkModeValidation` pins every combination),
but no acceptance test covers a gateway-less network: there is no
operational evidence that the bridged-without-gateway path actually works
through the service layer. The ROADMAP item: add one acceptance test and
document the mode/gateway matrix.

A hermetic probe on 2026-12-11 (temporary `LIMA_HOME`, limactl 2.3.1)
confirmed `limactl network create --mode=bridged --interface=en0` succeeds
with no gateway (exit 0; the network lists with an empty gateway). Network
creation is config-level in Lima — no host-level bridge is touched until a
VM attaches — so the acceptance test is safe and hermetic.

## Goals

- An acceptance test creating a bridged network without a gateway (with
  `interface`) through the service layer, verifying the live state, with
  cleanup registered.
- The mode×gateway matrix documented in the `mode`, `gateway`, and
  `interface` schema descriptions — the single source of truth that flows
  into the generated docs via tfplugindocs.

## Non-goals

- Negative acceptance tests: the provider's plan-time rejection of
  gateway-less `user-v2`/`host`/`shared` is unit-tested, and the Lima CLI
  rejection was probed by the audit.
- VMs attached to the network (network-level coverage; VM-on-network is
  covered by `TestAccNetworkIsolation`).
- Any validation behavior change — the rules stay exactly as they are.

## Constraints

- Acceptance tests live in `internal/lima` (`package lima_test`), skip
  gracefully via `helpers.SkipTestAcc(t)`, bind to a private `LIMA_HOME`
  through `accService(t)`, and register cleanup immediately after creation
  (`registerNetworkCleanup`).
- Every host command bounded (liveness guard, operator rule).
- Schema descriptions flow into `docs/resources/network.md`; `make docs`
  must regenerate and `make docs-check` must pass.
- `make test_unit` green (description text changes must not break the
  docs-accuracy tests); `make lint` green.

## Approaches considered

- **A — positive bridged acceptance test + matrix in schema descriptions
  (recommended, operator approved):** fills the operational-evidence gap
  the audit identified; docs derive from the schema single source,
  consistent with the docs-accuracy machinery.
- **B — negative acceptance test only:** does not fill the identified gap
  (bridged-without-gateway has no operational evidence); the negative path
  is already covered by unit tests and the audit probe.
- **C — matrix in a hand-written template section:** drift risk — exactly
  what the docs-accuracy work automated away.

## Design

- New acceptance test in `internal/lima/service_acc_test.go` (alongside the
  other network tests): create `tf-lima-network-<suffix>` with mode
  `bridged`, empty gateway, interface `en0` (matches Lima's own default
  bridged network, `fillDefaults`) via `Service.CreateNetwork`; verify via
  `ListNetwork` (mode `bridged`, gateway empty, interface `en0`); cleanup
  registered before any assertion.
- Schema description enrichment in `internal/provider/resource_network.go`:
  `mode` states which modes require `gateway` vs `interface`; `gateway`
  states required-for/rejected-for; `interface` states required-for-bridged/
  rejected-elsewhere. Regenerate docs (`make docs`); `docs-check` gates.

## Left to the builder

- Interface choice hardening (en0 vs detection) — en0 recommended (Lima's
  own default; macOS hosts standardly have it).
- Exact description wording and doc regeneration verification.
- Whether the test asserts the full live model or just the gateway/mode/
  interface fields.