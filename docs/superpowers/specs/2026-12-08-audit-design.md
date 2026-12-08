# Audit Design — 2026-12-08

Especificação da auditoria diária do repositório terraform-provider-lima (HEAD `ccc8409`, árvore limpa). Cobre os 42 achados validados (2 CRÍTICA, 16 MEDIA, 24 BAIXA), ordenados por ROI (valor/esforço, baixo=1/médio=2/alto=3, decrescente; empate: severidade). Totais da auditoria: 60 brutos → 42 validados → 18 não validados independentemente (3 não-achados, 10 descartados, 5 consolidados).

Plan de implementação: `docs/superpowers/plans/2026-12-08-audit.md`.

---

## ROI 3 — CRÍTICA

### C1. Ordem de env em LocalTransport.Run (internal/lima/transport.go:79-91)

**Descrição:** `LocalTransport.Run` monta `cmd.Env` como `[LIMA_HOME explícito, Environment, os.Environ(), PATH]`. A documentação do `os/exec` (confirmada via `go doc os/exec.Cmd.Env`) estabelece: "If Env contains duplicate environment keys, only the last value in the slice for each duplicate key is used" — validado empiricamente (teste: `/bin/sh` filho lê a última ocorrência). Logo, um `LIMA_HOME` exportado pelo shell (presente em `os.Environ()`, adicionado DEPOIS do explícito) sobrepõe o `lima_home` configurado no provider; o map `Environment` também perde para o ambiente herdado. Isso viola o contrato "Attributes always win" (envconfig.go:12-16): VMs são criadas no home errado sem nenhum erro. O override de PATH (linha 91) funciona justamente por vir por último.

**Evidência:** internal/lima/transport.go:79-91; internal/provider/envconfig.go:12-16; `go doc os/exec.Cmd.Env`; teste empírico de dedup.

**Esforço:** baixo — **Valor:** alto

**Recomendação:** adicionar as variáveis explícitas (LIMA_HOME/Environment) DEPOIS de `os.Environ()`, ou deduplicar por chave com precedência explícita; teste unitário com `LIMA_HOME` herdado divergente.

### C2. minLimactlVersion permite 2.2.1 mas lima_snapshot exige ≥2.3.0 (internal/lima/consts.go:18)

**Descrição:** `minLimactlVersion = "2.2.1"`, mas `DeleteSnapshot` usa `snapshot delete --id=` (limactl_snapshot.go:22) e `ListSnapshots` usa `snapshot list --json` (:30); ambos os flags só existem no v2.3.0+ (verificado via `git show v2.2.1:cmd/limactl/snapshot.go`: no v2.2.1, `delete` só tem `--tag` e `list` só tem `--quiet`). A checagem de versão (limactl.go:206-236) deixa 2.2.1 passar → operações de snapshot falham em apply; no `Create`, `snapshot create --tag` succeeds mas `FindSnapshotByTag` falha, deixando snapshot órfão fora do state TF. Quebra a promessa de suporte "Lima 2.2.1+" para o recurso snapshot.

**Evidência:** internal/lima/consts.go:18; internal/lima/limactl_snapshot.go:22,30; `git show v2.2.1:cmd/limactl/snapshot.go` (flags ausentes no 2.2.1); external/lima-source/cmd/limactl/snapshot.go:105,253 (flags presentes no 2.3.1).

**Esforço:** baixo — **Valor:** alto

**Recomendação:** elevar `minLimactlVersion` para `2.3.0` ou adicionar gate de versão por feature no `lima_snapshot` (e documentar o requisito mínimo por resource).

---

## ROI 2 — MEDIA

### M2. StopInstance sem timeout (internal/lima/service.go:404-406)

**Descrição:** `StopInstance` é a única operação de mutação do Service sem timeout: `StartInstance` usa `withStartTimeout` (396-401) e `RenameInstance`/outras usam `withTimeout`, mas `StopInstance` repassa o ctx do Terraform, que não tem deadline — um `limactl stop` pendurado (guest que não responde ao shutdown) bloqueia o apply indefinidamente.

**Evidência:** internal/lima/service.go:396-406 (contraste StartInstance×StopInstance); chamadores em internal/provider/resource_instance.go.

**Esforço:** baixo — **Valor:** médio

**Recomendação:** envolver com `s.withTimeout` (ou adicionar opção `StopTimeout` espelhando `StartTimeout`).

