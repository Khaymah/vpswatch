# vpswatch open source: access modes, login tokens, release and install

Status: in progress (owner approved 2026-12-03)
Decision: `Plan/ADR/0002-open-source-access-and-distribution.md`

Acceptance: a stranger can install vpswatch on any mainstream distro with one command, pick ssh/proxy/private/direct access, log in with a one-time token printed by `vpswatch login`, and update with `vpswatch update`; every release is built and signed in CI.

## Phase 6: Access modes and login
- [x] config: web.listen, web.public_url, web.trusted_proxies, web.allow_plain_http, web.tls (acme_domain, cert_file, key_file), web.login_ttl, web.session_idle, web.session_max; validation guardrails
- [x] web: optional TCP listener next to the unix socket; Host allowlist from public_url; trusted proxy handling
- [x] web: login tokens (hashed, single use, TTL) minted via launch.sock; `__Host-` Secure cookie on TLS/https public_url; rate-limited exchange with logging
- [x] web: direct TLS (cert files, ACME autocert)
- [x] cli: `vpswatch login`, `vpswatch sessions [revoke --all]`
- [x] deploy: systemd drop-in for network modes; OpenRC scripts for Alpine
- [x] tests: guardrails refuse unsafe configs; token single use and expiry; Host allowlist; rate limit; proxy headers only from trusted peers

## Phase 7: Release and install
- [x] ci: release workflow on v* tags (bun UI build, GoReleaser binaries, nfpm deb/rpm, ghcr image, checksums signed with cosign)
- [x] install.sh: distro/arch/init detection, download, checksum verify, mode flags, idempotent re-run
- [x] cli: `vpswatch update` with checksum verification
- [ ] docker: image and run docs with host /proc and cgroup mounts; proc_root support verified (written; image never built or run here: no Docker in this container)
- [x] ci: test workflow on PRs (go test, lint, ui-test)

## Phase 8: Open source readiness
- [x] README.md in Arabic (primary) + README.en.md (install per method, access modes, screenshots)
- [x] LICENSE (Apache-2.0), SECURITY.md, CONTRIBUTING.md, issue templates
- [x] CLAUDE.md Docker rule updated per ADR-0002
- [ ] owner: flip repository to public, first tagged release

## Notes
- Report only stays: no endpoints that change the host.
- SSH mode stays the default and unchanged.

## Phase 9: Auto-update (owner approved 2026-12-03)
- [ ] update: semver with rc ordering; channel from installed version (rc follows rc only, stable follows stable only); config update.channel auto|stable|rc|off
- [ ] update: SSH signature (SSHSIG, namespace vpswatch-release) over checksums.txt verified against a public key compiled into the binary; refuse when missing or invalid
- [ ] update: download, sha256 check, extract the two binaries, self-test, atomic swap, restart, health check on agent.status version, rollback on failure
- [ ] update: skip package-managed (/usr/bin), container and dev builds
- [ ] deploy: vpswatch-update.service + .timer (daily, randomized), OpenRC periodic script; installer enables by default, --no-auto-update turns it off
- [ ] ci: sign checksums.txt with ssh-keygen -Y sign from the RELEASE_SIGNING_KEY secret
- [ ] agent: emit agent_updated when the version changes across restarts
- [ ] rules: CLAUDE.md allows only the updater to restart vpswatch's own services; ADR-0003
- [ ] owner: create the release key, add the secret, send the public key
