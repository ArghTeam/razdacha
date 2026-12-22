# Browser proxies on the VPN gateway

In **Proxies**, choose **Add proxy**, give it a name and select an existing exit tunnel and one or more enabled WireGuard clients. Choose HTTP or SOCKS5 (TCP only). Leave credentials blank to generate them. A blank port selects the first unreserved database port starting at 3128. **Save proxy** stages the change. Review all pending changes before choosing **Apply** in the bottom bar. The bar appears only when there are pending changes.

Use **Copy URL** to copy the saved endpoint including the password. Treat the clipboard as sensitive. The client must be connected to the VPN. Configure proxy-side DNS in clients that offer it. Browser support for authenticated SOCKS5 varies. HTTP is the compatible choice for an existing HTTP configuration.

Change **Exit tunnel**, keep the port and username, leave the password blank and save and apply. Disabled or missing exits and scopes with no eligible clients block traffic. There is no direct fallback. A client behind a WireGuard router shares the identity of that router.

**Check exit** makes one authenticated HTTPS request from the gateway through the applied listener to api.ipify.org. It reports the observed IPv4 address and elapsed time. The service sees the exit address. This does not test the browser, the WireGuard path or every destination. Counters aggregate only currently open connections from the local controller. A dash means no observation is available.

## Move a standalone HTTP listener

1. Preserve a private backup of the existing service configuration and credentials. Confirm the gateway address and authorized WireGuard clients. Keep the existing service running while preparing the replacement.
2. Stage an HTTP proxy with the same gateway endpoint (for example 10.8.0.1 port 3128), username and password. Select the intended tunnel and clients. Verify there are no unrelated pending edits.
3. During a maintenance window, stop only the old listener and apply. The two services cannot own the same port. A busy port fails preflight. If changing the WireGuard gateway itself, disable proxies and apply the address change before enabling listeners on the new address.
4. Check the exit and test the unchanged browser from an allowed client. Verify an unselected client cannot use it. Keep the old configuration until the replacement passes. Disable old autostart only after verification.
5. To roll back, disable the managed proxy, apply and verify the port is free before restarting the original service. If publication failed after guarding clients, resolve the failed Apply first. Never remove the guard manually.

The database, full backups, committed generation and generated sing-box file contain secrets. Restrict access to all four. Before a binary downgrade, restore a compatible pre-upgrade backup and matching network state.

The pinned HTTP and SOCKS handlers log submitted passwords on authentication failure. When any managed proxy is enabled, generated sing-box logging is limited to fatal errors across the entire process. Disabling the last proxy and applying restores the configured level.
