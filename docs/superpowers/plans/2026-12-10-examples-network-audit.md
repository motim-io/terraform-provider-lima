# Auditoria Examples/Network 2026-12-10 — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Registrar os achados da auditoria de 2026-12-10 — (1) comentários em português em `examples/` e (2) opcionalidade real do campo `gateway` no `lima_network` — e sinalizá-los no `## Next` do ROADMAP.md. Esta atividade é apenas de investigação e documentação: nenhuma correção de exemplos ou de código.

**Architecture:** O registro de achados vive neste plano (convenção das auditorias do repo: achados inline, cf. `docs/superpowers/plans/2026-12-09-audit.md`). A única implementação é a entrada no ROADMAP.md — doc user-facing, em inglês — com o texto exato fixado na Task 1 para transcrição fiel.

**Tech Stack:** Markdown (ROADMAP.md); sem código Go; docs geradas (tfplugindocs) não tocam ROADMAP.md.

**Spec:** nenhum spec separado — requisitos do operador (2026-12-10) consolidados na seção **Achados** abaixo. Nota no ledger: rulings sem spec são provisionais.

## Global Constraints

- ROADMAP.md é doc user-facing: **inglês apenas** (AGENTS.md: "English only for commit messages and user-facing docs"). Artefatos internos em `docs/superpowers/` podem usar o idioma do operador — este plano está em português por essa permissão.
- Escopo desta atividade: somente este plano + `ROADMAP.md`. **Não** modificar `examples/`, código Go, schemas, `templates/` ou `docs/` geradas.
- Commits nominais (caminhos explícitos, nunca `git add -A`); Conventional Commits `docs(repo): ...` (precedentes: `ed1e04e`, `8fb890e`); subject imperativo, minúsculas, ≤72 chars, sem menções a ferramentas de IA.
- Trabalho no worktree/branch `automation/examples-network-audit-20261210-213102`; nunca commitar direto em `dev`/`master`.
- O texto das entradas do ROADMAP está fixado literalmente na Task 1 — transcrever sem reescrever claims.

## Review Focus

- Precisão factual: `gateway` é `Optional` no schema mas **obrigatório** em `user-v2`/`host`/`shared` (provider e Lima rejeitam a ausência); apenas `bridged` cria sem gateway (e exige `interface`). A entrada do ROADMAP não pode dizer que "gateway é opcional" sem essa nuance.
- Inglês obrigatório no ROADMAP; estilo (título em negrito, valor/esforço ao final) consistente com as entradas existentes.
- Inserção exclusivamente na seção `## Next` — nenhuma outra seção tocada.
- Cada claim da entrada rastreável no registro de achados (citations arquivo:linha / saída do probe).

## Achados (registro da auditoria — 2026-12-10)

### Achado 1 — Português em `examples/`: 8 de 8 arquivos afetados

Regra: AGENTS.md exige inglês em docs user-facing; `examples/` é user-facing (o job `examples` do CI valida com `tofu fmt -check` + `tofu validate`; os exemplos acompanham o provider na publicação).

Inventário (linhas com texto português; 83 linhas com acentos + texto sem acento; todos os 8 arquivos lidos na íntegra):

| Arquivo | Linhas |
|---|---|
| `examples/basic/main.tf` | 1, 3, 5, 26–27, 37, 43, 48, 53 |
| `examples/data-sources/main.tf` | 1, 3–6, 8, 10, 12, 32–34, 40, 45, 50, 55, 60, 65, 70, 75 |
| `examples/disks/main.tf` | 1, 3, 5, 24, 50, 57–58, 61, 66 |
| `examples/k8s/main.tf` | 1, 4–5, 7, 32, 51, 53–55, 129, 203, 277 |
| `examples/mounts/main.tf` | 3, 7, 31, 37–38, 58–59, 65 |
| `examples/multi-host/main.tf` | 5, 8, 10, 14, 40, 43–44, 67, 73, 78 |
| `examples/provisioning/main.tf` | 3–4, 6–7, 9–10, 34, 44, 54, 62, 79, 87 |
| `examples/snapshot/main.tf` | 1, 3, 7, 27–28, 39, 45, 52, 57 |

Exemplo: `examples/basic/main.tf:1` — `# Exemplo básico: uma instância Lima mínima + saídas de SSH.`

Tipos afetados: comentários de cabeçalho, comentários inline, `description` de outputs e atributos `message` (basic, mounts).

O CI não verifica idioma (fmt/validate apenas). Superfícies conformes: `README.md`, `templates/` e `docs/` geradas — nenhum português encontrado. (Português em `docs/superpowers/` é permitido pelo AGENTS.md.)

### Achado 2 — `lima_network.gateway`: Optional no schema, obrigatório na prática (exceto `bridged`)

