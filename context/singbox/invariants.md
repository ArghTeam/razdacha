---
type: invariants
title: Singbox
description: генерация option.Options из состояния БД, парсеры proxy-URL, check и reload
---

## Invariants
- WireGuard из `.conf` разбирается в `option.Endpoint{Type: "wireguard"}` с `System: false` и пустым `Name`; `bind_interface` не используется (ADR 0002).
- Структуры sing-box сериализуются через `MarshalJSONContext`: обычный `json.Marshal` теряет содержимое `Options`.
- Невалидный ввод возвращает ошибку на русском, пригодную для показа как есть; паника недопустима даже на обрезанном URL и битом base64.
- Неизвестный `security=` в proxy-URL — отказ, а не продолжение с выключенным TLS (Podkop здесь мягче: пишет в лог и идёт дальше).
- Block and unavailable-tunnel policies retain full destination route rejection (ADR 0013). For manual and daemon-managed plain sources, immediate DNS reject/FakeIP actions reference separate domain-only `-dns` sets from the same source read (ADR 0024). CIDR-only sources contribute no DNS tag; an empty DNS projection omits the DNS action, never the CIDR route protection. Reject takes precedence over `resolve_real_ip`; source-peer constraints remain identical. Supported native sources use full immutable local original artifacts and separate exact domain-only DNS artifacts from the accepted AST (ADR 0025). No autonomous remote rule sets are generated; unknown or unsupported predicates reject the candidate.
- Rules without destinations or without any existing selected source are skipped. Source emptiness is checked before tunnel/chain lookup and source construction; empty source matchers must never create a global route or reject. Existing disabled clients retain their address-constrained reject (ADR 0026).
- Отказ правилу, у которого выключены все выбранные пиры, сохраняет адреса этих пиров в `source_ip_cidr`: пустой список означал бы «для всех» и оборвал бы трафик остальных.
- Свои домены и подсети правила идут в набор типа `inline`, а не `local`: конфиг остаётся единственным артефактом, который генератор пишет на диск. Domain and destination CIDR items share an OR group in the pinned runtime; separate manual/plain entries remain equivalent.
- Внешний список правила не в формате `.srs`/`.json` — тоже `inline`-набор, собранный из того, что скачал и разобрал слой lists (`PlainLists`, замыкание от демона; сам слой singbox про кэш списков не знает). Выбросить его содержимое нельзя: `sing-box` такой файл не читает, а правило, у которого этот список единственный, осталось бы без условий и отдало бы трафик `route.final` — прямому выходу (issue #125). Тег `rule-<id>-plain-<i>` отличается от `rule-<id>-remote-<i>`: у одного правила бывают оба вида списков, а номер в `RemoteLists` общий.
- Ссылка `http(s)://` — это каталог ключей, то есть туннель-пул: `Parse` узнаёт её раньше
  proxy-схем и отдаёт `Source = pool` с пустыми `Outbound` и `Endpoint`. **Тип разбор не
  назначает** — его сообщает драйвер каталога (ADR 0015), и проставляет его слой api через
  `lists.PoolKeyType`. Прошитый здесь `Type = vless` пережил свой источник: у outlinekeys
  раздел outline отдаёт shadowsocks. Сети разбор не касается; содержимое каталога проверяет
  первый обход. Без этой ветки пул нельзя было создать вовсе при готовых store, генераторе
  и панели (issue #66).
- Серверы пула отбираются в конфиг по порядку в БД — первые `poolMaxServers` штук, без
  пересортировки по пингу: порядок это приоритет, который ведёт `lists.MergePool`, а
  позиция в нём равна тегу участника. Пересортировка по свежему пингу меняла бы состав
  конфига от шума измерений чужого сайта и перезапускала sing-box на каждом обходе
  каталога (ADR 0010, issue #68). Окно конфига по обе стороны границы слоёв одно и то же:
  `poolMaxServers == lists.PoolConfigServers`, сверяется тестом.
- Ссылка на сервер целиком в лог не пишется: в ней UUID или пароль, а журнал демона читают шире, чем БД. В `log.Warn` о пропущенном сервере пула идут имя туннеля, подпись карточки и `хост:порт` из `serverAddr` — а хост берётся только когда выглядит адресом: у `ss://` на его месте бывает base64 со всем содержимым ключа (issue #124).
- Участник пула, отвергнутый `sing-box check`, выкидывается на применении, а не роняет весь конфиг (ADR 0019). `apply.go` в цикле: генерация целиком → `check` целиком; провал на участнике пула → его убирают из состояния (`withoutPoolServer`), конфиг пересобирают, окно доберётся годным из остатка до `poolMaxServers`. Виноватого рантайм называет номером `initialize outbound[N]`/`endpoint[N]` без тега; номер → тег по `opts.Outbounds[N].Tag`, тег → сервер по той же схеме `poolMemberTag`+`selectPoolServers`, что у генератора. Терпимость строго к членам пула (`source == pool`, всегда outbound): ручной туннель, второе звено цепи, любой не-pool outbound и `endpoint[N]` под неё не попадают — их отказ по-прежнему валит применение целиком, прежний конфиг остаётся. Это про негодность ключа, а не про доступность туннеля (ADR 0013 — другое). Повтор ограничен числом серверов пула; выкинутый уходит в лог адресом `хост:порт`, без ссылки с ключом (#124).
- Сервер пула попадает в конфиг с проверкой сертификата всегда: `allowInsecure`/`insecure` из ссылки каталога гасится при сборке группы (`forceCertVerify` в `pool.go`), а не в разборе. Разбор одинаков для всех источников — у ручной вставки флаг остаётся, это решение того, кто ссылку вставил; ключ пула не вставлял никто, его демон взял с чужой страницы (ADR 0010), и согласие на перехват в туннеле давать некому (issue #128). Снятый флаг уходит в лог одной строкой на пул: каталог раздаёт `allowInsecure=1` пачками.
- Из `Tunnel.Parsed` выбрасываются `type` и `tag`: их проставляет генератор, иначе чужой ключ перебил бы наш тег при слиянии объектов.
- Цепь правила материализуется **клоном** эндпоинта второго звена с `detour` на тег первого, под тегом `chain-<второе>-via-<первое>`; исходный туннель второго звена остаётся без `detour`. Одинаковые пары из разных правил дают один клон. `detour` принадлежит outbound, а не действию `route`, поэтому цепь не выражается route-правилом (ADR 0012).

- Hostname WireGuard children whose detour is a materialized WireGuard endpoint use deterministic singleton parent selectors (ADR 0030). Literal peer addresses and other parent protocols keep direct detours. Aliases preserve keys, hostnames, resolver/source/route policy, default to their sole parent, never interrupt existing connections and reject tag collisions. The pinned runtime rejects stale selector-cache exits outside singleton membership. Rule chain clones are collected only for rules with destinations, usable sources and available legs; rejected/skipped rules leave no unused startup-blocking clone. Pool pruning still maps actual member tags, never aliases.

- `Applier.Prepare` generates/checks a complete candidate without publishing it; `Prepared.Commit` renames and syncs the config directory before invoking the reloader. Pool-member validation retries remain bounded and preserve ADR 0019. The daemon wraps publication in the guarded generation protocol (ADR 0023).
- Production publication unconditionally runs `systemctl restart`, never asynchronous `reload-or-restart`: the old runtime must stop before nft is updated. A failed or uncertain publication is rechecked and restarted even when candidate bytes match disk. `Type=simple` start acknowledgment is not application readiness; intercepted traffic remains fail-closed while the new runtime starts.

## Key entry points
- `internal/singbox/parse.go` — `Parse(raw)`: определение формы ввода (URL / INI / JSON) и единая точка разбора.
- `internal/singbox/generate.go` — `Generate(store.Snapshot)`: сборка конфига целиком, частичного патча нет; `Marshal` — JSON для `/etc/sing-box/config.json`.
- `internal/singbox/testdata/proxy-urls.txt` — корпус ссылок из `podkop/String-example.md`; фикстуры живут в репозитории, а не в чужом каталоге.

- Native local paths are content-addressed and owner-only; runtime file watchers make replacement/removal unsafe. Versioned generation authority pins original format/hash, DNS hash and projection version, verifies all blobs and rederives nft/DNS before prepare and before durable publication. Explicit no-op Apply also verifies active artifacts. Legacy v1 native policy cannot recover autonomously; administrative access remains guarded until supported sources are acquired and explicit Apply succeeds.

- Relative daemon `-db` arguments resolve once before opening storage; native verification also canonicalizes its generation-relative artifact root with propagated path errors. Apply, no-op active audits and fresh committed recovery therefore verify the same absolute native store.

- Whole-Internet peer source policies precede ordinary destination rules after DNS hijack. Same-exit DNS upstream and hostname bootstrap, plus an explicit source resolve action, prevent destination DNS fallback and stale FakeIP leakage. A post-resolve source-scoped private/special CIDR reject precedes the terminal exit. Missing/disabled/empty targets retain source-only route/DNS rejection. Health never authorizes fallback (ADR 0028).

- Verification boundary: the [owned-exit experiment #310](../../tasks/done/310-owned-reality-egress.md) observed an actual sing-box 1.12.25 client through RAC REALITY ingress and an owned VLESS/REALITY exit, covering whole-client IPv4 TCP/UDP, DNS, exit outage without observed direct fallback, recovery and normal DoH/HTTPS. Only local client inbounds replaced exported TUN inbounds; OS TUN startup and selective destination-rule DNS were not verified. Finite packet windows, including a nonexhaustive recovery capture, do not establish universal leakage absence. ADR 0028's earlier synthetic validation remains historical and unchanged.

- The [owned WARP-chain experiment #316](../../tasks/done/316-owned-reality-warp-chain.md) exercises ADR 0012's native userspace WARP clone detoured through an owned VLESS/REALITY first hop. Selected HTTPS, public-numeric TLS-name and gateway FakeIP requests reported WARP, and selected UDP STUN returned a public mapped exit. Configuring the WARP leg disabled retained selected rejection while an unselected direct control worked; this is not a physical handshake-outage proof. Original WARP health is distinct from the detoured client chain, and shared REALITY resolution retains RAC's upstream; the observations do not establish same-exit DNS, Android TUN or general DPI resistance.

- Sandbox topology foundation: [DO-hosted WARP experiment #318](../../tasks/done/318-do-warp-egress.md) retains independent ordinary VLESS entries for direct DO and DO + WARP. The latter owns a separate DO service and userspace WARP endpoint; its RAC rule has no second hop. The earlier #316 native RAC chain remains historical. Selected HTTPS/UDP, new-service stop without observed direct fallback, recovery and preserved direct controls were verified within the recorded finite scope. This adds no product policy contract and establishes no WARP egress-country, residential-IP, shared-rule DNS or general DPI-resistance guarantee.

- Current sandbox direct-client access: [record #320](../../tasks/done/320-direct-do-clients.md) adds one independently authenticated user to each existing DO service and public IPv4 TCP443/TCP2443 permits, preserving RAC users, REALITY server keys, units and route/DNS policies. Direct profiles point at DO, with full JSON proxy DoH, Vision/xudp and IPv6 rejection. Loopback actual-profile TCP, UDP and DNS checks passed; Android device TUN/import behavior and physical carrier path remain untested. The prior #318 RAC-only firewall restriction is historical, not the current access scope.

- Native transport admission (ADR 0029) changes interception capacity, not native matching: immutable originals retain network, destination-port and logical semantics and rule ordering. DNS projections omit address-only transport branches. Recovery verifies projection v1 under the legacy contract and v2 under the transport-aware contract before guarded publication.

## Parallel client ingress (ADR 0032)

- The optional VLESS + REALITY TCP inbound uses the pinned runtime and defaults off. `GenerateWithReality` requires a separate live context; ordinary `Generate` refuses enabled public ingress without one. Diagnostic policy inspection never supplies a listener or private credentials. Outgoing tunnel generation is unchanged.
- Every selected/all-client destination rule has separate trusted WG-inbound/address and dedicated Reality-inbound/authenticated-user branches. They express source OR through equivalent scoped rules, retaining destination AND predicates, order, selected orphan behavior, native originals/DNS projections and whole-client exit precedence. Public source addresses never grant WG policy identity. Missing/unknown auth users are rejected before final direct routing.
- Authenticated Reality TCP/UDP port 53 is hijacked with auth metadata intact. Whole-client DNS uses its exit; FakeIP is resolved before policy under that same scope. IPv6/AAAA, port 853, private/loopback/link-local and gateway addresses are rejected; private destination checks follow explicit resolution before any route, so the dialer uses already resolved addresses. No claim covers arbitrary L3/ICMP or detection of every DoH request.
- Complete client JSON captures both default address families, rejects IPv6 locally, hijacks DNS to gateway `10.8.0.1` through the proxy, uses proxy-only final routing and confines local DNS bootstrap to the gateway endpoint. The virtual IPv6 TUN address enables capture; it does not provide IPv6 Internet support. URI imports additionally require compatible application TUN/DNS settings.

- Private/admin/IPv6 destination rejection applies to authenticated proxy flows. Native REALITY may relay unauthenticated TLS to the single explicitly configured handshake host:port before proxy policy. That target must intentionally be a public TLS exposure, including loopback/private addresses reaching an already-public TLS service; never select an admin/controller or intranet-only target.

- Client profile construction accepts a validated delivery plan, whether committed
  for active admission or saved for pending export. This does not change server
  configuration generation, live credential intersection or explicit Apply authority
  (ADR 0036).

- Numeric IPv4 TCP REALITY flows reaching shared destination sets recover visible TLS/HTTP names with a 300 ms bounded sniff action after authentication/private/resolve guards and whole-client exits. It never overrides the original destination, performs no recovered-name DNS lookup, repeats gateway-name rejection and excludes WG, explicit domain/FakeIP flows and UDP/QUIC. No destination sets means no sniff. Gateway DNS through the authenticated proxy remains the supported selective-routing contract; ECH/opaque names retain existing fallback (ADR 0037).

- Authenticated REALITY positive terminal routes use one opaque user per branch,
  followed by a per-user direct fallback after all destination policy. This retains
  WG branches, source scope, ordering, guards and whole-client precedence, while
  allowing the pinned controller's matched-rule metadata to identify open flows
  without credentials or public-address attribution (ADR 0038). Only terminal
  routes expand; DNS, resolve and reject alternatives keep their existing scope.

- REALITY shared hostname/FakeIP denial uses bounded reject-only preflight before
  explicit resolution and after whole-client terminal rules (ADR 0041). Reuse
  the single compilation pass's exact domain projections and source/availability
  outcomes. Earlier applicable domain positives shadow by exact projection;
  possible positive address branches (including unknown native summaries) defer
  early rejection for their scope. Complete verified native ordinary and transport
  summaries are required to prove domain-only. This conservative coverage is not
  universal zero-query rejection. Ordinary DNS/FakeIP/C1 semantics, full matcher
  order, singleton positive attribution, numeric sniffing and post-resolve private
  guards remain unchanged. Exhausting the construction budget fails preparation.

## Client applied-policy explanations (ADR 0042)

- Pure domain web-policy explanations reuse the existing generator pass and its emitted whole-client routes and DNS actions. `buildRuleSets` records exact manual/plain suffix evidence and native uncertainty alongside the existing source scope, ordering and effective rejection. Evidence collection preserves generated bytes and source-read counts. Diagnostic compilation discards generator logs.
- Suffix matching uses the pinned runtime matcher, including leading-dot boundaries; manual domain/address entries retain OR semantics. Earlier CIDR/native uncertainty prevents naming a later rule or final Direct as a certain winner. Native originals/projections are never flattened into guessed matches.
- Whole-client exits precede shared destination rules. Missing/disabled/empty exits and disabled chain legs retain rejection. Routing and conditional gateway A-query outcomes are separate, preserving C1: an earlier Direct route does not suppress a later DNS Reject/FakeIP action. Known REALITY gateway-domain rejection remains explicit; public/nonlocal resolution is assumed for other route outcomes.
- No DNS lookup, artifact read, HTTP/controller probe, live listener context or client profile export is used. This is applied conditional policy, never observed connectivity, runtime health, name recovery, end-to-end routing, DPI resistance or UDP/media quality.

- Exit HTTPS evidence reuses ADR 0042 pure applied-policy compilation only on explicit check-exit requests, not passive activity polls. Known conditional routing and gateway DNS plus checked outbound presence are required. Full chains keep `ChainTag(via, first)`; plain pools consume existing history without probing. The supplied domain is never resolved or contacted, and no generation or routing semantics change (ADR 0043).

## Browser proxies (#370)

Private HTTP and SOCKS listeners require one authenticated user and the private gateway address. Proxy rules precede shared policy and remain isolated from REALITY translation. Resolve IPv4 through the selected exit, reject local targets and end each inbound with rejection. Only selected enabled WireGuard addresses and the gateway probe can route TCP. Committed generations containing proxies require version 6. Preflight new ports before guarding healthy clients.

The pinned HTTP and SOCKS handlers log submitted passwords on authentication failure. When any managed proxy is enabled, generated sing-box logging is limited to fatal errors across the entire process. Disabling the last proxy and applying restores the configured level.

## AmneziaWG and source selection ([ADR 0045](../../docs/decisions/0045-native-amneziawg.md))

The daemon owns userspace AmneziaWG devices, one IPv4 peer per exit. Stock sing-box uses authenticated loopback SOCKS5 for TCP and UDP under the existing tunnel tag. Reconcile under guard before committing the runtime. Check duplicate handoff ports and UDP binds before normal Apply. Bind ordinary WireGuard through a source-specific direct detour. Reject conflicting fixed WireGuard listen ports, raw binds and explicit bindings on chained WARP legs. AmneziaWG can combine a fixed port and source.

## Direct DNS ([ADR 0046](../../docs/decisions/0046-direct-fakeip.md))

Direct rules normally omit DNS actions. Explicit direct_fake_ip reuses only domain projections with the same client scope and rejection precedence. Keep direct-out and omit DNS for empty projections.