### M3. ListInstance classifica not-found por substring da string formatada (internal/lima/limactl_instance.go:164)

**Descrição:** `ListInstance` classifica `ErrInstanceNotFound` com `strings.Contains(err.Error(), "unmatched instances")` sobre a string de erro formatada completa; se o Lima mudar o texto da mensagem, o sentinel silenciosamente deixa de ser retornado → pollers de ausência dão timeout e o Read falha em vez de remover o recurso do state. O pacote já tem `isErrorReason`/`hasCommandErrorReason` (limactl.go:552-559) que casam contra a mensagem sanitizada do `commandError`.

**Evidência:** internal/lima/limactl_instance.go:160-168; internal/lima/limactl.go:540-559.

**Esforço:** baixo — **Valor:** médio

**Recomendação:** usar `isErrorReason(err, ErrInstanceNotFound, "unmatched instances")` ou `errors.As` em `*commandError` casando `Stderr`.

### M11. Defaults duplicados + constantes mortas (main.go:37-40 + internal/provider/constants.go:232-234)

**Descrição:** os defaults `"limactl"`/`".lima"` estão definidos em `main.go:37-40` (usados) e `internal/lima/consts.go` (usados), e há 3 constantes MORTAS em `internal/provider/constants.go:232-234` (`defaultLimactlPath`, `defaultLimaHomeDir`, `defaultTerraformAddr` — grep confirmado sem uso no repo; `main.go:55` hardcoda o registry addr). Duas fontes de verdade para os mesmos defaults; a cópia morta induz erro. Consolida o achado bruto da Área 6 #6 (duplicata).

**Evidência:** main.go:37-40,55; internal/provider/constants.go:232-234; internal/lima/consts.go:12,33-35; grep sem uso das constantes do provider.

**Esforço:** baixo — **Valor:** médio

**Recomendação:** manter fonte única (defaults em `lima/consts.go`, aplicados pelo factory) e remover as constantes mortas de `internal/provider/constants.go` (ou exportá-las e usá-las em `main.go`, inclusive o `Address` do `ServeOpts`).

### M13. Versão "tested up to 2.3.0" defasada em 3 arquivos (README.md:160, CONTRIBUTING.md:77, templates/index.md.tmpl:120)

**Descrição:** os três locais manuais dizem "tested up to 2.3.0", mas README.md:15 diz "2.3.1" e `consts.go:21` tem `maxTestedLimactlVersion = "2.3.1"`. O README está internamente inconsistente; `docs/index.md` (gerado) herda do template. Consolida a Área 4 #9 (duplicata).

**Evidência:** README.md:15 vs :160; CONTRIBUTING.md:77; templates/index.md.tmpl:120; internal/lima/consts.go:21.

**Esforço:** baixo — **Valor:** médio

**Recomendação:** atualizar os 3 locais manuais para 2.3.1 e regenerar docs via `make docs`.

### M14. Alvo inexistente `make cover_view` (CONTRIBUTING.md:88)

**Descrição:** CONTRIBUTING.md:88 manda rodar `make cover_view`, que não existe; o alvo da Makefile é `coverage_view` (linha 173). README.md:185 já usa o nome correto.

**Evidência:** CONTRIBUTING.md:88; Makefile:173 (`coverage_view`); README.md:185.

**Esforço:** baixo — **Valor:** médio

**Recomendação:** corrigir o nome em CONTRIBUTING.md.

### M15. Tabela Data Sources do README omite `lima_templates` (README.md:134-142)

**Descrição:** a tabela lista `lima_host`, `lima_instances`, `lima_disks`, `lima_networks`, `lima_hosts` — falta `lima_templates`, que existe (`data_source_templates.go`, registrado em `provider.go` DataSources) e está no ROADMAP Done.

**Evidência:** README.md:134-142; internal/provider/data_source_templates.go; internal/provider/provider.go (registro).

**Esforço:** baixo — **Valor:** médio

**Recomendação:** adicionar `lima_templates` à tabela.

### M16. ROADMAP Done diz `provisions` (plural); schema é `provision` (singular) (ROADMAP.md:250-253)

**Descrição:** a seção Done diz "`mounts`, `port_forwards`, `provisions` as `ListNestedAttribute`" e "`provisions` support"; o atributo real do schema é `provision` (singular, `attrProvision = "provision"` em constants.go:164). docs/resources/instance.md também usa o singular.

**Evidência:** ROADMAP.md:250-253; internal/provider/constants.go:164.

