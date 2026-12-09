# Audit Design — 2026-12-09

Especificação da auditoria diária do repositório terraform-provider-lima (HEAD `6d995f8`, árvore limpa). Cobre os **42 achados validados** (3 CRÍTICA, 16 MEDIA, 23 BAIXA), ordenados por ROI (valor/esforço, baixo=1/médio=2/alto=3, decrescente; empate: severidade). Totais da auditoria: **49 brutos → 42 validados → 7 descartados** (2 duplicatas cross-area consolidadas, 1 decisão documentada, 4 já rastreados no ROADMAP).

Baseline de dedup: auditoria 2026-12-08 (`docs/superpowers/specs/2026-12-08-audit-design.md`, 42 achados C1-C2/M1-M16/B1-B24). O plan de remediação 2026-12-08 **não foi executado** (todos os checkboxes desmarcados), portanto os 42 achados anteriores seguem abertos e **não** são re-reportados aqui — apenas os genuinamente novos. O diff `ccc8409..6d995f8` tocou só `go.mod`/`go.sum` (deps), então a maior parte dos achados de ontem permanece válida.

Plan de implementação: `docs/superpowers/plans/2026-12-09-audit.md`.

**IDs:** `A<n>-…` = área da auditoria (A1=.md, A2=SOLID/KISS/DRY, A3=guardrails, A4=gap vs limactl, A5=gap vs reference, A6=best practices). `A3-N5` (errors.go:69) consolida a duplicata `A2-N1`; `A2-N8` consolida a duplicata `A6-A6`.

---

## ROI 3 — CRÍTICA

### A6-A1. ParseSize retorna `(0, nil)` silenciosamente para unidades decimais minúsculas (internal/helpers/units.go:18,97-122)

**Descrição:** a regex `sizePattern` (units.go:18) é `(?i)` (case-insensitive) e aceita sufixos decimais (`GB|MB|…`), mas `decimalBytes` (units.go:97-122) faz `switch unit` **case-sensitive sem `default`**. Resultado: `"50gb"` → regex casa → `isIECUnit("gb")`=false (o `ToUpper` vira `"GB"`, que não é IEC) → `decimalBytes("gb")` → nenhum case casa (`"GB"` ≠ `"gb"`) → retorna `(0, nil)`. Assimetria acidental: `iecBytes` usa `ToUpper` (lowercase IEC funciona), `decimalBytes` não. Impacto: `lima_disk` com `size = "10gb"` cria **disco de 0 bytes silenciosamente** (o Lima não valida zero) + diff perpétuo; o guard grow-only é bypassado (0→0). Verificado empiricamente pelo agente (lógica replicada) e por leitura do código.

**Evidência:** internal/helpers/units.go:18 (regex `(?i)`), :39-50 (`bytesForUnit`/`isIECUnit` com `ToUpper`), :97-122 (`decimalBytes` switch case-sensitive sem `default`).

**Esforço:** baixo — **Valor:** alto

**Recomendação:** normalizar com `strings.ToUpper(unit)` no `switch` de `decimalBytes` **e** adicionar `default` retornando `errInvalidSizeFormat` (defesa em profundidade). Teste table-driven: `"50gb"`/`"50Gb"`/`"50GB"` → 50×10⁹; sufixo desconhecido → erro.

---

## ROI 2 — MEDIA

### A1-1. Quick Start do README usa `template` sem prefixo → plan falha (README.md:40,58)

**Descrição:** os dois exemplos do Quick Start usam `template = "ubuntu-24.04"` (nome pelado). O schema trata referência SEM o prefixo `template:` como caminho de arquivo local (`validateTemplateRef` em resource_instance.go:1007-1010 roteia para `validateLocalTemplatePath` → `os.Stat` falha → erro "Template File Not Found" em plan-time). A forma correta `template:ubuntu-24.04` é usada em README.md:111, templates/index.md.tmpl:49 e em todos os `examples/`. O primeiro exemplo que um usuário copia falha no plan com erro confuso.

**Evidência:** README.md:40,58 vs :111; internal/provider/resource_instance.go:81 (Description), :1007-1010 (validateTemplateRef).

**Esforço:** baixo — **Valor:** médio

**Recomendação:** usar `template = "template:ubuntu-24.04"` nos dois exemplos.

### A1-2. Tabela Provider Configuration do README defasada (README.md:146-153)

**Descrição:** (a) o default de `lima_home` é listado como `~/.lima`, mas o schema (provider.go:74) e o template (index.md.tmpl:101) dizem "`$LIMA_HOME`, else `~/.lima`"; (b) a tabela omite os fallbacks de ambiente (`TF_LIMA_LIMACTL_PATH`, `TF_LIMA_SSH_PATH`, `TF_LIMA_TIMEOUT_SECONDS`, `TF_LIMA_START_TIMEOUT_SECONDS`, `LIMA_HOME` — envconfig.go:19-24) que o template documenta (:107-113) e o ROADMAP lista como Done (ROADMAP.md:184-191).

