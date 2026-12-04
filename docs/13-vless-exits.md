# Configure Razdacha with VLESS exits

This guide connects clients to a Razdacha gateway and routes their traffic through
an existing VLESS + REALITY exit with Direct and WARP variants.

```text
Client ── WireGuard or VLESS + REALITY ── Razdacha gateway
                                             ├── VLESS Direct ── exit ── Internet
                                             └── VLESS WARP ──── exit ── WARP ── Internet
```

The gateway selects the outgoing profile. The exit server selects its own Direct
or WARP egress. A VLESS client connection to the gateway and a VLESS outgoing
connection from the gateway each have their own endpoint and credentials.

## Prepare the gateway

Use a supported Debian/Ubuntu server and retain administrative SSH access during
setup. The installer checks the platform, existing network configuration and port
ownership. Run the following commands in a root shell, starting with preflight,
then install from the same release source.

```sh
curl -fsSL https://github.com/ArghTeam/razdacha/releases/latest/download/install.sh | sh -s -- --dry-run
curl -fsSL https://github.com/ArghTeam/razdacha/releases/latest/download/install.sh | sh
```

Save the printed panel password and first client profile. The default private
panel is available at `https://10.8.0.1` after connecting that WireGuard client.
The installer creates a self-signed certificate. Open the configured WireGuard UDP
port in the provider firewall when using WireGuard, usually UDP 51820. Public panel
access is an explicit setting through `RAZDACHA_PUBLIC=1` during installation or
update. Follow the [installation guide](08-install-upgrade.md) for mode changes,
backups and upgrades.

Check the running version in the panel or its authenticated `/api/version`
endpoint. This guide describes the current repository's client routing and optional
incoming REALITY features. The published v0.10.0 release predates these features.
Use a release or approved candidate containing them before following those steps.
The release installer selects a release archive, including when its script is
fetched from a working branch. Feature availability depends on the installed
binary.

Download a full backup from **Settings → Backup** before changing an existing
installation. It contains credentials and must be stored privately. Resolve any
existing pending edits before starting a new group of changes.

## Prepare Direct and WARP exit profiles

Obtain two working VLESS + REALITY profiles from an exit server you administer.
Each profile needs its address and TCP port, client UUID, REALITY public key,
short ID, TLS server name and supported flow settings. Use separate credentials
for the two variants.

| Profile | Example endpoint | Egress configured on the exit |
|---|---|---|
| `Exit VLESS Direct` | `exit.example.net:8443` | Exit server's public connection |
| `Exit VLESS WARP` | `exit.example.net:2443` | Exit server's WARP connection |

These hostnames and ports are examples. Check listening sockets and existing
services before selecting deployment ports. The two variants can run as two
isolated services or as two explicitly routed inbounds in one proxy service.
WARP credentials and routing belong on the exit server in this topology. A label
such as `WARP` or `WRAP` in Razdacha only names the stored profile.

