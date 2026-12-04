# Reach a VLESS exit through reverse SSH

Use this topology when a Razdacha gateway cannot open TCP connections to a VLESS
exit, while the exit can initiate SSH to the gateway. The exit maintains the SSH
connection and publishes two loopback listeners on the gateway. Razdacha connects
to those listeners with its existing VLESS + REALITY credentials.

```text
SSH establishment
Exit server ── outbound SSH ──> Razdacha gateway

Application traffic
Client ──> Razdacha ──> gateway 127.0.0.1:18443 ── SSH ──> exit VLESS :8443 ── Direct
                   └─> gateway 127.0.0.1:12443 ── SSH ──> exit VLESS :2443 ── WARP
```

The SSH relay carries TCP connections, including UDP flows encapsulated by a
compatible VLESS client. The exit's proxy retains its authentication and egress
policy. A single relay connection carries both variants and can affect both when
it reconnects.

## Prerequisites and example values

Follow the [VLESS exit setup guide](13-vless-exits.md) first. Both Direct and WARP
backends must already work, with known client profiles. This guide configures the
relay and the gateway's outgoing endpoint selection.

| Item | Example used below |
|---|---|
| Gateway hostname | `gateway.example.net` |
| Gateway SSH port | TCP 22 |
| Gateway relay account | `vless-reverse` |
| Exit service account | `vless-relay` |
| Exit-side Direct backend | `127.0.0.1:8443` |
| Exit-side WARP backend | `127.0.0.1:2443` |
| Gateway Direct listener | `127.0.0.1:18443` |
| Gateway WARP listener | `127.0.0.1:12443` |

Replace the fictional hostname and confirm the ports are free on the gateway.
Commands labeled **gateway** run on the Razdacha host. Commands labeled **exit**
run on the host running the proxy backends. Both hosts use Linux with systemd and
OpenSSH. Retain an administrative SSH session while changing sshd configuration.

The backend addresses in `-R` are reached from the exit host's network namespace.
A Docker-published VLESS port may bind only the exit's public address. In that case,
replace `127.0.0.1` on the right side of `-R` with that exact reachable exit address.
Check the actual bind and firewall from the exit host before starting the relay.

Inventory the relevant listeners on each host.

```sh
sudo ss -lntp
```

Confirm the exit can reach the gateway's SSH port using an existing administrative
account. A successful ping only establishes ICMP reachability. Verify the gateway's
SSH host-key fingerprint through an already trusted administrative connection or
its provider console.

## Create a dedicated key on the exit

On the **exit**, create a service account with a private state directory and a
fresh key. Run account creation once.

```sh
sudo useradd --system --user-group --create-home --home-dir /var/lib/vless-relay \
  --shell /usr/sbin/nologin vless-relay
sudo chmod 700 /var/lib/vless-relay
sudo -u vless-relay mkdir -m 700 /var/lib/vless-relay/.ssh
sudo -u vless-relay ssh-keygen -t ed25519 -N '' \
  -C 'vless-reverse-relay' -f /var/lib/vless-relay/.ssh/id_ed25519
sudo cat /var/lib/vless-relay/.ssh/id_ed25519.pub
```

Transfer only the public key to the gateway through your trusted administrative
connection. The systemd service reads the private key as `vless-relay`.

On the **exit**, prepare a dedicated known-hosts file. Scan the expected hostname,
then compare its fingerprint with the trusted value obtained above before
installing it.

```sh
relay_known_hosts=$(mktemp)
ssh-keyscan -t ed25519 gateway.example.net > "$relay_known_hosts"
ssh-keygen -lf "$relay_known_hosts"
```

After the fingerprints match, install the file from the same shell.

```sh
sudo install -o vless-relay -g vless-relay -m 600 \
  "$relay_known_hosts" /var/lib/vless-relay/.ssh/known_hosts
rm "$relay_known_hosts"
```

For a nonstandard SSH port, use `ssh-keyscan -p PORT` and the same port in the SSH
service command. The known-host entry must match the host and port being used.

## Restrict the gateway account

On the **gateway**, create a dedicated account. The unusable password hash and
sshd settings below permit only the installed public key. Shell sessions are
blocked by the account-specific `MaxSessions` setting.

```sh
sudo useradd --system --user-group --create-home --home-dir /var/lib/vless-reverse \
  --shell /bin/sh vless-reverse
sudo usermod --password '*' vless-reverse
sudo install -d -o root -g root -m 755 /etc/ssh/authorized_keys
```