**Evidência:** README.md:146-153; internal/provider/provider.go:74; templates/index.md.tmpl:101,107-113; internal/provider/envconfig.go:19-24; ROADMAP.md:184-191.

**Esforço:** baixo — **Valor:** médio

**Recomendação:** sincronizar a tabela com schema/template (default de `lima_home` + parágrafo de env fallbacks).

### A1-3. SECURITY.md cita atributos inexistentes (SECURITY.md:30-31)

**Descrição:** a lista de surfaces in-scope referencia `config_overrides` (nenhuma ocorrência em `internal/` nem nos docs gerados; o atributo real é `config`) e `provisions.script` (plural; o atributo real é `provision`, singular — constants.go:164, resource_instance.go:291). A política de segurança aponta para atributos inexistentes.

**Evidência:** SECURITY.md:30-31; internal/provider/constants.go:164 (`attrProvision = "provision"`); internal/provider/resource_instance.go:291; docs/resources/instance.md:31,62.

**Esforço:** baixo — **Valor:** médio

**Recomendação:** corrigir para `config` e `provision.script` (singular).

### A1-4. Org `motim-ops` contradiz `motim` no caminho de security advisory (SECURITY.md:11, CODE_OF_CONDUCT.md:63)

**Descrição:** o link de security advisory usa a org `motim-ops` (`github.com/motim-ops/terraform-provider-lima/security/advisories/new`), contradizendo go.mod:1 (`module github.com/motim/terraform-provider-lima`), .golangci.yaml:142, templates/index.md.tmpl:40,88, LICENSE.md ("Motim LLC"). Se `motim` é a org correta, o único caminho documentado para reportar vulnerabilidade é um 404.

**Evidência:** SECURITY.md:11; CODE_OF_CONDUCT.md:63; go.mod:1; .golangci.yaml:142; templates/index.md.tmpl:40,88; LICENSE.md.

**Esforço:** baixo — **Valor:** médio

**Recomendação:** unificar a org nos dois arquivos (confirmar a org real do GitHub antes de publicar).

### A1-5. ROADMAP Done "Socket path validation" é claim falsa vs código morto (ROADMAP.md:234-235)

**Descrição:** a entrada Done "Socket path validation — plan-time check for UNIX_PATH_MAX=104 limit, actionable error…" é falsa vs o código: `validateSocketPath` (limactl.go:612) é código morto — a única chamada em todo o repo é o export de teste (export_test.go:132); não há caminho de produção; `ErrSocketPathTooLong` sem uso. Ângulo distinto de M4 (2026-12-08, código morto): aqui o alvo é a **claim documental falsa no Done**. Remediação junto com M4.

**Evidência:** ROADMAP.md:234-235; internal/lima/limactl.go:607-633 (validateSocketPath); internal/lima/export_test.go:131-133; internal/lima/errors.go:42-44.

**Esforço:** baixo — **Valor:** médio

**Recomendação:** conectar a validação ao caminho de criação/ModifyPlan (torna a claim verdadeira — remedia M4 junto) OU corrigir/remover a entrada Done.

### A1-6. Comentário de import em examples/disks quebrado (examples/disks/main.tf:9)

**Descrição:** o comentário `terraform import lima_disk.data tf-lima-example-disks-data` (1 parte) falha: `splitResourceID` (hostid.go:19-26) exige `<host>/<name>` → erro "expected <host>/<name>". Stale desde a mudança multi-host. Como docs/resources/disk.md não documenta import, este comentário é a única orientação de import do repo.

**Evidência:** examples/disks/main.tf:9; internal/provider/hostid.go:19-26.

**Esforço:** baixo — **Valor:** médio

**Recomendação:** usar `terraform import lima_disk.data local/tf-lima-example-disks-data` (`<host>/<name>`).

### A1-7. Comentário de import em examples/snapshot quebrado (examples/snapshot/main.tf:11-12)

**Descrição:** o comentário `terraform import lima_snapshot.before_upgrade tf-lima-example-snapshot-demo/before-upgrade` (2 partes) falha: `splitSnapshotImportID` (hostid.go:30-38) exige exatamente `<host>/<instance>/<tag>` → erro. Contradiz o doc gerado docs/resources/snapshot.md:6,11 (forma correta de 3 partes).

**Evidência:** examples/snapshot/main.tf:11-12; internal/provider/hostid.go:30-38; docs/resources/snapshot.md:6,11.

**Esforço:** baixo — **Valor:** médio

**Recomendação:** usar `terraform import lima_snapshot.before_upgrade local/tf-lima-example-snapshot-demo/before-upgrade` (`<host>/<instance>/<tag>`).

