# Docker sshd Transport-Integration Test Implementation Plan

> **Runtime deviation (operator decision, 2026-12-10/11):** the approved spec
> chose Colima+docker; the runtime changed to **lima + containerd + nerdctl**
> (dogfooding the project's own tooling). The test's `docker` CLI calls are
> `lima nerdctl` equivalents, and the guard checks Lima instance status instead
> of a Docker daemon. Recorded in the SDD ledger at
> `.superpowers/sdd/2026-12-10-docker-sshd-transport-test/progress.md`.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Land the already-designed optional Docker sshd transport-integration test (Task 17 of `docs/superpowers/plans/2026-12-07-remote-ssh-hosts.md`) and run it locally via Colima — defense-in-depth validating quoting/exit-code/PATH behavior of `SSHTransport` against a real shell.

**Architecture:** A Go unit test that skips cleanly without Docker, otherwise builds a tiny alpine+openssh container with a stub `limactl`, runs it over real SSH, and asserts transport behavior. Docker is provided on the dev host by Colima (Lima-based — dogfooding the project's own tooling). No production code changes.

**Tech Stack:** Go 1.27.4, Docker/Colima, OpenSSH client, existing `helpers.CreateFakeCommand`-era test conventions (`helpers.SkipTestUnit`).

**Spec:** `docs/superpowers/specs/2026-12-10-docker-sshd-transport-test-design.md`

## Global Constraints

- Conventional Commits (`type(scope): description`), English, no AI trailers.
- `//nolint:` prohibited; do not edit `.golangci.yaml`. The test file must pass `make lint` (112 linters).
- The test NEVER fails the suite without Docker — clean `t.Skip` (CI ubuntu unit job has no Docker; the skip path is the default there).
- **Deviation from Task 17 (documented in the file header):** no `t.Parallel()` — the test uses `t.Setenv("HOME", …)` for `known_hosts`, and `t.Setenv` forbids parallel tests.
- Friction budget from the original plan applies: if infrastructure friction exceeds ~1 hour of build time, STOP and leave a note in this plan file — the unit fake-ssh suite remains the approved workhorse.
- Execute in a dedicated worktree per AGENTS.md; finish with `make automation-merge` + `make automation-worktree-remove`.

## Review Focus

- Skip path correctness: Docker CLI absent OR daemon down → `t.Skip`, never a failure (verify with Colima stopped).
- Teardown registered (`t.Cleanup`) immediately after `docker run` — container and image removed even when assertions fail.
- No network dependency at container runtime: openssh baked into the image at build time; stub `limactl` answers with canned JSON (no `apk add` at startup).
- sshd readiness: bounded `ssh-keyscan` retries after container start (sshd takes a moment).
- The stub exit-code assertion must prove `CommandError` passthrough (not `ErrSSHTransport`) — the transport classification boundary.

---

### Task 1: the test file

**Files:**
- Create: `internal/lima/ssh_transport_docker_test.go`

**Interfaces:**
- Consumes: `lima.SSHTransportOptions{SSHPath, Target, User, Port, IdentityFile, LimactlPath}` (internal/lima/ssh_transport.go), `SSHTransport.Run(ctx, args)`, `domain.ErrSSHTransport`, `CommandError`, `helpers.SkipTestUnit`.
- Produces: `TestSSHTransportDocker` (name pinned; runs under `make test_unit`, skips without Docker).

- [ ] **Step 1: Write the test**

File header comment: runbook (`brew install colima docker && colima start`) + the no-`t.Parallel` deviation note.

Structure (pinned, per Task 17 + corrections):

1. `helpers.SkipTestUnit(t)` first.
2. Guard: `exec.LookPath("ssh")`, `exec.LookPath("docker")`, then `docker info` ping (bounded timeout) → `t.Skip` with the Colima runbook hint on any failure.
3. `tmpDir := t.TempDir()`; `t.Setenv("HOME", tmpDir)` (ssh reads `$HOME/.ssh/known_hosts`).
4. Keypair: `ssh-keygen -t ed25519 -N "" -f <tmpDir>/id_ed25519`; public key → `<tmpDir>/authorized_keys`.
5. Image build (in `tmpDir`): Dockerfile `FROM alpine:latest` + `RUN apk add --no-cache openssh` + `COPY limactl-stub /usr/local/bin/limactl` + minimal `sshd_config` (`Port 22`, `PermitRootLogin prohibit-password`, `PasswordAuthentication no`) + entrypoint `ssh-keygen -A && exec sshd`. Stub `limactl` shell script: `--version` → `Limactl version 2.2.1`; `list --json` → canned JSON; any other invocation → echo its args as JSON (quoting round-trip); an invocation containing the token `exit3` → exit 3. `docker build -t lima-sshd-test <tmpDir>`.
6. `docker run -d -p 127.0.0.1:0:22 lima-sshd-test`; capture container ID; `t.Cleanup` registered NOW: `docker rm -f <id>` + `docker rmi lima-sshd-test`. Discover the host port via `docker port <id> 22/tcp`.
7. `ssh-keyscan -p <port> 127.0.0.1` (bounded retries until it succeeds) → `<tmpDir>/.ssh/known_hosts`.
8. Options: `SSHTransportOptions{SSHPath: "ssh", Target: "127.0.0.1", Port: <hostPort>, User: "root", IdentityFile: <tmpDir>/id_ed25519, LimactlPath: "/usr/local/bin/limactl"}`.
9. Assertions:
   - `Run(ctx, []string{"list", "--json"})` returns the canned JSON.
   - Quoting: an arg containing a space and a single quote round-trips intact through the stub's echo-args mode.
   - Exit code: an invocation containing `exit3` → error is a `CommandError` (exit 3 passthrough), NOT `domain.ErrSSHTransport`.
   - Transport failure: same options against a closed port (allocate via `net.Listen("tcp", "127.0.0.1:0")`, note the port, close) → `errors.Is(err, domain.ErrSSHTransport)`.

- [ ] **Step 2: Run the test (Docker present)**

Run: `go test ./internal/lima -run TestSSHTransportDocker -v`
Expected: PASS (requires Task 2's Colima setup — on a host without Docker it must SKIP, which is also verified there).

- [ ] **Step 3: Commit**

```bash
git add internal/lima/ssh_transport_docker_test.go
git commit -m "test(lima): optional Docker sshd integration test for SSHTransport"
```

---

### Task 2: local verification with Colima

**Files:** none (host environment + verification only).

**Interfaces:**
- Consumes: Task 1's test.
- Produces: verified run + verified skip path.

- [ ] **Step 1: Set up Docker via Colima**

Run: `brew install colima docker` (skip what is present), then `colima start` (default resources suffice — alpine+sshd is tiny).

- [ ] **Step 2: Verify the run path**

Run: `go test ./internal/lima -run TestSSHTransportDocker -v`
Expected: PASS with Docker up.

- [ ] **Step 3: Verify the skip path**

Run: `colima stop && go test ./internal/lima -run TestSSHTransportDocker -v`
Expected: SKIP (daemon down → `docker info` ping fails), exit 0. Then `colima start` again.

- [ ] **Step 4: Full gates**

Run: `make lint && make test_unit`
Expected: green — the test runs alongside the suite with Docker present; coverage unaffected (test-only file).

- [ ] **Step 5: Report**

Record in the session (and this plan file if friction occurred): Colima version, container start time, test wall time. If friction exceeded the ~1h budget, stop and note it here instead of forcing the test through.