1. **Schema** — `gateway` é `Optional: true` (`internal/provider/resource_network.go:60-64`; `docs/resources/network.md:24` confirma Optional).
2. **Validação do provider** — `ValidateConfig` → `validateNetworkModeCombination` (`internal/provider/resource_network.go:101-134`) replica as regras do CLI Lima: em todo modo exceto `bridged` (incluindo o default `user-v2`), gateway ausente/vazio é erro de validação: `network mode %q requires specifying gateway` (`resource_network.go:125-128`). Em `bridged`, gateway é rejeitado se definido (`resource_network.go:111-115`) e `interface` é obrigatório.
3. **Lima CLI** — `external/lima-source/cmd/limactl/network.go:205-215`: mesma regra (gateway obrigatório em user-v2/host/shared; proibido em bridged; `interface` exigido em bridged). Tipo de config: `Gateway net.IP` com `yaml:"gateway,omitempty"` (`external/lima-source/pkg/networks/networks.go:37`).
4. **Controller** — gateway vazio omite `--gateway` dos args (`internal/lima/limactl_network.go:18-20`); caminho exercitado por unit tests com fakes (`internal/lima/limactl_network_test.go:14-29`; `internal/lima/service_test.go:1271-1287`) — mas os fakes não replicam a validação real do Lima: provam apenas omissão de arg, não sucesso operacional.
5. **Probe operacional (hermético)** — `LIMA_HOME` temporário, limactl 2.3.1, 2026-12-10 21:29 BRT:
   - `limactl network create --tty=false probe-net` (user-v2, sem gateway) → `level=fatal msg="network mode `user-v2` requires specifying gateway"` (exit 1).
   - `limactl network list` em LIMA_HOME novo → redes default auto-criadas pelo Lima (`fillDefaults`, `external/lima-source/pkg/networks/config.go:95-113`): `user-v2` (gateway 192.168.104.1/24), `host` (192.168.106.1/24), `shared` (192.168.105.1/24), `bridged` (en0). Ou seja: sem declarar `lima_network`, o Lima já fornece rede default funcional **com** gateway.
6. **Cobertura de testes** — nenhum teste de aceitação cria rede sem gateway; os 4 existentes definem gateway (`internal/lima/service_acc_test.go:204-205,1400`; `internal/lima/limactl_acc_test.go:82`; `internal/lima/limactl_info_acc_test.go:163`). Não existem `*_acc_test.go` em `internal/provider`. **Lacuna:** sem evidência operacional para o caso bridged-sem-gateway.
7. **Exemplos** — único `lima_network` criado em exemplo: `examples/k8s/main.tf:25-29` (com gateway). Nenhum exemplo omite gateway.
8. **Veredicto** — a recordação do operador ("campo não é obrigatório") é meia-verdade: `Optional` no schema, porém obrigatório em user-v2/host/shared (provider e Lima rejeitam a ausência); o único modo que cria sem gateway é `bridged` (que exige `interface`). Para rede sem gateway explícito: usar a rede default do Lima ou `bridged` com `interface`. Follow-up: teste de aceitação bridged-sem-gateway + documentação da matriz modo×gateway.

## Follow-ups sinalizados (Task 1)

1. **Examples language compliance** — traduzir os 8 arquivos para inglês; avaliar guard de idioma no CI.
2. **Gateway-less network acceptance coverage** — teste de aceitação bridged-sem-gateway; documentar a matriz modo×gateway.

---

### Task 1: Entrada no `## Next` do ROADMAP.md

**Files:**
- Modify: `ROADMAP.md` (seção `## Next`; inserir após a última nota itálica "_The last two Next items — ... plan-time validators entry in Done)._" e antes de `## Later`)

**Interfaces:**
- Consumes: registro de achados acima (texto das entradas fixado literalmente no Step 1).
- Produces: duas bullets em `## Next` do ROADMAP.md (inglês) — referenciadas por futuras atividades.

- [ ] **Step 1: Inserir as duas entradas em `## Next`**

Inserir EXATAMENTE o texto abaixo (não reescrever claims; manter quebras de linha em parágrafos de ~72 colunas, como as entradas existentes):

```markdown
- **Examples language compliance** — the 2026-12-10 examples/network audit
  (docs/superpowers/plans/2026-12-10-examples-network-audit.md) found
  Portuguese comments and output descriptions in all 8 `examples/` files;
  the project requires English for user-facing docs. Translate every
  example and consider a CI language guard — the current `examples` job
  runs `tofu fmt -check` + `tofu validate` only. Low effort, compliance
  value; placed in Next by operator decision.
- **Gateway-less network acceptance coverage** — the same audit confirmed
  `lima_network.gateway` is schema-optional but mandatory for `user-v2`
  (the default), `host`, and `shared` modes: the provider's `ValidateConfig`
  and the Lima CLI both reject a missing gateway there, and only `bridged`
  creates without one (requiring `interface`). No acceptance test covers a
  gateway-less network. Add one and document the mode/gateway matrix.
  Medium-low value, low effort.
```

Posicionamento: depois da nota itálica que termina "_...plan-time validators entry in Done)._" e antes de `## Later`, com linha em branco separando os blocos.

- [ ] **Step 2: Verificar**

Run (no worktree): `git diff -- ROADMAP.md`
Expected: apenas `ROADMAP.md` modificado; duas bullets dentro de `## Next`; nenhuma outra seção alterada; texto idêntico ao Step 1; inglês.

Run: `awk '/^## Next/,/^## Later/' ROADMAP.md`
Expected: as duas novas bullets visíveis entre a última nota itálica e `## Later`.

- [ ] **Step 3: Commit**

```bash
git add ROADMAP.md
git commit -m "docs(repo): flag examples language and gateway findings in next"
```