### A2-N2. `templateExists` duplicada byte-idêntica em dois pacotes (internal/lima/config-router.go:645-652, internal/provider/resource_instance.go:1083-1090)

**Descrição:** `templateExists` (lima) e `templateFileExists` (provider) são lógica byte-idêntica (`os.Stat` → err→false → `IsRegular||IsDir`) em dois pacotes; o comment do provider diz "mirrors Lima's templateExists" (sync manual frágil). Duplicação DRY com risco de drift.

**Evidência:** internal/lima/config-router.go:645-652; internal/provider/resource_instance.go:1083-1090.

**Esforço:** baixo — **Valor:** médio

**Recomendação:** extrair utilitário partilhado de file-existence (helpers/domain) e usar nos dois locais.

### A4-4. Campo top-level `shell` ausente (gap vs limactl)

**Descrição:** o Lima tem `shell` (login shell do guest) editável via `limactl edit --shell` (external/lima-source/cmd/limactl/editflags/editflags.go:106); o provider só expõe `user.shell` (campo diferente — o usuário da conta). O login shell top-level do guest não é declarável.

**Evidência:** external/lima-source/cmd/limactl/editflags/editflags.go:106 (`--shell`); internal/provider (schema sem `shell` top-level; só `user.shell`).

**Esforço:** baixo — **Valor:** médio

**Recomendação:** expor `shell` top-level como atributo Optional (roteado para o campo `shell` do config do Lima).

### A4-5. `block_devices` mal documentado (descrição engana + omite pré-requisito)

**Descrição:** a Description do atributo `block_devices` diz "Excluded block devices", mas o Lima **atacha** (attach) dispositivos de host — não exclui. Além disso omite o pré-requisito sudoers/helper privilegiado (sem ele, o start falha). Documentação enganosa + omissão de requisito operacional.

**Evidência:** internal/provider/resource_instance.go (Description de attrBlockDevices); external/lima-source (semântica de block_devices = attach; requisito sudoers/helper).

**Esforço:** baixo — **Valor:** médio

**Recomendação:** corrigir a descrição ("attach host block devices") + documentar o pré-requisito sudoers/helper.

### A6-A3. Semântica de unidades decimais diverge entre resources (internal/helpers/units.go:97-132 vs internal/provider/model.go:207)

**Descrição:** `ParseSize` (decimal) trata `"50GB"` = 50×10⁹ no `lima_disk` (size), mas no `lima_instance` o `memory` é repassado **verbatim** ao Lima (`cfg.Memory = model.Memory.ValueString()`, model.go:207), e o Lima interpreta `RAMInBytes` com semântica **binária** (go-units `binaryMap`: `"50GB"` = 50×2³⁰). Mesma string, significados diferentes entre resources; número puro também inconsistente. Risco de o usuário esperar o mesmo significado nos dois.

**Evidência:** internal/helpers/units.go:97-132 (ParseSize decimal); internal/provider/model.go:207 (Memory verbatim); go-units v0.5.0 `binaryMap` (lado Lima = binário, verificado pelo agente).

**Esforço:** baixo — **Valor:** médio

**Recomendação:** alinhar a semântica (ou documentar explicitamente a diferença decimal-vs-binária por atributo/resource).

---

## ROI 2 — BAIXA

### A2-N5. Bloco `ForHost` + diagnóstico de erro duplicado nos 5 data sources (internal/provider/data_source_{disks,host,instances,networks,templates}.go)

**Descrição:** o bloco `d.client.ForHost(hostFromModel(cfg.Host))` + tratamento de erro está copiado nos 5 data sources. DRY menor.

**Evidência:** internal/provider/data_source_disks.go, data_source_host.go, data_source_instances.go, data_source_networks.go, data_source_templates.go (bloco ForHost repetido).

**Esforço:** baixo — **Valor:** médio

**Recomendação:** usar `resolveHostServices` / helper partilhado de resolução de host.

---

## ROI 1.5 — CRÍTICA

### A5-CRIT. RequiresReplace() simples em ~30 atributos Optional-only → substituição destrutiva em transições null (internal/provider/resource_instance.go:78-313,903-918; resource_disk.go:58-62; resource_network.go:49-63)

**Descrição:** o provider usa `RequiresReplace()` padrão do terraform-plugin-framework v1.19.0 em ~30 atributos **Optional-only** (não Optional+Computed), o que dispara **substituição destrutiva** em duas transições que não devem destruir uma VM:
- **null→valor (adoção por import):** `ImportState` (resource_instance.go:903-918) popula só `id`/`host`/`name`; `template`/`config`/`images`/`clone_from`/etc. ficam null no estado. Declarar `template` (o que já é verdade) → `PlanValue≠StateValue(null)` → `RequiresReplace` → a VM importada é **destruída e recriada**.
- **valor→null (un-managing):** remover um atributo da config → substituição. "Parar de gerenciar" vira "reconstruir a máquina".