For sing-box, provision and validate the exit's VLESS inbound, REALITY identity,
allowed clients, and Direct/WARP outbound routing before importing the profiles.
The proxy version and WARP endpoint configuration must be compatible. Use a fresh
WARP registration for a new independent deployment. Validate each resulting
profile from a host that can reach the exit. The upstream references describe the
protocol configuration fields. [VLESS inbound](https://sing-box.sagernet.org/configuration/inbound/vless/),
[VLESS outbound](https://sing-box.sagernet.org/configuration/outbound/vless/),
[REALITY TLS fields](https://sing-box.sagernet.org/configuration/shared/tls/),
[WireGuard endpoint](https://sing-box.sagernet.org/configuration/endpoint/wireguard/).

If the gateway cannot establish a TCP connection to the exit while the exit can
reach the gateway over SSH, use the [reverse connection guide](14-reverse-vless.md).

## Add outgoing tunnels

1. Open **Tunnels** and add a tunnel.
2. Paste the Direct `vless://` URI and name it `Exit VLESS Direct`.
3. Confirm the detected endpoint and protocol, then save it enabled.
4. Add the WARP URI as a separate enabled tunnel named `Exit VLESS WARP`.
5. Review the saved changes and use the panel's global **Apply** action.

Apply checks the complete generated sing-box configuration before publishing it.
Publication can briefly interrupt active client connections. If a checked candidate
is rejected before publication, correct its saved configuration and retry. A failed
publication after ingress is guarded requires the documented
[managed recovery procedure](08-install-upgrade.md#optional-reality-lifecycle).
Keep administrative access available while resolving it.

The panel owns `/etc/sing-box/config.json` and regenerates it from saved state.
Configure these tunnels and their policy through the panel.

## Route selected resources through shared rules

In **Rules**, create or edit a rule, choose its tunnel action, and select
`Exit VLESS Direct` or `Exit VLESS WARP`. Set the intended destinations and clients.
Keep the rule ordering deliberate because an earlier matching rule can determine
the route. Save the changes, review all pending edits, and **Apply**.

A client using **Shared rules** follows these destination rules. Unmatched traffic
uses the gateway's direct exit. To move an existing rule from a previous exit,
change its selected tunnel, save, and Apply. Client connection profiles retain
their endpoint and credentials when only the server-side outgoing rule changes.

Preserve any dedicated management route needed to reach your exit server while
changing application rules. Verify that route from your administration connection
before publishing changes to it.

## Give one client a whole-Internet exit

Open the client's details and select **Whole Internet through a tunnel** under
**Internet routing**. Choose one profile in **Outgoing tunnel** and **Save changes**.
Then **Apply**. For a Direct/WARP test pair, use two clients with these settings.

| Client | Routing mode | Outgoing tunnel |
|---|---|---|
| `Exit Direct Test` | Whole Internet through a tunnel | Exit VLESS Direct |
| `Exit WARP Test` | Whole Internet through a tunnel | Exit VLESS WARP |

The chosen client exit takes precedence over shared destination rules and carries
that client's supported Internet traffic and gateway DNS. An unavailable exit
rejects traffic without direct fallback. Supported traffic is IPv4 TCP/UDP and
DNS. IPv6, ICMP/ping and private-network forwarding are outside this Internet-exit
mode. The routing decision is independent of the client's incoming connection
method. See [ADR 0028](decisions/0028-peer-egress.md).

## Enable incoming VLESS + REALITY for clients

For clients that will connect using VLESS, configure **Settings → Network**.

1. Set **External address** to the public gateway hostname or IP clients can reach.
2. Enable **Enable VLESS + REALITY over TCP**.
3. Choose a free dedicated **Reality TCP port**, for example TCP 8443, and open
   that TCP port in the provider firewall.
4. Under **Advanced Reality settings**, set **Server name**, **Handshake server**
   and **Handshake TCP port** to a reachable public TLS service with the expected
   server name. REALITY can relay unauthenticated TLS to this fixed target, so
   select a service intended for public access.
5. Use **Save network**, then **Apply**.

Create a client with **Reality (TCP)** selected as its connection method. Clear
**WireGuard** for a VLESS-only client. For an existing client, edit these same
checkboxes in its details and save. Choose **Shared rules** or a whole-Internet
exit as described above, then Apply the new access and routing. Use the initial
administrative WireGuard or SSH path for the private panel. Authenticated REALITY
proxy flows enforce private and gateway destination rejection.

Open **Reality profile** to copy or download the connection profile. A profile
marked **Works after Apply** can be imported in advance and becomes usable after
successful Apply. Keep the profile private because its UUID grants access.
Incoming REALITY credentials are generated for this client by Razdacha. See
[ADR 0032](decisions/0032-parallel-authenticated-client-ingress.md) and
[ADR 0036](decisions/0036-pending-reality-profile-delivery.md).

Use a compatible VLESS + REALITY application. For full device routing, enable its
VPN/TUN mode. **Download sing-box profile** provides the gateway DNS and routing
configuration as well as connection settings. A URI import supplies the connection
parameters, so configure the importing application's DNS and TUN behavior as well.
Shared domain routing relies on DNS through the gateway at `10.8.0.1:53` inside
the authenticated proxy connection. Applications that import only an outbound
need equivalent DNS behavior. The full profile captures traffic and rejects IPv6
locally.

## Verify from the client

Connect each actual test client and request a public HTTPS endpoint. Cloudflare's
trace endpoint reports the observed egress IP and WARP status.

```sh
curl --fail --show-error --max-time 20 https://www.cloudflare.com/cdn-cgi/trace
```

Run the command inside the client's VPN/TUN routing context. If your application
provides a local SOCKS listener, explicitly select its actual port instead.

```sh
curl --fail --show-error --max-time 20 \
  --socks5-hostname 127.0.0.1:1080 \
  https://www.cloudflare.com/cdn-cgi/trace
```

| Selected exit | Expected `ip` | Expected `warp` |
|---|---|---|
| Direct | Exit server's public egress IP | `off` |
| WARP | Cloudflare egress IP | `on` |

Cloudflare documents `warp=on` as a WARP connection check.
[Cloudflare WARP Linux setup](https://developers.cloudflare.com/warp-client/get-started/linux/).

For shared rules, use **Rules → Shared rules: domain check → Check route** to
inspect the active shared domain route. This check excludes whole-client exits.
Then open a destination covered by each selected rule from an actual client. Test
a destination outside those rules to confirm the intended direct fallback. A whole-Internet test client provides a controlled
way to test each outgoing profile because shared rules do not determine its exit.

Check DNS from the same client and test an application that uses UDP when it is
required. An HTTPS trace verifies one TCP request. **Check HTTPS**, a listening
port, a WireGuard handshake or an available REALITY export provides a different
piece of evidence. Record the client, selected exit, tested destination and result.

To reverse a routing change, restore the previous tunnel selection, save and Apply,
then repeat the client test. Restore a full backup only as part of the documented
restore workflow.