**Esforço:** baixo — **Valor:** médio

**Recomendação:** corrigir ROADMAP para `provision` (singular).

---

## ROI 2 — BAIXA

### B1. SRP: model.go com 1705 linhas (internal/provider/model.go:1)

**Descrição:** o arquivo mistura structs de modelo, decodagem model→domain (`*FromList`/`*FromObject`), getters de atributos e builders domain→object para reconciliação; o próprio arquivo já marca essas seções com comentários de divisória.

**Evidência:** internal/provider/model.go (wc -l = 1705); divisórias de seção existentes.

**Esforço:** baixo — **Valor:** médio

**Recomendação:** dividir em `model.go`/`model_decode.go`/`model_encode.go` seguindo as divisórias existentes.

### B2. ImportState/refresh duplicados entre resources (resource_instance.go:903, resource_disk.go:255, resource_network.go:210)

**Descrição:** `ImportState` com corpo idêntico (splitResourceID + passthrough + SetAttribute host/name) em instance/disk/network; 4 `refreshX` quase idênticos com o mesmo guard nil-defensivo; guard "Provider Not Configured" repetido.

**Evidência:** internal/provider/resource_instance.go:903-918; resource_disk.go:255-270; resource_network.go:210-225; refreshX em resource_instance.go:1273, resource_disk.go:273, resource_network.go:228, resource_snapshot.go:382.

**Esforço:** baixo — **Valor:** médio

**Recomendação:** extrair `importHostQualifiedName` e um helper de refresh genérico em `hostresource.go`.

### B15. Faltam computed `ssh_user` e `lima_version` no lima_instance (internal/provider/model.go)

**Descrição:** o reference provider expõe `ssh_user` e `lima_version` (derivados de `config.user.name`); os dados já existem no domain (`LimaVersion`, `Config.user`) mas `ApplyInstance` não os expõe.

**Evidência:** external/reference-provider/internal/provider/instance_resource.go:325-331,359-365; internal/domain/types.go (LimaVersion, Config.user); internal/provider/model.go (ApplyInstance sem os campos).

**Esforço:** baixo — **Valor:** médio

**Recomendação:** expor `ssh_user` e `lima_version` como atributos computed.

### B17. Repo layout do AGENTS.md omite docs/, examples/, templates/ (AGENTS.md:7-16)