Mecânica confirmada na fonte do framework (`requires_replace_if.go:51-73`: só pula criação `State.Raw.IsNull`, destruição `Plan.Raw.IsNull`, e `PlanValue.Equal(StateValue)`; após import `State.Raw` não é nulo → o guard de criação não dispara). O reference resolve exatamente isso com `ReplaceOnRealChange()` (`external/reference-provider/internal/provider/plan_modifiers.go:77-124`, retorna cedo se `StateValue.IsNull() || ConfigValue.IsNull()`), e documenta ("adoption … no longer forces replacement").

**Escopo afetado (Optional-only + RequiresReplace, verificado):**
- instance scalars: `template` (:78-83), `config` (:84-88), `images` (:89-96), `clone_from` (:97-102), `arch`/`timezone`/`minimum_lima_version`/`os`/`guest_install_prefix` (:148-181).
- instance bools: `mount_inotify`/`upgrade_packages`/`propagate_proxy_env`/`tpm`/`nested_virtualization`/`plain` (:185-216).
- instance lists/maps: `dns`/`block_devices`/`mount_types_unsupported` (list), `env`/`param` (map) (:236-267).
- instance nested via `nestedObjectReplaceAttr`/`nestedListReplaceAttr` (:430-450): `firmware`/`audio`/`video`/`containerd`/`host_resolver`/`network_opts`/`ca_certs`/`user`/`vm_opts`/`os_opts`/`ssh` (object) + `provision`/`probes`/`copy_to_host`/`networks` (list).
- `lima_disk.format` (resource_disk.go:58-62) e `lima_network.mode`/`gateway`/`interface` (resource_network.go:49-63) — mesmo padrão (casos mais estreitos).

**Exceções corretas (não são bug):** `name` (Required, nunca null), `host` (Optional+Computed+Default), `message` (RequiresReplaceIfConfigured), `protected`/`autostart`/`running` (Optional+Computed ou default), `additional_disks`/`mounts`/`port_forwards` (`nestedListAttr` — NÃO Replace; são os editáveis in-place).

**Evidência:** internal/provider/resource_instance.go:78-102,148-181,185-216,236-267,274-313,430-450,903-918; resource_disk.go:58-62; resource_network.go:49-63; terraform-plugin-framework v1.19.0 resource/schema/stringplanmodifier/requires_replace_if.go:51-73; external/reference-provider/internal/provider/plan_modifiers.go:77-124.

**Esforço:** médio — **Valor:** alto

**Recomendação:** portar/adaptar o `ReplaceOnRealChange` do reference (pular transições null: no-op em null→valor e valor→null; só substitui quando ambos conhecidos e diferem) e aplicá-lo aos atributos Optional-only+Replace do `lima_instance` (e avaliar `lima_disk`/`lima_network`). Alternativa mínima (não recomendada): só documentar o risco — avisa, não evita a perda de dados.

### A6-A2. FormatSize é lossy e ApplyDisk sobrescreve o `size` do state com ele (internal/helpers/units.go:147-169, internal/provider/model.go:144-146, data_source_disks.go:137)

**Descrição:** `FormatSize` usa `%.0f` (arredonda): 1.5GiB → "2GiB" (verificado). O Lima guarda bytes exatos (`store/disk.go:20`) e aceita tamanhos fracionários. `ApplyDisk` (model.go:144-146) escreve `FormatSize(disk.Size)` no state em todo refresh. Impactos: (1) `size = "1536MiB"` → state "2GiB" → próximo plan falha com "Size Cannot Shrink" sem o usuário ter mudado nada; (2) `"20480MiB"` vs state "20GiB" → diff perpétuo → `ResizeDisk` recusado em disco de instância rodando; (3) data source reporta valor arredondado (data_source_disks.go:137). O reference resolve com `FormatSize` de divisão exata (`external/reference-provider/.../sizes.go:57-77`).

**Evidência:** internal/helpers/units.go:147-169 (`%.0f`); internal/provider/model.go:144-146 (ApplyDisk); internal/provider/data_source_disks.go:137; external/reference-provider sizes.go:57-77 (divisão exata).

**Esforço:** médio — **Valor:** alto

**Recomendação:** `FormatSize` sem perda (divisão exata, como o reference) — escolher a unidade de forma que o valor em bytes seja representável sem arredondamento; teste round-trip `ParseSize(FormatSize(n)) == n` para valores fracionários.

---

## ROI 1 — MEDIA

### A2-N6. Schema de mounts/aninhados definido duas vezes (internal/provider/model.go:1449-1510, resource_instance.go:506+)

**Descrição:** `*AttrTypes()` (model.go:1449-1510, `attr.Type` para valores) e `mountAttributes()` (resource_instance.go:506+, `schema.Attribute` para schema) definem o schema de mounts/aninhados DUAS vezes; drift entre elas falha `types.ObjectValue`. O skip silencioso em instancereconcile.go:114-118 é ramificação defensiva documentada como inalcançável (não é bug vivo), mas o risco de drift é real.

