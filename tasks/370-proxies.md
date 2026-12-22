# VPN browser proxies

Add a Proxies tab for authenticated HTTP and SOCKS5 TCP proxies on the VPN gateway. Support multiple listeners with generated or supplied credentials, automatic or manual port assignment, selected VPN clients, enabled state, binding to an existing tunnel, switching exits without browser edits, copying settings, traffic observations and an outbound IP/reachability check. Preserve credentials and port when migrating an existing HTTP proxy. Never expose a public listener, leak secrets in inventory or logs, or silently fall back to direct egress. Use the existing managed sing-box and guarded Apply lifecycle. Include tests and operator instructions. No production changes, separate proxy services or changes on exit servers.

Primary checkout /Users/romanzhigalkin/Web/razdacha on main. Implementation base origin/main 356f0cb3188dab87067f2378736540e140219216 in feat/370-proxies.

## Acceptance

- Manage authenticated HTTP and SOCKS5 TCP proxies from the panel. Keep passwords out of inventory. Allow explicit credential copying.
- Bind only to the private gateway. Restrict access to selected WireGuard clients. Reject empty, unknown and unavailable routes, private targets and IPv6. Use the same exit for DNS and TCP.
- Use guarded Apply with persistence across refresh and recovery. Reject unavailable ports before publication. Report open traffic and an authenticated HTTPS exit observation.
- Document migration with the same browser endpoint and credentials and safe rollback. No live cutover in this PR.
- Test API, store, generation, startup validation and responsive UI.

## Verification

- Passed management and secret isolation with store and authenticated API tests. The browser exercise used synthetic inventory and clipboard credentials.
- Passed HTTP and SOCKS5 authentication, source restrictions and private-target rejection using sing-box 1.12.25 on loopback with fixture dial targets. Generated configurations passed sing-box check. The runtime test checks for credential leakage in logs.
- Passed port preflight, dependency comparison, committed version and controller observation tests. Check exit is gated on applied policy. Live external IP and physical WireGuard connectivity remain deployment checks.
- Passed responsive creation, copying, exit result display, editing without a port change and deletion in headless Chrome at 320, 390 and 1280 pixels. The operator procedure covers cutover and rollback in docs/browser-proxies.md.
- No live deployment or existing listener changes. Independent reviewer access to files was unavailable. The implementation owner reviewed the worktree and screenshots directly.
