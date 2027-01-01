# Opt-in FakeIP for shared Direct rules

Primary checkout /Users/romanzhigalkin/Web/razdacha, origin/main 7b45a9039900272711adeed7067951339b58a836. Branch feat/376-direct-fakeip.

Preserve direct egress and issue FakeIP for explicitly selected Direct domains without a shadowed tunnel rule. Keep default Direct DNS, priority, peer selection, tunnel and block behavior, and unrelated rules unchanged. Use the existing editor and badges. Verify persistence, PATCH, generated DNS and routing, scope, absent domain projections, disabled clients, restart authority and browser interactions. Operational migration must separate the 28 opted-in domains from four ordinary payment domains and retain the original DNS behavior of each group.