**Evidência:** internal/provider/model.go:1449-1510; internal/provider/resource_instance.go:506+; internal/provider/instancereconcile.go:114-118.

**Esforço:** médio — **Valor:** médio

**Recomendação:** teste que asserta `AttrTypes` em sync com `Attributes`, ou derivar uma da outra (fonte única).

### A4-1. Superfície de edição in-place mais estreita que `limactl edit` (internal/provider/resource_instance.go:185-315)

**Descrição:** 9 atributos que o Lima edita in-place estão marcados `RequiresReplace` → qualquer mudança **destrói e recria a VM** (perda de dados do guest) em vez de editar in-place. Atributos: `dns`, `mount_inotify`, `nested_virtualization`, `block_devices`, `param`, `video`, `networks`, `vm_opts.vz.rosetta`, `ssh.local_port`. O `RegisterEdit` do Lima (external/lima-source/cmd/limactl/editflags/editflags.go:34-108) suporta edição in-place de `--dns`, `--video`, `--network`, `--rosetta`, `--param`, `--cpus`, `--memory`, `--mount`, `--shell`, `--disk` e `--set` (yq arbitrário). Relacionado à work de in-place edits do ROADMAP (mounts/port_forwards/additional_disks já feitos). **Distinto de A5-CRIT:** aqui o problema é disparar Replace em mudança REAL quando existe edição in-place menos destrutiva; ali é disparar em transição null.

