# Native AmneziaWG exits

Base 3212a70c9cae49ba6d487101af6624fb2db504b1 from origin/main in /Users/romanzhigalkin/Web/razdacha. Implementation branch feat/374-native-amneziawg.

Import AmneziaWG 3.1 profiles and distinguish them from WireGuard. Preserve real endpoints and fixed source ports. Provide optional per-tunnel source IPv4, scoped handshake evidence, HTTPS and DNS. Keep existing clients, proxies, tunnel IDs, rules and automatic source selection intact. Verify guarded publication and restart, DNS, HTTP and UDP through both direct and WARP native exits before replacing legacy transports. Roll back on failure. No unrelated server or policy changes.

## Verification

- Passed native device round trips with authenticated TCP and UDP, handshake identity checks, conflicting ports and teardown. A separate integration run passed TCP and UDP through the generated outbound in stock sing-box 1.12.25, locally and across two temporary remote port pairs with an explicit gateway source.
- Passed Go tests, race checks for the native package, vet, changed-code lint, static Linux amd64 and arm64 builds, and Chromium tunnel UI, tunnel action and rule lifetime suites.
- Open rollout checks include guarded production Apply and restart, DNS, HTTP, observed direct and WARP egress and client/proxy routing through each new profile. Retain the current production tunnels until these pass. Back up the database, private generation and runtime configuration before rollout. Restoring an older binary also requires restoring matching pre-migration state.

## Panel follow-up

Preserve the existing inventory rows, badges, action menu and editor. Refresh handshake evidence after manual checks, including missing and historical observations. Wait for the completed activity poll in browser checks so a slow response cannot be mistaken for a previous sample.
