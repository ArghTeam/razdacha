# Singbox — log

<!-- Dated entries appended by the scribe agent, newest first. -->
<!-- Schema: `## YYYY-MM-DD` then `### <ref> — <title>` with Changed / New surface / Beware. -->

## 2026-11-05

### #313 — recover visible names for numeric REALITY TCP destinations

**Changed:** Added bounded TLS/HTTP route sniffing before shared destination sets
for numeric IPv4 authenticated REALITY flows, retaining the original destination,
source scope, private/admin guards and whole-client exit precedence.

**Decision:** [ADR 0037](../../docs/decisions/0037-reality-visible-tcp-names.md)
extends ADR 0032; no decision is superseded.

**Validation:** Full singbox package tests, race-enabled focused regressions and
Linux-target lint passed. Pinned-runtime synthetic flows covered TLS (including
delayed fragmented ClientHello), HTTP, source isolation, original IP preservation,
private/gateway rejection and a silent-stream 300 ms timeout.

**Beware:** This is visible TCP name recovery only. No QUIC sniffing, ECH recovery,
Android TUN validation or broad IP-based website matching is claimed. Gateway DNS
through the proxy remains required for the supported selective-routing profile.


### #310 — owned REALITY exit verification

**Changed:** Recorded live whole-client IPv4 TCP/UDP and client-facing TCP/UDP DNS observations
through actual RAC REALITY ingress and a separately owned VLESS/REALITY exit.
Exit outage failed all four probes while direct controls remained reachable;
recovery passed fresh probes. Normal DoH and HTTPS returned the DO public address.
The normal exit and an unassigned reusable tunnel remain; temporary client,
session, fixtures and test-port exceptions were removed, preserving existing state.

**Beware:** No runtime behavior or ADR contract changed. Client tests replaced
only exported inbounds with loopback test ports, without OS TUN/system routing.
Capture claims cover finite windows; recovery captured 102 of 137 filter-received
packets. Selective destination-rule DNS, reboot, arbitrary L3/IPv6 and general
DPI resistance were not established. See the [completed record](../../tasks/done/310-owned-reality-egress.md).

### #308 — pending REALITY profile delivery

**Changed:** Dedicated profile delivery can export validated saved credentials before
Apply, with independent downloadability and coherent activation/revision headers.
Active clients retain committed endpoints. Pending exports do not admit runtime users.

**Beware:** Explicit Apply still activates access. Guarded/uncertain/revoked states
and existing secret lifetime protections remain enforced. See ADR 0036.


## 2026-10-21

### #262 — hostname WireGuard chains initialize fixed parents safely

**Changed:** Generate deterministic singleton selectors only for hostname WireGuard children detouring through WireGuard parents; preserve peer/DNS/route/source policy. Materialize chain clones after confirming an actual routed rule. Literal/non-WireGuard parent detours remain unchanged.
**Decision:** [ADR 0030](../../docs/decisions/0030-wireguard-parent-startup-alias.md) clarifies ADR 0012 without replacing chain clones.
**Validation:** Generator regressions cover policy/key/address preservation, deduplication/collisions, unavailable/orphan/empty rules and pool pruning. A pinned-runtime test verifies cached direct/deleted exits cannot escape the fixed parent. Private isolated startup observations are described without provider identities in the task specification. Actual candidate-generated frozen-source preparation and isolated startup/shutdown passed; see the [completed specification](../../tasks/done/262-hostname-wireguard-chain.md). No deployment or version bump is part of this change.

## 2026-10-20

### #215 — preserve selected scope after peer deletion

**Changed:** Skip selected rules without existing source addresses before any route, reject, chain or set construction. Disabled surviving clients retain scoped rejection.
**Decision:** [ADR 0026](../../docs/decisions/0026-peer-deletion-preserves-scope.md).
**Validation:** Local tests/static checks and controlled four-case wire observations completed on `14e28b3`: two fixed passes and two positively proven original-base broadening failures, with 114 zero-drop capture barriers. See the [completed specification](../../tasks/done/215-safe-peer-deletion.md) for evidence and limits. Final documentation/evidence review and current CI remain merge gates.

