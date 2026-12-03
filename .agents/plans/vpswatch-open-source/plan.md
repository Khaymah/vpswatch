# vpswatch open source: access modes, login tokens, release and install

Status: in progress (owner approved 2026-12-03)
Decision: `Plan/ADR/0002-open-source-access-and-distribution.md`

Acceptance: a stranger can install vpswatch on any mainstream distro with one command, pick ssh/proxy/private/direct access, log in with a one-time token printed by `vpswatch login`, and update with `vpswatch update`; every release is built and signed in CI.

## Phase 6: Access modes and login
- [ ] config: web.listen, web.public_url, web.trusted_proxies, web.allow_plain_http, web.tls (acme_domain, cert_file, key_file), web.login_ttl, web.session_idle, web.session_max; validation guardrails
- [ ] web: optional TCP listener next to the unix socket; Host allowlist from public_url; trusted proxy handling
- [ ] web: login tokens (hashed, single use, TTL) minted via launch.sock; `__Host-` Secure cookie on TLS/https public_url; rate-limited exchange with logging
- [ ] web: direct TLS (cert files, ACME autocert)
- [ ] cli: `vpswatch login`, `vpswatch sessions [revoke --all]`
- [ ] deploy: systemd drop-in for network modes; OpenRC scripts for Alpine
- [ ] tests: guardrails refuse unsafe configs; token single use and expiry; Host allowlist; rate limit; proxy headers only from trusted peers

## Phase 7: Release and install
- [ ] ci: release workflow on v* tags (bun UI build, GoReleaser binaries, nfpm deb/rpm, ghcr image, checksums signed with cosign)
- [ ] install.sh: distro/arch/init detection, download, checksum verify, mode flags, idempotent re-run
- [ ] cli: `vpswatch update` with checksum verification
- [ ] docker: image and run docs with host /proc and cgroup mounts; proc_root support verified
- [ ] ci: test workflow on PRs (go test, lint, ui-test)

## Phase 8: Open source readiness
- [ ] README.md in Arabic (primary) + README.en.md (install per method, access modes, screenshots)
- [ ] LICENSE (Apache-2.0), SECURITY.md, CONTRIBUTING.md, issue templates
- [ ] CLAUDE.md Docker rule updated per ADR-0002
- [ ] owner: flip repository to public, first tagged release

## Notes
- Report only stays: no endpoints that change the host.
- SSH mode stays the default and unchanged.