**Evidência:** internal/provider/resource_instance.go:185-315 (attrDNS, attrMountInotify, attrNestedVirtualization, attrBlockDevices, attrParam, attrVideo, attrNetworks, attrVMOpts[rosetta], attrSSH[local_port] — todos RequiresReplace/*ReplaceAttr); external/lima-source/cmd/limactl/editflags/editflags.go:34-108 (RegisterEdit).

**Esforço:** alto — **Valor:** alto

**Recomendação:** para atributos que o Lima edita in-place com segurança (dns, video, networks, rosetta, param, etc.), trocar `RequiresReplace` por edição in-place (`limactl edit`), reservando `RequiresReplace` só para o que truly exige recriação (arch, vm_type). Seguir o padrão já estabelecido para mounts/port_forwards/additional_disks.

### A4-2. Timeout de start mata o `limactl` via context em vez de passar `--timeout` (internal/lima)

**Descrição:** o provider mata `limactl start` via context (default 5min) em vez de passar `--timeout` (default do Lima: 10min, com tratamento gracioso). O hostagent é desacoplado (`BackgroundSysProcAttr`), então a VM continua bootando após o kill → **divergência de state** (Terraform registra falha, a VM fica Running). Relacionado a M2 (2026-12-08, stop sem timeout), mas o ângulo aqui é o start.

**Evidência:** internal/lima (start via context; BackgroundSysProcAttr no hostagent); external/lima-source (default `--timeout` 10min).

**Esforço:** médio — **Valor:** médio

**Recomendação:** passar `--timeout` ao `limactl start` / alinhar com o timeout do Lima; ao estourar, re-inspecionar o estado real antes de registrar falha (evitar state divergente).

### A4-3. `errors` de instância descartados (internal/domain, internal/provider)

**Descrição:** `domain.Instance.Errors` é parseado do `list --json` mas `ApplyInstance` não o expõe; nem o recurso nem o data source mostram os erros do guest. Um usuário não vê por que uma instância está broken via Terraform.

**Evidência:** internal/domain/types.go (Instance.Errors); internal/provider/model.go (ApplyInstance sem Errors); internal/provider/data_source_instances.go (sem Errors).

**Esforço:** médio — **Valor:** médio

**Recomendação:** expor `errors` (atributo computed no recurso e/ou data source, ou diagnostic).

### A6-A4. Sentinels/classificadores de erro de disco/rede mortos em produção (internal/domain/errors.go:20-30, internal/lima)

**Descrição:** `ErrDiskExists`/`ErrDiskShrink`/`ErrDiskInUse`/`ErrNetworkReserved` (domain/errors.go:20-30, aliases lima/types.go:181-190) são usados como args de `isErrorReason` (limactl_disk.go:90,95,100; limactl_network.go:80) mas **nunca são produzidos** (nenhum `return`/`%w` em produção) → `isErrorReason` (limactl.go:553-559) faz `errors.Is(sentinel)` que nunca dispara; os classificadores dependem só do fallback de string (frágil a mudanças de mensagem do limactl). O comment de growonly.go:13 cita um "service-layer ErrDiskShrink refusal" inexistente.

**Evidência:** internal/domain/errors.go:20-30; internal/lima/types.go:181-190; internal/lima/limactl_disk.go:90,95,100; internal/lima/limactl_network.go:80; internal/lima/limactl.go:553-559; internal/provider/growonly.go:13.

**Esforço:** médio — **Valor:** médio

**Recomendação:** produzir os sentinels (wrap dos erros do limactl nos pontos certos) OU removê-los e ficar só com string matching; corrigir o comment de growonly.go:13.

---

## ROI 1 — BAIXA

### A1-8. Nota "_All Now items are done_" contradiz item Now aberto (ROADMAP.md:12-14 vs 16-22)

**Descrição:** a nota em itálico "_All Now items are done (see Done)_" é seguida imediatamente por um item Now aberto ("Audit remediation 2026-12-08", plan todo desmarcado). Contradição interna; a nota é anterior à entrada da auditoria (commit 1a01430).

**Evidência:** ROADMAP.md:12-14 vs :16-22.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** remover/atualizar a nota em itálico.

### A1-9. Cabeçalho "GENERATED FILE - DO NOT EDIT" dentro do template-FONTE (templates/index.md.tmpl:7-16)

**Descrição:** o template-fonte carrega dentro de si o cabeçalho "GENERATED FILE - DO NOT EDIT. Source: templates/index.md.tmpl", enquanto o próprio comentário (:15) diz "The narrative below is hand-written in this template" e o `make docs-check` (Makefile:63-64) manda "edit the matching file under templates/". Auto-referência confusa: quem abre o template é instruído a não editar exatamente o arquivo que precisa editar.

**Evidência:** templates/index.md.tmpl:7-16; Makefile:63-64.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** clarificar/remover o header do source (preservando o header no output gerado docs/index.md).

### A1-10. Seção Commands do AGENTS.md omite o mise.toml (AGENTS.md:23-35)

**Descrição:** a seção Commands não menciona o mise.toml (pinna go 1.27.4 + golangci-lint 2.15.0; o job lint do CI pinna "to match mise.toml"). Um agente seguindo o AGENTS.md pode rodar um golangci-lint não-pineado, divergindo do CI. (O gap de 9-vs-35 alvos é M12 de 2026-12-08; a omissão do pinning de toolchain é complementar.)

**Evidência:** AGENTS.md:23-35; mise.toml:1-3; .github/workflows/ci.yaml.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** mencionar o mise.toml como fonte de verdade das versões de tools.

### A1-11. Branch `main` vs `master` inconsistente (templates/index.md.tmpl:88, SECURITY.md:54)

**Descrição:** o link usa `/tree/main/`, mas o branch do repo é `master` (HEAD; ci.yaml:5 `branches: [master]`) e SECURITY.md:54 diz que fixes caem em `main`. Se o default for master, o link voltado ao registry é 404. (Não há git remote configurado — resolver a org/branch antes de publicar.)

**Evidência:** templates/index.md.tmpl:88; SECURITY.md:54; .github/workflows/ci.yaml:5.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** alinhar o nome do branch (master) entre ci.yaml, o template e SECURITY.md.

### A2-N3. Prefixo `"template:"` — constante no provider, literal no lima

**Descrição:** o prefixo de referência de template `"template:"` é uma constante no provider mas um literal no caminho do lima. Duplicação de conhecimento.

**Evidência:** internal/provider (constante do prefixo) vs internal/lima (literal).

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** fonte única para o prefixo (constante partilhada).

### A2-N4. Aliases de re-export em internal/lima/types.go com comment impreciso (internal/lima/types.go)

**Descrição:** `types.go` (196 linhas) tem aliases de re-export (`Arch = domain.Arch` etc.); o comment:8 ("so existing callers keep compiling") é impreciso: ZERO consumidores fora de internal/lima (busca ampla confirmou). Os aliases são inofensivos (zero custo, seguem domain automaticamente) e usados internamente; o actionável é o comment misleading + a inconsistência bare-alias vs `domain.X`. **Rebaixado de MEDIA→BAIXA** na validação (aliases são harmless).

**Evidência:** internal/lima/types.go (aliases + comment:8); busca ampla sem consumidores externos.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** esclarecer o comment ou remover aliases não usados.

### A2-N7. `iecScaled` ≡ `decimalScaled` (duplicação)

**Descrição:** as duas funções de scaling são logicamente idênticas (diferem só na base). Duplicação.

**Evidência:** internal/helpers/units.go (iecScaled/decimalScaled).

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** unificar num helper parametrizado por base.

### A2-N8. TestHostInfoJSON itera map sem ordenar → JSON não-determinístico (internal/helpers/test.go:326)

**Descrição:** `TestHostInfoJSON` itera `images map[string]string` sem ordenar → a ordem de templates no JSON de saída não é determinística. Latente: `TestParseHostInfo` só checa erros, não ordem; mas é risco de flakiness se algum teste depender da ordem. **Consolida a duplicata A6-A6.**

**Evidência:** internal/helpers/test.go:326-333.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** ordenar as chaves do map antes de iterar.

### A2-N9. `stringsFromAttrs` reimplementa loop de `stringsFromList`

**Descrição:** `stringsFromAttrs` reimplementa o loop de `stringsFromList` em vez de delegar. Duplicação menor.

**Evidência:** internal/provider (stringsFromAttrs/stringsFromList).

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** delegar para `stringsFromList`.

### A2-N10. `execLimactl` ≡ `execSSH` (duplicação)

**Descrição:** as duas funções de execução são duplicadas (verificadas byte-idênticas pelo agente). DRY.

**Evidência:** internal/lima (execLimactl/execSSH).

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** unificar num helper de execução parametrizado.

### A2-N11. Literal `"--tty=false"` em vez da constante (internal/lima/limactl_instance.go:268)

**Descrição:** o literal `"--tty=false"` aparece em limactl_instance.go:268 apesar de existir a constante `defaultTtyFalseFlag`. Duplicação de constante.

**Evidência:** internal/lima/limactl_instance.go:268; constante defaultTtyFalseFlag.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** usar a constante.

### A2-N12. `nestedObject` é alias puro de `nestedObjectAttrs`

**Descrição:** `nestedObject` é um alias puro de `nestedObjectAttrs` (indireção sem valor). KISS.

**Evidência:** internal/provider (nestedObject/nestedObjectAttrs).

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** remover o alias e usar `nestedObjectAttrs` direto.

### A3-N1. Comment cita flag `--json` inexistente em `limactl info` (internal/lima/limactl_info.go:21)

**Descrição:** o doc comment de `parseHostInfo` diz "decodes `limactl info --json` output", mas o subcomando `info` do Lima não tem flag `--json` (a saída é sempre JSON; único flag `--yq` — external/lima-source/cmd/limactl/info.go:26). O código (:13 `l.Run(ctx, "info")`) está correto; o comment pode induzir um mantenedor a adicionar flag inexistente. (Refina: a saída é JSON por default — o comment só sugere uma flag que não existe.)

**Evidência:** internal/lima/limactl_info.go:13,21; external/lima-source/cmd/limactl/info.go:19-30.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** corrigir o comment para "`limactl info` (JSON por padrão)".

### A3-N2. AGENTS.md lista `cmd/` como dir rastreado, mas não existe (AGENTS.md:59)

**Descrição:** a lista de dirs rastreados inclui `cmd/`, mas o diretório não existe na árvore (top-level real: docs/, examples/, external/, internal/, templates/, .github/). O `.gitignore` whitelista `cmd/` preventivamente; nenhuma referência a `cmd/` existe em Makefile/docs.

**Evidência:** AGENTS.md:59; árvore real (git ls-tree HEAD); .gitignore:33-34.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** remover `cmd/` da lista (ou criar o diretório se for planejado).

### A3-N3. AGENTS.md omite a exclusão `CLAUDE.md` do .gitignore (AGENTS.md:59 vs .gitignore:13)

**Descrição:** o AGENTS.md afirma "Only `*.go`, `*.yaml`, … are tracked", mas o `.gitignore:13` ignora explicitamente `CLAUDE.md` (um arquivo `*.md`), derrotando o whitelist `!*.md`. Confirmado via `git check-ignore -v CLAUDE.md`. DISTINTO de B21 (2026-12-08, omissão de `.gitignore`/`.gitmodules` da lista).

**Evidência:** AGENTS.md:59; .gitignore:13 (CLAUDE.md), :7 (!*.md); git check-ignore.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** mencionar a exclusão `CLAUDE.md` no gotcha do AGENTS.md.

### A3-N5. Mensagem user-facing hardcode ">= 2.2.1" (internal/provider/errors.go:69)

**Descrição:** a mensagem de `ErrRemoteLimactlNotFound` (errors.go:69) hardcoda ">= 2.2.1", acoplada a `minLimactlVersion` (internal/lima/consts.go:18). O fix C2 do plan 2026-12-08 (subir para 2.3.0) NÃO cobre este local → a mensagem ficaria defasada/enganosa após o fix (o usuário instalaria 2.2.1 no host remoto e falharia). **Complemento de C2** (local novo não coberto pelo grep do plan anterior).

**Evidência:** internal/provider/errors.go:69; internal/lima/consts.go:18 (minLimactlVersion).

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** tratar errors.go:69 junto com C2, ou expor o floor via domain para evitar duplicação (DRY).

### A4-7. `format` de disco sem validação em plan-time (internal/provider/resource_disk.go)

**Descrição:** qualquer string passa no `format` do `lima_disk`; o Lima rejeita fora de {qcow2, raw} só no apply. Falta validator plan-time.

**Evidência:** internal/provider/resource_disk.go (attrFormat sem validator); external/lima-source (rejeição em apply).

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** validator plan-time restringindo a {qcow2, raw}.

### A6-A5. ResizeDisk drift-correction frágil (internal/lima/service.go:453-480)

**Descrição:** o retry de drift-correction do resize é único e sem re-verificação; um retry de shrink dá erro confuso; falta KeyedLock na operação.

**Evidência:** internal/lima/service.go:453-480.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** re-verificar após retry; diagnostic claro para shrink; envolver com KeyedLock.

### A6-A7. `int64OrEnv` assimetria atributo-vs-env (internal/provider/envconfig.go:38-58)

**Descrição:** um atributo negativo/zero é silenciosamente ignorado (cai pro env, retorna 0); um env negativo dá erro (`value<0` → `errNegativeEnvValue`). Inconsistente.

**Evidência:** internal/provider/envconfig.go:38-58.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** tratar atributo negativo com erro também (ou documentar a assimetria).

### A6-A8. `lima_instances` colapsa `ssh_local_port` null→0 (internal/provider/data_source_instances.go:172-177)

**Descrição:** o data source `lima_instances` usa `SSHLocalPort: 0` como default (colapsa null→0), inconsistente com o resource (model.go:128-132 preserva null→Int64Null). Inconsistência data source vs resource.

**Evidência:** internal/provider/data_source_instances.go:172-177; internal/provider/model.go:128-132.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** alinhar (null→null no data source).

---

## ROI 0.5 — BAIXA

### A3-N4. Provider importa internal/helpers em produção vs "domain interfaces only" (internal/provider/{data_source_disks.go:10, growonly.go:9, model.go:13, resource_disk.go:15})

**Descrição:** o provider importa `internal/helpers` em código de produção (usa apenas `helpers.FormatSize`/`helpers.ParseSize`, utilitários puros — nenhuma implementação concreta de serviço, então a intenção do guardrail está preservada). Mas AGENTS.md:9 ("domain interfaces only") e :47 ("depends only on `domain` service interfaces") são literalmente inexatos.

**Evidência:** internal/provider/data_source_disks.go:10, growonly.go:9, model.go:13, resource_disk.go:15; AGENTS.md:9,47.

**Esforço:** médio — **Valor:** baixo

**Recomendação:** esclarecer o doc (domain interfaces + utilitários puros de helpers) OU mover FormatSize/ParseSize para um pacote neutro (domain/abi).

### A5-B1. `config_overrides` (escape hatch merge-last) ausente no lima_instance

**Descrição:** o reference tem `config_overrides` (external/reference-provider/internal/provider/instance_resource.go:117-130): um fragmento YAML mesclado POR ÚLTIMO, escape hatch para opções Lima sem atributo tipado, e a única forma de remover chaves contribuídas por template (ex.: `mounts: null`). Nosso schema tem `template` + `config` (config sobrepõe template), mas não há camada merge-last distinta.

**Evidência:** external/reference-provider/internal/provider/instance_resource.go:117-130; internal/provider (schema sem config_overrides).

**Esforço:** médio — **Valor:** baixo

**Recomendação:** avaliar adicionar `config_overrides` OU documentar como remover chaves de template com o `config` atual.

---

## Descartados (não viram seção — listados para rastreabilidade)

| ID | Motivo |
|---|---|
| A2-N1 (errors.go:69) | Duplicata de A3-N5 — consolidado 1x (A3-N5). |
| A6-A6 (TestHostInfoJSON) | Duplicata de A2-N8 — consolidado 1x (A2-N8). |
| A4-6 (snapshot apply/factory-reset não modelado) | Decisão documentada como intencional (ROADMAP Done: "Restore (snapshot apply) … deliberately not modeled"). |
| A5-M1 (timeouts por-recurso) | Já rastreado no ROADMAP Later:64-65. |
| A5-B2 (config_hash computed) | Já rastreado no ROADMAP Later:59-60. |
| A5-B3 (raw_status computed) | Já rastreado no ROADMAP Later:56-58. |
| A5-B4 (data sources singulares) | Já rastreado no ROADMAP Next:44-45. |

## Já cobertos pela auditoria 2026-12-08 (ainda abertos — NÃO re-reportados)

C1, C2, M1-M16, B1-B24 do plan 2026-12-08 (não executado). Re-verificados como ainda presentes no HEAD por várias áreas. O Complemento C2 é A3-N5 (errors.go:69), acima.

---

## Cobertura

Cada achado validado (A6-A1, A6-A2, A6-A3, A6-A4, A6-A5, A6-A7, A6-A8, A5-CRIT, A5-B1, A4-1…A4-5, A4-7, A3-N1…A3-N5, A2-N2…A2-N6 + A2-N7…A2-N12, A1-1…A1-11 = **42**) tem exatamente uma seção acima e mapeia para pelo menos uma task do plan `docs/superpowers/plans/2026-12-09-audit.md`.