## 2026-10-19

### #222 — Separate immediate DNS matching from destination CIDRs

**Changed:** Manual/plain DNS projections contain domains only; complete route
sets and source-peer constraints remain. Empty projections omit DNS actions.
Diagnostics retain possible CIDR routes after real DNS answers.
**Decision:** ADR 0024 clarifies ADR 0013; native predicates stay unchanged and
remain part of #220. Actual pinned-runtime regression fails on the original base
and passes on the fix. The isolated wire run on `2c18017` reached eight expected
baseline DNS refusals and eight fixed passes; config/nft restoration, restart and
cleanup passed without a product deployment. Attempt 1 remains incomplete/failed.
The nonce barrier covers queued observations; no packet-drop statistics or universal
leakage guarantee is claimed. See [completed evidence](../../tasks/done/222-dns-rule-scope.md).
Separate independent pre-run and final reviews remain required.


## 2026-08-21

### #202 — отсеянный член пула не доходит до конфига

**Changed:** `internal/singbox/pool.go`, `pool_reject.go`, `tunnel.go` — `selectPoolServers` гонит состав через `store.PoolFilter` на пути от БД к конфигу.
**Beware:** фильтра на обходе каталога мало. Пока обход не удался ни разу, конфиг собирается из сохранённого состава, а при мёртвом источнике оно живёт сколько угодно — РФ-нода пережила бы апгрейд.

## 2026-08-18

### #194 — потолок пула 16 → 64

**Changed:** `poolMaxServers` 16 → 64 (равен `lists.PoolConfigServers`, `TestPoolConfigWindowAgrees`). Цена — 64 outbound'а и 64 пробы каждые `PoolTestInterval`, внутри процесса.

### #187 — пул терпит битого участника

**Changed:** `apply.go` цикл: `check` упал на участнике пула → его выкидывают, конфиг пересобирается, окно доберётся (ADR 0019); `pool_reject.go` — `outbound[N]`→тег→сервер.
**Beware:** строго `source==pool`; ручной туннель валит применение; `endpoint[N]` пулу не принадлежит.

### #183 — reality без fp получает uTLS chrome

**Changed:** `parse_url.go`: при включённом `Reality` ставится `uTLS` (fp из ссылки или `chrome`) — без uTLS sing-box валит весь конфиг, и один такой ключ блокировал общий пул #181 (класс #176).

## 2026-08-17

### #176 — неподдерживаемый flow отбраковывается разбором

**Changed:** `parse_url.go` (vless) валидирует `flow` — только `""` и `xtls-rprx-vision`, иное → `ErrParse` (как `encryption`).
**Beware:** легаси-flow из подписки (`xtls-rprx-vision-udp443`) иначе ронял весь конфиг и блокировал 5 из 7 страновых пулов.

## 2026-08-15

### #149 — отказ правила виден в панели

**Changed:** экспортированы `FakeIPRange()` и `RuleInConfig(rule, plain)` в `internal/singbox/ruleset.go` — второй считает через тот же `buildRuleSets`, что генератор.
**New surface:** `FakeIPRange()`, `RuleInConfig(rule, plain)`.
**Beware:** `TestRuleInConfigAgreesWithGenerator` — сторож против расхождения с генератором.

### #153 — тип пула больше не хардкодится в разборе
**Changed:** `parseCatalogURL` в `internal/singbox/parse.go` больше не проставляет `Type` — у `Source: pool` он всегда пуст, тип назначает драйвер каталога.

## 2026-07-28

### #128 — ключ из каталога не отключает проверку сертификата

**Changed:** `forceCertVerify` в `pool.go` гасит `insecure` у участников пула через `OutboundTLSOptionsWrapper` — покрывает все протоколы с TLS сразу.
**Beware:** гасится в сборке пула, а не в `parse_url.go`: разбор один на все источники, и для ручной вставки флаг — законное решение пользователя. Обратный перенос закреплён тестом.

### #130 — правило с недоступным туннелем отказывает

