# 0045. Userspace AmneziaWG exits

Extends ADRs 0002, 0023 and 0031. The stock external sing-box runtime has no AmneziaWG driver. Run the official Go device with a private userspace IP stack inside the daemon. A local authenticated SOCKS5 handoff connects the existing sing-box tag to that stack for TCP and UDP. The only tunnel on the wire is AmneziaWG. No kernel interface, nested WireGuard session, separate service or fork of the runtime is required.

Keep the entered endpoint in the stored tunnel. Apply and recovery use the same guarded transition. Never infer a handshake from HTTPS. A missing explicit source address must not cause automatic fallback. Bind the actual external socket, including pool members, and preserve automatic selection for existing configurations.