**Descrição:** a seção "Repo layout" lista main.go, internal/* e external/*, mas omite os diretórios top-level `docs/`, `examples/` e `templates/` (que existem e são referenciados em outras partes do arquivo; `templates/` é crítico — docs são gerados dele).

**Evidência:** AGENTS.md:7-16; árvore real (docs/, examples/, templates/ presentes).

**Esforço:** baixo — **Valor:** médio

**Recomendação:** adicionar os diretórios faltantes ao layout.

---

## ROI 1.5 — MEDIA

### M5. `format` do disco confunde solicitado vs real (resource_disk.go:58 + model.go:148-150)

**Descrição:** em hosts vz (padrão macOS) qcow2→raw converge e `ApplyDisk` sobrescreve `model.Format` com o formato reportado pelo Lima em todo refresh → um `format = "qcow2"` explícito diverge do state após refresh e pode gerar plano de substituição espúrio (RequiresReplace) que destrói o conteúdo do disco. O reference provider separa `format` (RequiresReplace) de `actual_format` (computed).

**Evidência:** internal/provider/resource_disk.go:58; internal/provider/model.go:148-150; external/reference-provider/internal/provider/disk_resource.go:72-97.

**Esforço:** médio — **Valor:** alto

**Recomendação:** adicionar `actual_format` computed e parar de sobrescrever o `format` do usuário no refresh. (ROADMAP Later já lista "actual_format" — esta auditoria eleva a severidade pelo risco de perda de dados.)

### M8. SRP: resource_instance.go com 1808 linhas (internal/provider/resource_instance.go:43)

**Descrição:** o arquivo mistura schema (43-726), orquestração CRUD (728-918), validação de template no ModifyPlan (920-1090) e orquestração de edit/power-state (1092-1808).

**Evidência:** internal/provider/resource_instance.go (wc -l = 1808).

**Esforço:** médio — **Valor:** alto

**Recomendação:** dividir em `resource_instance_schema.go` / `resource_instance_edit.go` / `resource_instance_template.go`, mantendo só CRUD no arquivo do resource.

### M10. DRY em internal/lima/service.go (service.go:312 e análogos)

**Descrição:** branching `if s.KeyedLock != nil` copiado 10x (linhas 312,348,362,415,433,487,618,632,683,706 — grep -c confirmado); resolução de config 3x (299-308,337-346,567-576); 4 pollers `waitFor*Absence/Presence` (827-888) são cópias da mesma lógica differing só na função de list e no sentinel.

**Evidência:** internal/lima/service.go (grep `KeyedLock != nil` = 10 ocorrências).

**Esforço:** médio — **Valor:** alto

**Recomendação:** extrair `s.withLock(key, fn)`, `s.resolveConfig(ctx, cfg)` e um helper genérico `waitForPresence/absence(listFn, notFound)`.

### M12. Seção Commands do AGENTS.md defasada (AGENTS.md:23-35)

**Descrição:** a seção lista só 9 alvos; a Makefile tem 35 (grep confirmado): `update`, `update-brew`, `update-mise`, `update-go`, `version-sync`, `version-sync-go`, `version-sync-lima`, `version-sync-submodules`, `automation-worktree-clean/-add`, `automation-commit`, `automation-merge`, `automation-sync-main`, `automation-worktree-remove`, `clean`, `clean_bin`, `clean_coverage`, `clean_misc`, `clean_cache`, `inspect`, `inspect_instance/-disk/-network`, `coverage_view`, `install`, `uninstall`. A fonte de verdade dos guardrails está defasada vs a Makefile.

**Evidência:** AGENTS.md:23-35; Makefile (35 alvos via grep `^[a-z][a-z_-]*:`).

**Esforço:** médio — **Valor:** alto

**Recomendação:** adicionar os alvos faltantes (ou no mínimo `update`/`version-sync`/`inspect`/`clean`) à seção Commands.

---

## ROI 1 — MEDIA

### M1. AwaitSharedSetup segura o lock do home durante toda a operação (internal/lima/keyed-lock.go:94-101)

**Descrição:** divergência código×contrato: `AwaitSharedSetup` segura o lock do home (`defer mutex.Unlock(sharedKey)`) durante TODA a operação, mas o doc comment (87-98) descreve unlock após o primeiro create para os subsequentes rodarem em concorrência sob locks per-instância. Na prática toda mutação que passa por `AwaitSharedSetup` (service.go:313,349,363,416,434...) é serializada pelo lock do home, neutralizando o paralelismo por-instância que o KeyedLock existe para prover.

**Evidência:** internal/lima/keyed-lock.go:87-101; internal/lima/service.go:313,349,363,416,434.

**Esforço:** médio — **Valor:** médio

**Recomendação:** implementar o unlock antecipado documentado (ou corrigir o comment/AGENTS.md) e adicionar teste que prove concorrência entre instâncias distintas.

### M4. validateSocketPath é código morto (internal/lima/limactl.go:607-633)

**Descrição:** o doc comment promete "actionable plan-time error", mas a única chamada em todo o repo é o export de teste (export_test.go:131-133); `ErrSocketPathTooLong` (errors.go:44) sem uso em produção. Nomes longos + LIMA_HOME profundo falham no meio do apply com erro confuso do Lima, em vez do diagnóstico em plan-time que o comment promete.

**Evidência:** internal/lima/limactl.go:607-633; internal/lima/export_test.go:131-133; internal/lima/errors.go:42-44.

**Esforço:** médio — **Valor:** médio

**Recomendação:** conectar a validação ao caminho de criação (Service.CreateInstance ou ModifyPlan do resource de instância, com host/lima_home resolvidos) ou remover a função e o sentinel.

### M6. `disk import` implementado mas não exposto (internal/provider/resource_disk.go:29-85)

**Descrição:** `limactl disk import` está implementado na camada de serviço (limactl_disk.go:44, service.go:507, domain/interfaces.go:8) mas NÃO é exposto por nenhum resource (schema `lima_disk` sem atributo source/import; `ImportDisk` sem chamador em produção — só fakes em teste). Além disso o README.md:129 afirma "Create, resize, import, and delete Lima disks" — over-promise.

**Evidência:** internal/lima/limactl_disk.go:44; internal/lima/service.go:507; internal/domain/interfaces.go:8; internal/provider/resource_disk.go:29-85; README.md:129.

**Esforço:** médio — **Valor:** médio

**Recomendação:** adicionar atributo `source` create-only roteando para `ImportDisk`, OU remover a superfície de serviço não utilizada e corrigir o README.

### M7. Flags de autostart não declaráveis (internal/lima/limactl_instance.go:113-117)

**Descrição:** `limactl autostart enable` suporta `--condition=boot`, `--user` e `--keep-alive=false` (external/lima-source/cmd/limactl/autostart.go:29-40); o provider chama `autostart enable <name>` sem nenhum flag e o schema expõe apenas o atributo booleano `autostart`. Autostart em boot (LaunchDaemon macOS p/ headless) e controle de keep-alive não são declaráveis.

**Evidência:** external/lima-source/cmd/limactl/autostart.go:29-40; internal/lima/limactl_instance.go:113-117; internal/provider/resource_instance.go (schema autostart booleano).

**Esforço:** médio — **Valor:** médio

**Recomendação:** adicionar atributos `autostart_condition`/`autostart_user`/`autostart_keep_alive` (ou objeto aninhado) e propagar os flags na chamada.

### M9. Semântica "declared vs live" duplicada (listedit.go:225,299,359 + instancereconcile.go:244,331,397)

**Descrição:** a comparação está implementada 2x em paralelo (`mountMatchesLive`/`portForwardMatchesLive`/`diskMatchesLive` — guard de no-op do edit — vs `reconcileMountFields`/`reconcilePortForwardFields`/`reconcileDiskFields` — drift reconciliation), além de tríades quase idênticas por tipo (`preserved*`, `merge*`, `*EditIsNoOp`, `findMatching*`, `applyXListEdit`, `declaredX`). Adicionar um campo a `MountShape` exige editar ~8 lugares sincronizados; as duas implementações de comparação podem divergir silenciosamente.

**Evidência:** internal/provider/listedit.go:225,299,359; internal/provider/instancereconcile.go:244,331,397; tríades em listedit.go:89,107,127,151,174,199,387,413,439,401,427,453 e resource_instance.go:1691,1721,1751,1778,1787,1796.

**Esforço:** alto — **Valor:** alto

**Recomendação:** unificar com um comparador/identity genérico (o `listReconciler` já demonstra o padrão genérico) ou uma tabela de campos compartilhada.

---

## ROI 1 — BAIXA

### B3. time.After dentro do loop de retry (internal/lima/poller.go:122)

**Descrição:** cada iteração aloca um timer que nunca é parado, retendo o canal até disparar (até `MaxRetries` = 120 iterações). Impacto pequeno, mas é vazamento de recursos evitável em código de polling de longa duração.

**Evidência:** internal/lima/poller.go:122.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** criar o timer fora do loop e `Reset`/`Stop` a cada iteração, mantendo o `select` com `ctx.Done()`.

### B4. home[2:] panica se home == "~" (internal/lima/limactl.go:617)

**Descrição:** `strings.HasPrefix(home, "~")` seguido de `home[2:]` panica (`slice bounds out of range [2:1]`) quando `home == "~"` exato; `home == "~user"` também é expandido incorretamente. Inalcançável hoje (código morto, ver M4), mas torna-se vivo se a validação for conectada — `lima_home = "~"` é entrada plausível do usuário.

**Evidência:** internal/lima/limactl.go:614-619; testes cobrem apenas `"~/..."` e `"~/"`.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** usar `strings.TrimPrefix(home, "~")` (ou guard de `len(home) > 1`) e tratar `~user` explicitamente.

### B5. Doc comment deslocado (internal/lima/service.go:779-781)

**Descrição:** "// withTimeout creates a context with the configured service timeout." está acima de `applyCreateControls` (782), enquanto o `withTimeout` real (804) fica sem doc comment.

**Evidência:** internal/lima/service.go:779-804.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** mover o comment para `withTimeout` e dar a `applyCreateControls` o próprio.

### B6. buildFlags/RequiredFlags/Hash sem consumidor de produção (internal/lima/config-router.go:154)

**Descrição:** `buildFlags` sempre retorna nil → `ResolvedConfig.RequiredFlags` sempre nil em produção (append vazio em limactl_instance.go:47); `ResolvedConfig.Hash` é calculado a cada Resolve mas nunca é lido por código de produção (grep `.Hash` sem leitores não-teste).

**Evidência:** internal/lima/config-router.go:103,154; internal/domain/types.go:827-828; internal/lima/limactl_instance.go:47.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** remover `buildFlags`/`RequiredFlags`/`Hash` ou documentar o consumidor pretendido.

### B7. API exportada usada só por testes (internal/lima/poller.go, keyed-lock.go, service.go)

**Descrição:** `PollOption`/`WithTimeout`/`WithRetries`/`WithInitialDelay` e o wrapper exportado `Poll`; `LockHomeInstance`/`UnlockHomeInstance`/`LockKey`; `NewDefaultService`; `helpers.ImageLocations` (os métodos de domain são os usados); `internal/lima/options.go` é arquivo só-comentário.

**Evidência:** internal/lima/poller.go:26,59-87; keyed-lock.go:30-47; service.go:189; internal/helpers/units.go:285; internal/lima/options.go.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** remover ou tornar unexportado o que produção não consome.

### B8. Service.Options guarda campos nunca lidos (internal/lima/service.go:148)

**Descrição:** `Service.Options` guarda `Controller`, `ConfigRouter` e `Poller` (option structs construídos em 274-279) que nunca são lidos em lugar nenhum; só `Options.KeyedLock.DefaultSharedSetupKey` tem consumidor.

**Evidência:** internal/lima/service.go:148,274-279; grep de leitura dos campos sem ocorrências de produção.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** remover os campos não usados de `ServiceOptions`.

### B9. resourceClient/dataSourceClient quase idênticas (internal/provider/provider.go:241-282)

**Descrição:** as duas funções têm a mesma lógica de nil e o mesmo diagnóstico, diferindo só dos tipos de request/response e do texto do summary.

**Evidência:** internal/provider/provider.go:241-257,266-282.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** extrair helper compartilhado recebendo `ProviderData` + rótulo.

### B10. Wrappers de 1 linha que só delegam (internal/lima/limactl.go:603, config-router.go:279,514,562)

**Descrição:** `sortedMap`→`helpers.SortedMap`, `filterZeroValues`, `deepCopy`, `hashDocument` só delegam para helpers sem adicionar comportamento; `export_test.go` já chama `helpers` diretamente.

**Evidência:** internal/lima/limactl.go:603-605; internal/lima/config-router.go:279-281,514-516,562-564.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** inlinar as chamadas e remover os wrappers.

### B12. Exceção usetesting no .golangci.yaml vs guardrail do AGENTS.md (.golangci.yaml:12-16)

**Descrição:** o arquivo contém `exclusions.rules` excetuando o linter `usetesting` para testes de aceitação em `internal/lima/`, com justificativa documentada no próprio arquivo (t.TempDir() → paths longos p/ UNIX sockets) e marcada "conforme autorizado". Diverge do guardrail literal do AGENTS.md ("Do not edit .golangci.yaml" / "No nolint exceptions").

**Evidência:** .golangci.yaml:6-16; AGENTS.md (Key design rules).

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** documentar no AGENTS.md que exceções escopadas e justificadas em `.golangci.yaml` são aceitáveis (alinhando guardrail e realidade), em vez de remover a exceção justificada.

### B13. `limactl stop --force` não exposto (external/lima-source/cmd/limactl/stop.go:26)

**Descrição:** `StopInstance` invoca `stop` simples (limactl_instance.go:75-79). Impacto limitado (start se auto-recupera de host agent stale), mas uma instância realmente travada não pode ser forçada declarativamente.

**Evidência:** external/lima-source/cmd/limactl/stop.go:26; internal/lima/limactl_instance.go:75-79.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** retry com `--force` quando o stop gracioso falhar, ou opção `force_stop`.

### B14. lima_network sem validação cruzada mode/gateway/interface (internal/provider/resource_network.go:49-63)

**Descrição:** o Lima impõe combinações mode/flags em tempo de CLI (`bridged` exige `--interface` e rejeita `--gateway`; `user-v2`/`host`/`shared` exigem `--gateway` e rejeitam `--interface`, network.go:203-238), mas o resource marca `mode`/`gateway`/`interface` todos Optional sem validação cruzada → combinações inválidas só falham em apply.

**Evidência:** internal/provider/resource_network.go:49-63; external/lima-source/cmd/limactl/network.go:203-238.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** validar a combinação no caminho validate/plan do resource.

### B16. Falta atributo de provider `environment` (internal/provider/envconfig.go:17)

**Descrição:** o reference provider tem um map `environment` mesclado em toda invocação do `limactl` (provider.go:148-154); o envconfig atual só suporta fallbacks `TF_LIMA_*`/`LIMA_HOME`, sem forma de injetar env no limactl.

**Evidência:** external/reference-provider/internal/provider/provider.go:148-154; internal/provider/envconfig.go:17.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** adicionar atributo `environment` (map<string>) mesclado no ambiente do limactl. (Atenção: deve ser adicionado DEPOIS de `os.Environ()` no transport — ver C1.)

### B18. ROADMAP Done "Example expansions" omite k8s e multi-host (ROADMAP.md:202-204)

**Descrição:** a entrada lista `examples/basic`, `mounts`, `provisioning`, `data-sources`, `disks` e `snapshot`, mas omite `examples/k8s` e `examples/multi-host`, ambos existentes e validados em CI.

**Evidência:** ROADMAP.md:202-204; ls examples/ (k8s, multi-host presentes).

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** adicionar `k8s` e `multi-host` à lista.

### B19. Tabela Make targets do README omite alvos existentes (README.md:173-188)

**Descrição:** a tabela omite `update*`, `version-sync*`, `automation-*`, `inspect*`, `uninstall`, `clean_bin/clean_coverage/clean_misc/clean_cache`.

**Evidência:** README.md:173-188; Makefile (35 alvos).

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** adicionar ao menos os alvos relevantes para usuários (`inspect`, `uninstall`, `update`).

### B20. Seção Make targets do CONTRIBUTING omite alvos existentes (CONTRIBUTING.md:79-92)

**Descrição:** omite `docs`, `docs-check`, `update*`, `version-sync*`, `inspect*`, `uninstall` (e usa o nome errado `cover_view` — ver M14).

**Evidência:** CONTRIBUTING.md:79-92; Makefile.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** adicionar os alvos faltantes.

### B21. Gotcha .gitignore do AGENTS.md incompleto (AGENTS.md:59)

**Descrição:** a lista de padrões rastreados omite `.gitignore` e `.gitmodules`, que o `.gitignore` real também whitelista (`!.gitignore`, `!.gitmodules`).

**Evidência:** AGENTS.md:59; .gitignore (`!.gitignore`, `!.gitmodules`).

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** adicionar `.gitignore` e `.gitmodules` à lista.

### B22. "~80 linters" no AGENTS.md; contagem real é 112 (AGENTS.md:60)

**Descrição:** a contagem da seção `enable` do `.golangci.yaml` é 112 (confirmado via parsing).

**Evidência:** AGENTS.md:60; .golangci.yaml (112 linters na seção enable).

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** atualizar o número (ou remover a precisão).

### B23. Claim absolutista "Lima itself only runs on macOS" (templates/index.md.tmpl:122, README.md:17)

**Descrição:** o ROADMAP:71-75 reconhece que o Lima roda em Linux com qemu e declara explicitamente que o item de Linux host support "Supersedes the README claim that 'Lima itself only runs on macOS'". Os dois locais ainda fazem o claim absolutista.

**Evidência:** templates/index.md.tmpl:122; README.md:17; ROADMAP.md:71-75.

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** suavizar o claim ("primarily targets macOS") nos 2 locais.

### B24. `limactl disk unlock` sem contraparte no provider (external/lima-source/cmd/limactl/disk.go:318-336)

**Descrição:** recuperação emergencial de disco travado após force stop; nicho (o provider nunca faz force stop).

**Evidência:** external/lima-source/cmd/limactl/disk.go:318-336; internal/provider/resource_disk.go (sem contraparte).

**Esforço:** baixo — **Valor:** baixo

**Recomendação:** documentar a recuperação manual (`limactl disk unlock`) na documentação do resource.

---

## ROI 0.5 — BAIXA

### B11. Geração de condições shell duplicada na infra de teste (internal/helpers/test.go:56,119,258)

**Descrição:** `CreateFakeCommand`, `CreateFakeCommandWithExit` e `buildStatefulCase` reconstruem cada um a mesma geração de condições shell `if [ $1 = "x" ] && ...` (~15 linhas copiadas 3x).

**Evidência:** internal/helpers/test.go:56-99,119-171,258-306.

**Esforço:** médio — **Valor:** baixo

**Recomendação:** extrair um builder compartilhado de casos de script.

---

## Cobertura

Cada achado validado (C1-C2, M1-M16, B1-B24 = 42) tem exatamente uma seção acima e mapeia para pelo menos uma task do plan `docs/superpowers/plans/2026-12-08-audit.md`.