**Changed:** пять веток `continue` в `generate.go` заменены на `reject` в обоих наборах правил (ADR 0013); `routeRule` и `dnsRuleFor` получили признак отказа. Эталоны `full.json` и `chain.json` поехали.
**Beware:** отказ пиров сохраняет адреса **выключенных** пиров в `source_ip_cidr` — пустой список означал бы «для всех» и оборвал бы трафик остальных.

### #124 — ссылка с ключом больше не пишется в лог

**Changed:** `pool.go` пишет `хост:порт` вместо полной ссылки; хост берётся ручным разбором.
**Beware:** не `url.Parse` — он спотыкается о не-ASCII в логин-части, а у `ss://` там бывает base64 со всем ключом.

### #117 — аудит утечек: что нашлось в слое

**Changed:** ничего в коде — разбор по коду, `docs/research/security-audit-2026-07.md`.
**Beware:** `route.final = direct-out` делал пропуск правила утечкой, а не отказом — закрыто ADR 0013 и #130, устройство отказа в инвариантах слоя. Осталось: `allowInsecure` из ключа публичного каталога снимает проверку сертификата (#128).

### #107 — снятие устройства WARP у Cloudflare

**Changed:** `warp.go` — `Unregister(ctx, deviceID, accessToken)` и сентинел `ErrWARPUnregisterRejected` отдельно от `ErrWARPRejected`.
**Beware:** два сентинела вместо одного с подстановкой операции: слой api снимает префикс сентинела и собирает из остатка фразу для панели, поэтому операция внутри детали дала бы «отказ в регистрации (регистрация, код …)».

### #99 — цепь «туннель → WARP» через detour

**Changed:** `singbox.go` — `ChainTag`; `tunnel.go` — `chainEndpoint`, клон с `detour`; `generate.go` — сбор и дедупликация пар. Эталон `testdata/chain.json` гоняется настоящим `sing-box check` в CI.
**Beware:** устройство цепи — в инвариантах слоя. На стенде цепь «пул → WARP» дала адрес Cloudflare, тот же пул без цепи — адрес своего сервера.

## 2026-07-27

### #100 — регистрация WARP у Cloudflare

**Changed:** `internal/singbox/warp.go` — устройство регистрируется запросом к `api.cloudflareclient.com`, ответ собирается в обычный `.conf` и идёт через тот же `Parse`; хост в домене `cloudflareclient.com` метится как `source = warp`.
**Beware:** `wgcf` в цепочку демона не тянем — та же причина, что у `wg` и `nft`. Путь сборки endpoint один: кнопка и ручная вставка разойтись не могут.

### #98 — WireGuard Reserved разбирается из `[Peer]`

**Changed:** `buildPeer` в `parse_wireguard.go` читает `Reserved` из `[Peer]` (числа через запятую или base64) в `option.WireGuardPeer.Reserved`; отсутствие поля законно.
**Beware:** на стенде WARP работает и **без** `reserved` — тот же адрес и задержка, а контроль с битым ключом даёт `down`. Поле разбирается ради совместимости, не потому что без него пакеты отбрасываются.


## 2026-07-26

### #62, #66, #68 — пул разворачивается в группу urltest

**Changed:** `internal/singbox/{pool,tunnel,generate,parse}.go` — включённый пул даёт N vless-outbound'ов плюс `urltest` под тегом туннеля (ADR 0010).
**New surface:** `PoolMembers(store.Tunnel)` — тег участника → сервер. `PoolTestInterval` = 3 минуты.
**Beware:** порядок отбора и потолок участников — в инвариантах слоя; пересортировка по пингу была дефектом #68.

### трафик — селективность проверена вживую

**Changed:** на стенде прошла полная цепочка: FakeIP → метка nft → tproxy → sing-box → туннель; прямой трафик уходит masquerade с адресом сервера.
**Beware:** для первого применения нужен `reload-or-restart` — sing-box ещё не запущен. Ошибку окружения нельзя отдавать как `invalid_config`.


## 2026-07-25

### #3 — генератор конфига из состояния БД

**Changed:** `internal/singbox/{generate,dns,tunnel,ruleset}.go` — сборка `option.Options` из снимка состояния; доки 02 и 04 приведены к реализации.
**New surface:** `Generate(store.Snapshot)` и `Marshal(option.Options)`.
**Beware:** `sing-box check` ещё не вызывается; правило с одним plain-списком в конфиг не попадёт — пути для plain-списков доменов нет.

