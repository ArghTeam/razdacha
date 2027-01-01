# 0046. Explicit FakeIP for Direct domains

Extends ADR 0024. Ordinary Direct rules still contribute no immediate DNS action. A separate default-off direct_fake_ip flag lets the gateway intercept selected domain traffic through FakeIP and route it directly. This removes the need to duplicate the destinations in a lower-priority tunnel rule. Reusing the inverse of resolve_real_ip would change existing Direct rules.

Apply the same domain-only projections, client scope, ordering and rejection precedence as for tunneled FakeIP. No domain projection means no DNS action. Whole-client exits keep priority. Require generation 8 whenever this flag is set so earlier readers cannot silently discard the DNS choice.
