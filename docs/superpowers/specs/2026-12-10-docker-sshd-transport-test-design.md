# Design: Docker sshd transport-integration test — local execution

Date: 2026-12-10
Status: proposed
Roadmap: Later → Multi-host follow-ups

## Intent

The remote-ssh-hosts work designed an optional defense-in-depth test: a
Docker container running sshd plus a stub `limactl`, exercised over real SSH
to validate quoting/exit-code/PATH behavior against a real shell (Task 17 of
`docs/superpowers/plans/2026-12-07-remote-ssh-hosts.md`). It was skipped
because Docker was absent on the dev host. Docker can be provided locally via
Lima/Colima, so the test can run here — no CI, no GitHub required.

## Goals

- Land `internal/lima/ssh_transport_docker_test.go` exactly as designed in
  Task 17: guard (`docker` LookPath + `docker info` ping, clean `t.Skip`),
  alpine+openssh container, ephemeral ed25519 keypair, stub `limactl`, real
  ssh with `known_hosts` pre-populated via `ssh-keyscan`, assertions (stub
  JSON round-trip, an arg with space + single quote round-trips, stub exit
  code passthrough as `CommandError` not `ErrSSHTransport`, wrong port →
  `ErrSSHTransport`), teardown in `t.Cleanup`.
- Local Docker runtime: **Colima** (Lima-based — dogfooding the project's
  own tooling) as the chosen provider, with a short runbook for starting it.
- The test never fails the suite without Docker (clean skip) —
  `make test_unit` stays green on any host.

## Non-goals

- CI wiring: when the repository goes live, the ubuntu runner has Docker and
  the guard passes — the test runs automatically, nothing extra to build.
- Podman/Docker Desktop support (Colima chosen; the guard is docker-CLI-based
  so others would work too, untested).
- Real Lima inside the container (limactl is stubbed by design — nested Lima
  cannot run).

## Constraints

- Container image pull + sshd startup add runtime; keep wall time bounded
  (short timeouts, one container).
- The original plan's friction budget still applies: if infrastructure
  friction exceeds ~1 hour of build time, stop and note it — the unit
  fake-ssh suite remains the approved workhorse.
- On CI (ubuntu unit job) Docker is absent, so the skip path is the default
  there — it must be exercised and clean.

## Approaches considered

- **A — land Task 17 as designed + Colima runbook (recommended):** the design
  is already approved; the only missing piece was the environment.
- **B — Docker Desktop:** heavier, GUI-dependent, license considerations.
- **C — Podman:** docker-CLI-compatible but socket/permission quirks on
  macOS; more friction than Colima.

## Design

- Environment: `brew install colima docker` + `colima start` (resource
  sizing left to the operator; the container is tiny — alpine + sshd).
- Test file as designed in Task 17 (files, approach, assertions, teardown —
  verbatim from that plan).
- Optional convenience: a make target running just this test with a `-run`
  filter (plan decides whether it is worth it).

## Left to the builder

- Colima resource sizing for the test container.
- Whether to add the make convenience target.
- `known_hosts` handling details (the HOME-env trick documented in Task 17).