Create `/etc/ssh/authorized_keys/vless-reverse` with the following single line,
replacing `REPLACE_WITH_EXIT_PUBLIC_KEY` with the complete `ssh-ed25519 ...` public
key generated on the exit.

```text
restrict,port-forwarding,permitlisten="127.0.0.1:18443",permitlisten="127.0.0.1:12443" REPLACE_WITH_EXIT_PUBLIC_KEY
```

Set its ownership and permissions.

```sh
sudo chown root:root /etc/ssh/authorized_keys/vless-reverse
sudo chmod 644 /etc/ssh/authorized_keys/vless-reverse
```

The public key file is root-owned and readable by the relay account. The account
cannot replace its own authorized key. If the exit has a fixed source address as
seen by the gateway, add `from="EXIT_SOURCE_IP"` before `restrict`. Account for NAT
when selecting that address. The `restrict` option disables optional SSH features,
and `port-forwarding` selectively enables forwarding under the limits below.
[Authorized key options](https://man.openbsd.org/sshd).

Create a backup of `/etc/ssh/sshd_config` before the first edit and retain its path.
Append this account-specific block at the end of that file.

```text
Match User vless-reverse
    AuthorizedKeysFile /etc/ssh/authorized_keys/vless-reverse
    AuthenticationMethods publickey
    PubkeyAuthentication yes
    PasswordAuthentication no
    KbdInteractiveAuthentication no
    AllowTcpForwarding remote
    AllowStreamLocalForwarding no
    PermitListen 127.0.0.1:18443 127.0.0.1:12443
    PermitOpen none
    GatewayPorts no
    MaxSessions 0
    PermitTTY no
    X11Forwarding no
    AllowAgentForwarding no
    PermitTunnel no
    PermitUserRC no
Match all
```

Validate the complete configuration and its effective account-specific settings.
Use the actual exit source IP in place of `192.0.2.20`. Check the effective settings
for your administrative account as well, using its actual source address.

```sh
sudo /usr/sbin/sshd -t
sudo /usr/sbin/sshd -T -C user=vless-reverse,host=exit.example.net,addr=192.0.2.20
sudo /usr/sbin/sshd -T -C user=ADMIN_USER,host=admin.example.net,addr=192.0.2.30
```

Confirm `allowtcpforwarding remote`, the two `permitlisten` addresses,
`gatewayports no`, `maxsessions 0`, and the intended public-key path. Existing
`Match`, `AllowUsers`, `AllowGroups`, `DenyUsers` or forwarding restrictions can
affect admission. Resolve those for this dedicated account before reloading.
Reload the SSH service using its installed unit name, usually `ssh` on Debian and
Ubuntu, and verify a fresh administrative login.

```sh
sudo systemctl reload ssh
```

`MaxSessions 0` prevents shell and subsystem sessions while allowing forwarding.
`PermitListen` constrains the requested remote sockets, and `GatewayPorts no`
keeps them on loopback. `PermitOpen none` restricts forwarding in the other
direction. See the upstream option definitions when adapting an existing sshd
policy. [OpenSSH server configuration](https://man.openbsd.org/sshd_config).

## Start a foreground relay test

On the **exit**, run the SSH command as the service account.

```sh
sudo -u vless-relay /usr/bin/ssh -F /dev/null -nNT \
  -o BatchMode=yes \
  -o IdentitiesOnly=yes \
  -o StrictHostKeyChecking=yes \
  -o UserKnownHostsFile=/var/lib/vless-relay/.ssh/known_hosts \
  -o GlobalKnownHostsFile=/dev/null \
  -o ExitOnForwardFailure=yes \
  -o ServerAliveInterval=15 \
  -o ServerAliveCountMax=3 \
  -o ConnectTimeout=10 \
  -i /var/lib/vless-relay/.ssh/id_ed25519 \
  -R 127.0.0.1:18443:127.0.0.1:8443 \
  -R 127.0.0.1:12443:127.0.0.1:2443 \
  vless-reverse@gateway.example.net
```

Leave it running while checking the **gateway** with `sudo ss -lntp`. Both sockets
must bind to `127.0.0.1` at the intended ports. `ExitOnForwardFailure` verifies
requested listener creation. Backend reachability still needs an authenticated
VLESS test. End the foreground test with Ctrl-C before starting the persistent
service. [OpenSSH forwarding](https://man.openbsd.org/ssh),
[client options](https://man.openbsd.org/ssh_config).

## Keep the relay running with systemd

On the **exit**, create `/etc/systemd/system/vless-reverse.service` with the
following content. Apply the same backend address or SSH port adjustments used
in the successful foreground command.

```ini
[Unit]
Description=Reverse SSH transport for VLESS exits
Wants=network-online.target
After=network-online.target
StartLimitIntervalSec=0

[Service]
Type=simple
User=vless-relay
Group=vless-relay
ExecStart=/usr/bin/ssh -F /dev/null -nNT -o BatchMode=yes -o IdentitiesOnly=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile=/var/lib/vless-relay/.ssh/known_hosts -o GlobalKnownHostsFile=/dev/null -o ExitOnForwardFailure=yes -o ServerAliveInterval=15 -o ServerAliveCountMax=3 -o ConnectTimeout=10 -i /var/lib/vless-relay/.ssh/id_ed25519 -R 127.0.0.1:18443:127.0.0.1:8443 -R 127.0.0.1:12443:127.0.0.1:2443 vless-reverse@gateway.example.net
Restart=always
RestartSec=5
NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ProtectHome=yes
ReadOnlyPaths=/var/lib/vless-relay
UMask=0077

[Install]
WantedBy=multi-user.target
```

Enable it and inspect its state.

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now vless-reverse.service
sudo systemctl status vless-reverse.service
sudo journalctl -u vless-reverse.service -n 50 --no-pager
```

Repeat the loopback listener check on the gateway. Keep the relay independent of
Razdacha's generated runtime configuration and of the existing WireGuard services.

## Select the relay endpoints in Razdacha

In **Tunnels**, add two temporary test profiles copied from the known-working exit
profiles. Change only the VLESS URI's connection host and port.

| Variant | Original connection endpoint | Gateway-side endpoint |
|---|---|---|
| Direct | `exit.example.net:8443` | `127.0.0.1:18443` |
| WARP | `exit.example.net:2443` | `127.0.0.1:12443` |

Preserve the client UUID and all query parameters, including `security=reality`,
`pbk`, `sid`, `sni`, `fp`, `flow`, transport and packet encoding. Keep the exit's
TLS server name even though the TCP connection now uses loopback. If the original
URI omitted `sni` and used its dial hostname as the TLS name, explicitly set `sni`
to that original TLS name before replacing the dial hostname. The REALITY
handshake passes through SSH to the same exit proxy.

Name the temporary profiles `Reverse VLESS Direct Test` and
`Reverse VLESS WARP Test`. Save them and Apply. Assign one test client to each
through **Whole Internet through a tunnel → Outgoing tunnel**, save and Apply.
Run the client verification in the [setup guide](13-vless-exits.md#verify-from-the-client).
Confirm Direct uses the exit server's public IP with `warp=off`, and WARP uses a
Cloudflare address with `warp=on`. Verify DNS and required UDP applications from
those same clients.

After both pass, edit the existing production VLESS tunnel records to use the
corresponding loopback endpoints, preserving their IDs and credentials. Review
pending edits and Apply. Existing rule and client references continue selecting
those tunnel records. Repeat tests through representative clients and rules.
Client-to-gateway connection profiles retain their gateway endpoints and UUIDs.

## Diagnose and roll back

| Observation | Check |
|---|---|
| SSH authentication fails | Dedicated public key, source restriction, account admission, key permissions and sshd logs |
| Remote forwarding fails | Existing port owner, exact `PermitListen` addresses and effective forwarding settings |
| SSH is active but VLESS times out | Exit backend bind address, Docker port publication and exit-side firewall |
| REALITY authentication fails | Unchanged UUID, public key, short ID, TLS server name and flow |
| HTTPS works but WARP is off | Selected outgoing profile and WARP routing on the exit |
| Tunnel card is healthy but client fails | Applied client/rule scope, client DNS and the actual incoming VLESS session |

If a published route fails, restore the previous outgoing endpoint or select a
previously verified alternative tunnel, save and Apply, then retest. An original
direct endpoint that was unreachable before the relay will still require a usable
alternative path. Keep the reverse service running until clients have moved to
that alternative.

To retire the relay, first remove its use from client exits and rules and Apply
the replacement policy. On the exit, stop and disable `vless-reverse.service`.
Confirm the two gateway listeners have disappeared, then remove the dedicated
gateway key and account-specific sshd block, validate with `sshd -t`, and reload
SSH. Retain your administrative session and verify a fresh login. Remove the
exit's dedicated key and unit after the relay is retired.