### #4 — парсеры proxy-URL и WireGuard .conf

**Changed:** `internal/singbox/parse*.go` — разбор vless/ss/trojan/hysteria2/socks и INI WireGuard; зависимость `sing-box v1.12.25`.
**New surface:** `Parse(raw)` — единственная точка разбора пользовательского ввода.
**Beware:** `kcp` и `xhttp` из корпуса Podkop не поддерживаются; `ech` игнорируется — там base64, а sing-box ждёт PEM.

## 2026-10-19

### #214 — Guarded plain-list network generations

**Changed:** one serialized gate publishes frozen policy/list content through a persistent
client-ingress barrier, with checked preparation, unconditional runtime restart, nft
publication and durable recovery authority. Applied peer addresses remain reserved
across deletion/restart until explicit Apply. Fresh setup uses a distinct checked seed;
legacy setup and DB restore require explicit policy authorization when authority is absent.
**Decision:** [ADR 0023](../../docs/decisions/0023-coherent-network-generation.md).
**Validation:** deterministic local regression/failure/concurrency/recovery tests and
Linux fixture compilation are in progress. Staging wire execution and final independent
security acceptance remain pending; no production deployment is claimed.
**Limit:** autonomous remote `.srs`/`.json` synchronization remains [#220](https://github.com/ArghTeam/razdacha/issues/220).


## 2026-10-20

### #214 — Controlled generation validation

**Validation:** canonical attempt 5 at `50aa62a` passed the fixed matrix with four
zero-drop collector ACKs and one final PASS marker. All four original-watcher cases
on prerequisite base `085cbf7` produced the expected ordered desired-protection
failures. Cleanup preserved service/file/host state and removed owned processes and
uploaded payloads. Earlier failed/uncertified attempts remain historical evidence.
**Limits:** actual nft/route/sing-box with a veth WG-address adapter, no encrypted WG
handshake; finite queued capture observations, no universal lossless claim; native
SRS/JSON remains #220. No application or production deployment occurred.
**Review:** pre-canary and owner gates passed. Distinct final review and current CI
are required before merge. See the [completed implementation record](../../tasks/done/214-coherent-network-state.md).


## 2026-10-20

### #220 — Daemon-owned native generations validated

**Changed:** supported native JSON/SRS originals, exact DNS projections and finite
nft projections share daemon-owned immutable authority and the guarded generation.
Unsupported predicates and resource-budget failures retain healthy last-good data;
active artifact failures close ingress. [ADR 0025](../../docs/decisions/0025-daemon-owned-native-rule-sets.md)
records compatibility, quotas and guarded legacy recovery.
**Validation:** source `d5cb9c1` passed four fixed JSON/SRS skew cases and four expected
original-baseline TCP/UDP protection failures, with 16 zero-drop capture barriers.
Distinct independent source/evidence review accepted the result and cleanup. Full
BEFORE-to-AFTER database semantics, policy identity and host/services were stable.
**Limits:** finite isolated nft/route/sing-box observations, a veth address adapter,
no encrypted WG handshake, no application or production deployment. Final docs/current
CI remain merge gates. See the [implementation record](../../tasks/done/220-native-ruleset-coherence.md).

## 2026-10-20 — #231 per-client Internet exit

Whole-Internet peer source policies precede ordinary destination rules after DNS hijack. Same-exit DNS upstream and hostname bootstrap, plus an explicit source resolve action, prevent destination DNS fallback and stale FakeIP leakage. A post-resolve source-scoped private/special CIDR reject precedes the terminal exit. Missing/disabled/empty targets retain source-only route/DNS rejection. Health never authorizes fallback (ADR 0028).

Implementation and verification record: [task 231](../../tasks/done/231-peer-egress.md). The bounded isolated Linux fixture and independent synthetic-browser checks passed; the completed record retains the failed first attempt and exact evidence boundaries. The fixture uses veth identities and a synthetic SOCKS exit, not encrypted incoming WireGuard or a DO client flow.

## 2026-11-04 — #297 authenticated REALITY capability proof

The opt-in pinned sing-box 1.12.25 fixture passed twelve subtests and the top-level
test using synthetic credentials and local sinks in isolated Linux network/mount
namespaces. Two same-source users retained distinct TCP/UDP routing and DNS identity;
invalid UUID, unnamed-user, plaintext and wrong-key controls were rejected. Independent
source, supervisor and final evidence review completed without material findings.

Current runtime invariants are unchanged. Handwritten fixture policy does not prove
product generation, public ingress protection, credential revocation, startup/recovery,
WG coexistence or actual DPI resistance. The [completed proof record](../../tasks/done/297-reality-runtime-proof.md)
preserves exact source/artifact identity, the earlier zero-test execution refusal,
cleanup, post-test state equality and the file-level backup/recovery limits.
The product ingress remains open under issue #297.

## 2026-11-04 — #297 parallel authenticated client ingress

Added the dormant-by-default Reality backend contract, private live credential boundary, committed admission and guarded publication/lifecycle integration. See [ADR 0032](../../docs/decisions/0032-parallel-authenticated-client-ingress.md) and [task 297](../../tasks/297-alternative-ingress.md) for scope and validation evidence. The singbox invariants record final behavior; this entry does not claim deployment or general DPI resistance.

Validation: independently reviewed isolated Linux generated-policy proof passed
24.57s; exact delivered full TUN JSON proof passed 1.45s in a second anonymous
client namespace. Both used only owned synthetic services and pinned sing-box
1.12.25. HTTP/DNS/IPv6 controls and server-stop no-fallback were observed for the
delivered client; no operator routes or installed runtime/provider state changed.
The task retains exact frozen source/binary hashes and compatibility limits.


## 2026-11-05 — Authenticated REALITY open-flow observations (#312)

Added bounded per-user open-flow snapshots from the official pinned controller,
separate from WireGuard handshakes and counters. Singleton authenticated terminal
routes preserve policy while exposing trusted opaque identity in matched rules.
Publication/revocation stamps and live revision checks reject stale observations;
UI receipt-time expiry and mutation recovery prevent stale green indicators.
Profile help documents gateway DNS and full-configuration import requirements.
See ADR 0038 and `tasks/done/312-reality-flow-activity.md` for the validation boundary.

## 2026-11-06 — Owned REALITY to WARP chain verification (#316)

Exercised the existing ADR 0012 userspace WARP clone through the owned VLESS/REALITY
DO exit using an actual exported client profile with loopback-only diagnostic
inbounds. Selected HTTPS trace, a real-public-IP TLS-name request, gateway FakeIP
and UDP STUN reported Cloudflare exits. A configured-disabled WARP leg rejected
selected requests while the direct control worked; restoring it recovered the
chain. Four samples over 143.6 seconds remained successful across advancing
standalone WARP health timestamps; that endpoint's health status stayed unknown
and is distinct from chain verification. No DO service/route or local-machine
route/DNS change was required. The run did not test a physical handshake outage,
indefinite stability or same-exit DNS for shared destination rules.

The existing IPinfo DO-only route was retained after IPinfo returned HTTP 429
through WARP. The new selected WWW-only Cloudflare check keeps chain verification
separate. The second client remained direct, client exports were byte-identical,
protected state was preserved and temporary sessions/exports/processes were
removed. Final Apply was clean with active services and released checked ingress;
the actual panel showed the intended two-hop rule without writes or page errors.
The [operational record](../../tasks/done/316-owned-reality-warp-chain.md) preserves
the foreign local FakeIP diagnostic, final-state boundary, rollback and cleanup
evidence. No runtime code, release or production change accompanies this record.

## 2026-11-06 — Independent DO-hosted WARP exit (#318)

Moved the sandbox WARP leg into a new independently authenticated DO REALITY
service on TCP2443, restricted to RAC. The existing direct DO443 service retained
its PID, configuration, unit and credentials. RAC now has two ordinary VLESS
tunnels; the selected WWW-only CF rule uses DO + WARP with an empty second hop.
After positive verification, the old native RAC WARP entry was removed and Apply
completed with zero RAC WARP registrations/endpoints. Historical #316 remains
unchanged as the record of the earlier topology.

An actual exported client passed selected hostname, public-IP TLS-name, gateway
FakeIP and temporary-scope UDP STUN checks. Stopping only the new service rejected
the selected request while original DO IPinfo and RAC direct controls worked;
recovery and post-cleanup HTTPS passed. Final UDP was observed before restoring
the WWW-only matcher, not repeated after old-entry deletion. The observed NL/AMS
Cloudflare exit matched the earlier chain and establishes no location guarantee
or residential IP claim. No application code, production host, release or host-wide
route changed. The [operational record](../../tasks/done/318-do-warp-egress.md)
preserves exact topology, verification, rollback and evidence limits.

## 2026-11-06 — Direct DO client profiles (#320)

Added one fresh client user to each existing DO REALITY listener, retaining the
RAC users, server keys, service units and route/DNS policy. Only the two owned
services were restarted after checked atomic configuration publication. Additive
public IPv4 TCP443/TCP2443 permits replace the earlier RAC-only access boundary;
all original host rules and cloud rule membership/bindings remain. Cloud rule
list order was provider-normalized, not treated as stable.

Private URI/QR and full sing-box profiles point directly at DO. Actual-profile
loopback probes passed TCP, UDP STUN and configured proxy DoH: direct exit
165.22.196.130 with WARP off, versus Cloudflare exits with WARP on. No operator
TUN or network change was made; Android on-device/import behavior and physical
carrier path remain untested. The [operational record](../../tasks/done/320-direct-do-clients.md)
retains rollback, exact evidence and access boundaries. Historical #318 remains
unchanged. Existing RAC client smoke checks passed after both DO restarts; its
protected saved-state fingerprint remained exact, Apply was clean and ingress
released. No application code, production deployment or release changed.

## 2026-11-06 — REALITY domain-denial preflight (#329)

Added grouped reject-only preflight using the same compiled exact DNS projections,
source scopes and unavailable actions, before shared resolution. Earlier positive
address capability conservatively defers denial; unknown native metadata never
proves domain-only. Candidate construction has a one-million node/reference bound.
ADR 0041 records the coverage and unchanged captured-DNS C1 boundary.

Pinned sing-box 1.12.25 loopback VLESS fixtures count actual upstream questions and
TCP/UDP terminal sinks. Manual/plain/native/OR denials, disabled/empty targets,
scoped earlier positive precedence, CIDR deferral and private post-resolve rejection
are covered. A gateway FakeIP mapping persists across checked policy restart and
its denied TCP/UDP payloads send zero upstream questions and reach zero sinks.
A post-restart unselected-user request to that exact FakeIP produces one upstream
question and reaches the direct sink, proving the mapping was restored.
Only ingress TLS and terminal dials are adapted; no external provider, host route,
public listener or operating-system client profile is exercised.

## 2026-11-07 — Client applied web policy (#339)

Added the bounded read-only client domain explanation contract from [ADR 0042](../../docs/decisions/0042-client-applied-policy-explanations.md). Committed policy/frozen lists, current eligibility and coherent rechecks remain separate from global pending edits. Conditional TCP/443 routing and gateway A-query outcomes preserve ordering, uncertainty and C1; no probes, profile exports or deployment/quality claims are introduced. The maintained invariants record the layer-specific behavior and validation boundary.

## 2027-01-01

### #376 — Direct FakeIP rollout

- Changed — shared Direct rules can opt into domain-only FakeIP under [ADR 0046](../../docs/decisions/0046-direct-fakeip.md). The [completed task](../../tasks/done/376-direct-fakeip.md) retains the scope and acceptance criteria.
- New surface — migration 16, generation 8 and the Direct DNS checkbox shipped in #377. The rollout verified 28 FakeIP responses and four ordinary DNS responses with no overlap. One client TLS connection to an issued FakeIP was observed on direct-out.
- Beware — use generation-aware diagnostics. A version 7 reader rejected the new record during the first deployment, triggering rollback. Verification passed with the updated reader.
