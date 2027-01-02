# SingGate Agent Handoff Guide

This guide is for whoever maintains SingGate, agent or person. It records current status, standing owner decisions, runtime invariants, release workflow, and compact version history.

> **Keep this file.** Nothing imports it, so a cleanup may think it is unused; it is the only record of these decisions. Do not delete or move it. Keep it in English. Update it in the same commit as every version bump (status, owner decisions, and version table).

## 0. Current status · 2027-01-02 · `v0.69-test.1`

### Test branch changes

- Desktop home cards: highlight the entire status card amber for startup, unknown state or partial node outages and red for a stopped/failed core or all configured live nodes down. Place total traffic on the left and download speed on the right with baseline-aligned values. Keep the sparkline below the speed and omit separate upload/download totals. Only the toolbar shows checking text. Keep upgrade feedback beside the panel version, clear of top-right notifications.

- UI follow-up after 3defbde. Use a distinct layout for each theme across all three home cards. Keep separate animations by theme and metric. TrafficTrace uses the existing state poll and the latest five minutes of measured download rates. Stop motion at zero, clear on counter resets, logout or a minute without a sample. The version card and upgrade dialog share the task phase. Use the reported panel version on completion and distinguish core failure. Do not invent a progress percentage. Pause status motion unless running. Omit the mode badge. Show combined traffic and sampled download speed only. Keep status and version text unboxed across themes. The new decoration uses inline SVG in RailArt and CSS in studio.css. Default uses record rotation and lift, dark uses moving strokes and highlights, and liquid uses floating contours and spring transitions. Keep reduced-motion support and avoid new image assets. The owner wants brief checks for UI changes.
- Production build and locale checks passed. Chromium with mock data covered desktop and mobile layouts. The regression harness passed 48 checks before the last empty-state and protocol hint edits. A repeat could not connect to the dev server. No deployment or new package for this follow-up.

- Stable `main` remains at `v0.68`. Keep HY2 TFO unspecified and AnyTLS padding automatic. The owner cancelled the credential reset on protocol changes. Keep the current shared fields. Skip parameter previews and compatibility badges.
- Keep one grouped protocol select. Passwords, PSKs and UUIDs use reveal and copy controls. VLESS Reality uses TCP Vision, Chrome by default and a configurable TLS handshake host on port 443 (on creation, pick a blank SNI once from realityTargets in internal/config/reality.go, excluding the panel domain). Preserve the selected SNI on blank edits and backup restore. Keep UUID and client fingerprint together in a separate two-column row. Keep private keys out of subscriptions and share URIs. Preserve keys on edit and regenerate on rotation or backup restore.
- Allow available listener port 443 for DNS, manual and Cloudflare Origin certificates. Reserve it for IP and port validation. Real sing-box 1.14.13 checks passed for generated Reality server and client configurations. No live connectivity test yet.
- The routing page sends its original `routing_revision` as `revision` to `POST /api/routing`. Check it before downloading external rules and compare the snapshot again under the state lock before writing. Older callers may omit the revision. Keep unsaved edits on conflicts. Discarding local edits loads the latest panel draft.
- Home shows the action, target and protocol or source for pending changes. Routing shows the number of match entries and the first outbound for each group. The JSON editor distinguishes connection failures from validation errors and offers a retry. Both editors share a navigation and unload guard.
- Local and imported share links now use URL user information for credentials. Preserve spaces and literal plus signs, TUIC relay mode without congestion control, SNI aliases and client fingerprints. Reject unsupported security modes and Reality links missing a public key. Keep the TLS checks in `internal/config/outbound_import.go`.
- Focused Go tests cover link round trips, the shared editor and stale routing writes. The frontend production build, translation check and Go build passed. Before the Reality changes, all 41 checks in `web/scripts/panel-regression.html` passed in a local DOM harness. The browser could not reach the workspace preview. Check the updated screens in light, dark and liquid themes when a preview is available. No live server was used.

### Released baseline

- `v0.68` (main): routine switches, draft changes, node actions and renaming use existing inline busy indicators. Do not open a second progress dialog for those requests. Preserve errors, explicit confirmations, one-time credentials and core operation progress. Backup recovery reuses the confirmation dialog. Slow switch coverage lives in `web/scripts/panel-regression.html`.
- `v0.68`: the JSON editor shares node, outbound and server routing drafts with the panel. See decision 16 and `internal/config/editor.go`.
- Home retains its existing authenticated read-only server configuration. The shared select aligns the selected text vertically in browsers supporting base-select.
- The post-v0.66 portless Cloudflared/Tailscale sync fix is included. Certificate and update locks still guard custom saves. Keep legacy manual files intact until explicit replacement. See decision 16.

- **Core policy:** Both `main` and `test` track the newest published `sing-box` release (including preview prereleases). Channel switching in Settings only switches the SingGate panel channel; there is no dual-kernel split or downgrade config reset.
- **What shipped in `v0.49`:**
  - **Audit & security fixes:** `ForceACME` in `ClusterCompile`, `DiscoverValidCertFiles` for pinning vs. `DiscoverCertFiles` for status, `NormalizeHost` IPv6/scheme fix, DERP `config_path` under `p.Root/tailscale/derp.key`, `EnsureCoreDir` preferring `CoreGroup`, Tailscale/apply/backup/inventory lock guards (`modeMu.RLock` + `isCertTaskRunning()`), manual cert symlink containment and PEM preamble loop, custom-config secret masking and read-only `default_http_client`/non-inline `rule_set` preservation, privileged ports `1..65535` and `cloudflared` (`port: 0`) backup support, `httpupgrade` `transport.host` and `parseVMessLink` fixes, TUIC `cc` / VMess `ws_host` preservation, `RefreshOpenVPNCertsForHost`, WireGuard/IKEv2/VMess address rewriting, `sudo -n` + `--domain` for IPv6 SSH deploys, and IPv6 Cloudflare MASQUE endpoint selection.
  - **HTTPS cert & renewal hardening:** Issuer-scoped `discoverCertFiles()` (isolating Cloudflare Origin CA from ACME prod/staging), wildcard+apex SAN checks (`VerifyHostname(base)`), `NotBefore` (-5m skew) validation, `CertReloader` backoff and `Invalidate()` fallback retention, combined-PEM discovery, `ManualPair.Install()` writing key before cert, `SelectValidationPort()` probing preferred then alternate port (80/443), `ResolveListenAddr()` automatic handling, explicit `"profile": "shortlived"` for staging+prod IP certs, Linux core listener inode tracking for `waitForCoreReload()` (re-verify or fallback to restart), `ManagedDefault()` tolerating expired/rotated managed ACME pins inside `ACMEDir`/`renewed`, mode-aware `systemd-run` worker deadlines (DNS 150s/165s; ip/port 55s/65s), `cert-renewal.json` reset on token/domain/mode changes, rejecting `v1.0-` Origin CA keys in DNS mode, rejecting wildcards in manual mode, `applyDraft`/`handleCoreUpdate` cert-task busy guards, `cmdWaitCert()` synchronous pinning, `install.sh` creating `$ROOT_DIR/renewed` (`0750`), and `cmdVerify()` retries.
  - **Frontend, icons & i18n:** `check-i18n.mjs` now checks both single- and double-quoted `t()` calls with synced EN keys; ref-counted modal scroll lock; Liquid Glass CSS and placeholder fixes; `TaskProgress`, `PasswordModal`, `AddNodeModal`, `CertsPage`, `ClusterPage`, `RoutingPage`, `ExitsPage`, `NodesPage`, `HomePage`, `CustomPage`, `SettingsPage`, `AboutPage`, and `App.tsx` fixes. Desktop navigation icons swapped: **Cluster** uses `Network`, **Server Outbounds** uses `SquareArrowUpRight`.
- **Verification note:** `v0.49` shipped after frontend build, `go build ./...`, and `bash -n install.sh` at the owner's request to conserve tokens; re-run full Go/Bash test suites and add targeted HTTPS cert unit tests in a follow-up. No live VPS or public CA testing was performed.
- **Planned follow-up:** `internal/config/backup.go` intentionally keeps strict `b.Version == version.Version` checking in `v0.49`. A future release should add safe cross-version backup restore with schema migration/validation.

## 1. Standing owner decisions

1. **Positioning:** SingGate is a security-first `sing-box` proxy and VPN gateway (not a lightweight beginner-only ClashGate clone). Primary development focuses on SingGate while ClashGate stays in maintenance mode.
2. **Core & channels:** Both `main` and `test` use the newest `sing-box` release (including preview builds). Panel upgrades bundle/couple core upgrades; there is no standalone `内核版本` card.
3. **Cross-product clusters:** No SingGate ↔ ClashGate mesh relays (`peerStore.compileOptions()` skips `clashgate` peers). Native SingGate ↔ SingGate uses AnyTLS relays; ClashGate ↔ ClashGate keeps VLESS Enc. Cross-product links support SSO open panel, remote upgrade, and explicit node inventory import (`添加节点` adds to both client subscriptions and server `config.json` `outbounds`).
4. **Cluster departure & identity:** Voluntary leave notifies peers concurrently; explicit removal timestamps circulate for 30 days so missed leaves prune safely. Offline peers stay until explicit removal or key rejection. Panel address migrations verify HMAC-SHA256 proof (`cluster-address-v1`) to `/api/cluster/address-proof` while preserving nodes, credentials, tokens, and cluster trust.
5. **Cluster inventory cache:** Persist peer node snapshots to `/etc/singgate/cluster-inventory.json` (`0600`). Serve cache immediately on `NodesPage`; refresh only on explicit refresh, add/sync warmup, cold cache, or background sweep (10-min interval, 4 concurrent max).
6. **Subscriptions:** Serve dual subscriptions: `singbox.json` (`/sub/{token}/singbox.json`) and single-file ACL4SSR `clash.yaml` (`/sub/{token}/clash.yaml`, filtering unsupported protocols). Include per-node「复制 JSON」and batch「复制全部 JSON」(split into `outbounds` and `endpoints`). Do not emit `skip-cert-verify`.
7. **HTTPS certificates:** Modes are IP short-lived, Port, Cloudflare DNS, Origin CA, and Manual (file path or upload). Never stop or modify nginx. Renewals use the final third of leaf validity with transient `systemd-run` workers under the core account and up to 3 automatic retries in `cert-renewal.json`. Manual external paths check every 6 hours without touching source files. Always display full `https://host:port` URLs (with IPv6 brackets) in previews and confirmations; API receives bare hostnames.
8. **Terms of Use modal:** Show「服务条款与禁止用途」(including「在中华人民共和国全境使用。」) only as a login-button confirmation modal (`App.tsx`). Never add it to README.
9. **Anonymous telemetry card:** Keep the disabled「匿名统计」placeholder card in `SettingsPage`.
10. **Navigation & UI:** Desktop priority only (18px Lucide icons, stroke 1.8, 42px rows, trailing lock; **Cluster** = `Network`, **Server Outbounds** = `SquareArrowUpRight`). No bottom-left sidebar version footer. Pure-code `<canvas>` Liquid Glass wallpaper (no `opal.png`). Keep `连接与协议参数` always visible (not collapsible) with stacked `Modal` guides beside shortened Token/Auth Key inputs.
11. **Cloudflare MASQUE:** Pure-Go registration persisted to `/etc/singgate/masque.json` (`0600`), manual click-only (`注册 MASQUE`).
12. **MCP & Remote Control:** 16-hex-char tokens (`TokenHex(8)`), off by default, short centered copy buttons. Remote Control keys cannot be injected into official `singbox.json` client configs.
13. **Backup compatibility:** Strict `b.Version == version.Version` in `v0.49`; cross-version migration is deferred to a future release.
14. **Secrets & docs:** Development docs/comments/commits are English; UI source strings are Chinese with EN parity checked by `web/scripts/check-i18n.mjs`. Public repo: never commit live VPS addresses, tokens, or passwords. Do not access owner VPSs without explicit authorization.
15. **Testing pace:** Skip unnecessary full test runs on urgent/doc-only turns; never touch production Let's Encrypt in tests. A bug fix ships with the program change and one test that covers that change. Do not run the section 3 suite for every fix, and do not re-run tests that already passed when only version files change. Full checks are optional and off by default; 項目管理 runs them only when a check is actually needed. 程式開發 writes the code and that one test. Do not open a second review, and do not use the coding turn as a full test pass.
16. **Custom mode:** The switch only opens or closes the editor. Keep Example, Format, Discard changes (local undo) and Save draft. Read the current panel draft through `ServerEditorDocument`, never the raw core file. Existing inbound and source nodes keep their IDs, types, credentials and source URLs. Add and delete nodes on their dedicated pages. Subscription refresh may replace edits to remote snapshots. Stage edits to `State.Inbounds`, `State.Sources`, `State.Routing` and the log/DNS fragment in one write. Outbound renames update rule references. Route rules use panel groups (members, matches, rule_sets, all_exits). Hide cluster relays, imported targets and peer-only groups. Preserve hidden member priority and finals. Reject stale revisions, missing nodes, unknown keys and invalid targets. Keep legacy rules as `prepend` if they cannot safely map to ordinary groups. Global Apply and Discard include the entire draft. MCP cannot apply while editing is on or a fragment is pending.
17. **Releases:** 項目管理 cuts a version. Do not hand it to 程式開發, and do not treat it as another local test round. Pushing a branch does not build. A test-channel version publishes only `vX.YY-test.1` and does not move `main`. `main` gets `vX.YY` only when the owner explicitly says to follow. That stable cut also publishes `vX.YY-test.1` of the same commit, because the test channel ignores stable tags. Example: `main` `v0.64` requires `v0.64-test.1`; a later test-only `v0.65-test.1` does not publish `v0.65` on `main`. Bug-fix commits stay on `test` until the next version cut and do not each get a package.

## 2. Architecture, layout & invariants

- **Install root:** `/etc/singgate` (CLI: `/usr/local/bin/singgate`, core runs as `sing-box` user). Transient renewal workers run via `systemd-run` under the core account.
- **Key directories:**
  - `internal/config/`: types, paths, `cert.go`, `manual.go`, `compiler.go`, `clash.go`, `protocols.go`, `v042_crypto.go`, `system.go`, `listeners_{linux,other}.go`, `custom.go`, `backup.go`, `outbound_import.go`.
  - `internal/panel/`: HTTP server, `certs.go`, `cert_worker.go`, `cert_renewal.go`, `cert_repair.go`, `manual.go`, `cluster*.go`, `inventory.go`, `tailscale.go`, `masque.go`, `mcp.go`, `custom.go`, `backup.go`, `apply.go`, `updates.go`.
  - `internal/cli/`: installer/ops CLI (`ops.go`, `runtime_api.go`).
  - `internal/update/`: channel resolution and self/core upgrades (latest sing-box release across both channels).
  - `web/`: React + TypeScript + Tailwind v4 + Vite + `lucide-react` (`src/App.tsx`, `src/pages/*`, `src/components/*`, `src/lib/i18n.ts`).
- **Critical invariants:**
  - **Lock order:** Always acquire `modeMu.RLock()` → `update.AcquireLock(p)` → `stateMu.Lock()`. Never hold exclusive locks across external downloads or network calls.
  - **Cert task isolation:** Reject apply, backup, inventory, Tailscale, and core-update mutations with `CodeCertTaskRunning` while a cert task is running.
  - **Managed ACME state:** Keep `$ROOT_DIR/renewed` (`0750 root:sing-box`), `<ACMEDir>/acme` (`0700 coreUser`), and `cert-renewal.json` intact across upgrades. Write private key before certificate on manual installs.
  - **Issuer isolation:** Never mix `cloudflare-origin-ca-origin-ecc` with ACME prod/staging directories; reject `v1.0-` Origin CA keys in DNS mode.
  - **Reload verification:** `ReloadOrRestartCore()` verifies PID/socket-inode change (+ 250ms stability check) before trusting reload, falling back to `systemctl restart`.
  - **Backup / custom config hygiene:** `ManagedDefault()` tolerates expired/rotated managed ACME pins inside `p.ACMEDir` or `<Root>/renewed` while keeping tamper resistance on all other fields.
  - **One server config:** Only the compiler builds `config.json`. `Settings.LiveFragment` holds applied JSON. A nil `State.CustomDraft` means unchanged and an empty draft resets overrides. `internal/config/fragment.go` validates logging, IP-based DNS upstreams and route overrides on save and compile. Mandatory relay direct comes first, then custom rules, then panel rules. Apply validates the combined file and rolls back on reload failure. Backup and peer sync carry the applied fragment only, validated again at the destination. A legacy `manual_config` is never auto-imported. Require an explicit draft and `replace_legacy` confirmation. The old file is backed up to `config.json.before-fragments` with mode 0600. Migrate before backup or sync.

## 3. Release workflow & version bump files

Both `test` and `main` share the same version-bump model:

1. **Version bump files (update together):**
   - `internal/version/version.go`
   - `web/package.json` and `web/package-lock.json`
   - `install.sh`
   - `README.md` and `README.en.md`
   - `web/src/pages/AboutPage.tsx` (top changelog entry)
   - `handoff/README.md`
2. **No build on push.** `.github/workflows/release.yml` runs only on `workflow_dispatch`. A push to `test` or `main` does not package anything.
3. **Test-only version:** Update the version files, push `test`, and dispatch once. Do not fast-forward `main` and do not publish `vX.YY`.
   ```bash
   gh workflow run release.yml --repo ClashGate/SingGate --ref test \
     -f tag=vX.YY-test.1 -f commit="$(git rev-parse HEAD)" -f build_only=false
   ```
4. **Stable cut, only when the owner explicitly says so:** Fast-forward `main` and dispatch both packages of that same commit. Do not re-run tests that already passed.
   ```bash
   gh workflow run release.yml --repo ClashGate/SingGate --ref main \
     -f tag=vX.YY -f commit="$(git rev-parse HEAD)" -f build_only=false
   gh workflow run release.yml --repo ClashGate/SingGate --ref test \
     -f tag=vX.YY-test.1 -f commit="$(git rev-parse HEAD)" -f build_only=false
   ```
   `vX.YY` is Latest. `vX.YY-test.1` is what the test channel can see. `main` `v0.64` needed `v0.64-test.1`; that test package was dispatched after the stable one.
5. **Verification commands (optional, not the default):** A bug fix keeps one test for that change. Use the list below only when a full check is actually required:
   ```bash
   npm --prefix web run check-i18n && npm --prefix web run build
   go vet ./...
   go test -count=1 ./internal/config/... ./internal/update/... ./internal/cli/...
   go test -count=1 -timeout 4m ./internal/panel/...
   bash -n install.sh && bash scripts/test-acme-ports.sh
   ```

## 4. Compact version history

| Version | Highlights |
| --- | --- |
| `0.69` | Test branch adds VLESS Reality with Vision, grouped protocol selection, masked credentials and certificate-aware port 443 checks. |
| `0.68` | Editor shares node, outbound and routing drafts with the panel; inline busy indicators instead of progress dialogs for switches and draft actions. |
| `0.67` | Isolated custom drafts, compiler-owned cluster links, guarded legacy replacement and centered select text. |
| `0.66` | Custom mode no longer locks certificates, routing, nodes, or outbounds (`51fa40b`). The custom page cannot be opened while custom mode is off, and it only validates and saves or resets to the panel default (`808817a`). |
| `0.65` | Leaving custom mode no longer requires an empty draft. It only disables editing, keeps the draft, and does not rewrite `config.json` (`3536906`). |
| `0.64` | Default and custom mode share one `config.json`; the switch only toggles direct editing (`e18b142`). MCP apply is rejected while custom editing is on (`5a84e26`). Pushing `test` no longer starts a release build (`6c15bf1`). |
| `0.63` | Restored same-host cross-port cluster import (`a8b8c5c`) and returned specific panel errors for certificate tasks, incompatible inventories, backups, and settings. Masked saved Cloudflare Tunnel and Tailscale credentials until revealed (`54bd384`). |
| `0.62` | Marked Cloudflare Tunnel Token as required and disabled submission for blank tokens. Made mesh tests independent of hostnames and ACME tests compatible with macOS Bash 3.2. |
| `0.61` | Defaulted new node name input to blank in `AddNodeModal`; backend now auto-names blank port-based nodes as `Protocol-Port` (portless nodes keep protocol name with random suffix on collision). |
| `0.60` | Moved manual cert domain preview into a modal opened directly by clicking Read Certificate; removed inline preview UI & button from the card; added `same_source` interception for unchanged manual cert source/domain; added dedicated non-wrapping `确认更换域名？` modal when domain changes. |
| `0.59` | Granted `sing-box` `CAP_DAC_READ_SEARCH` (keeping `User=sing-box`) and switched manual certs to direct source path reads without copying or 6h sync; relaxed directory checks (allowing `/etc/singgate/certs/`); added domain/IP-only multi-cert picker modal and clarified `manual_path`/`manual_target` copy. |
| `0.58` | Fixed `.sg-node-form .grid > :last-child:nth-child(odd)` CSS rule to exclude `.grid-cols-3`, keeping all three Tailscale Auth Key buttons equal-width on one row. |
| `0.57` | Fixed the three Tailscale Auth Key mode buttons in `AddNodeModal` to stay equal-width on a single row (`grid-cols-3`, `whitespace-nowrap`) and restored each option's original hint underneath. |
| `0.56` | Compacted AddNodeModal Tailscale UI (dropped description, exit node card, and verbose radio cards so it fits without scrolling); suppressed intermediate upgrade toasts so the top-right toast only appears once the update succeeds. |
| `0.55` | Added `Tailscale` (`tailscale`) portless inbound option in `AddNodeModal` to expose this server's local Tailscale exit node to `singbox.json` & `clash.yaml` clients, with `reuse`/`custom`/`login` Auth Key modes and unconfigured warning. |
| `0.54` | ClashGate member nodes on `NodesPage` now display the `singbox` badge instead of `Clash`; SingGate member nodes keep the `Clash` compatibility badge. |
| `0.53` | AnyTLS `|Cluster` relay outbound tags now prefer peer `NodeName` over origin domain, with duplicate-name suffixing in `compileOptions()`. |
| `0.52` | Tailscale default hostname now derives from local `node_name`; moved Node Name card to top of left column on ClusterPage; enforced ASCII letters/digits/hyphens (`ValidateLocalClusterNodeName`). |
| `0.51` | Fixed Tailscale startup crash (`mkdir /etc/singgate/Taildrop: permission denied`) by pre-creating `Taildrop` owned by `sing-box`; disabled Save & Apply when unchanged and surfaced `res.detail` on failure. |
| `0.50` | Simplified manual cert mode to a single directory path (`ResolveManualDir`) with auto-detection; removed upload UI and misleading upload-renewal notice. |
| `0.49` | Audit fixes, deep HTTPS cert/renewal hardening, `Network`→Cluster & `SquareArrowUpRight`→Outbounds nav icon swap, condensed handoff; promoted to `test` and `main`. |
| `0.48` | Panel address migration (`cluster-address-v1` HMAC proof), manual cert SAN selection/upload/6h external watch, full `https://host:port` previews, desktop update button progress. |
| `0.47` | SSH deploy progress & pairing, MCP negotiation/queries, cluster departure reconciliation, shared dialogs, managed ACME renewal workers & task polling. |
| `0.46` | Disk-cached cluster inventory, login-only ToS modal, pure-Go Cloudflare MASQUE outbound, per-node & batch Copy JSON, About brand icons, 50% host info card, mode-linked cert guide modal. |
| `0.45` | Removed cross-product AnyTLS relays; cluster node import adds to both client and server; Tailscale moved to Cluster page; always-visible node params; pure-code Liquid Glass backdrop & GPU caps; NaiveProxy Mihomo compat; default-theme divider fixes. |
| `0.44` | ClashGate-style same-version `test` → `main` release workflow; expanded node params & Cloudflare Tunnel token help. |
| `0.42` | Batch 2 protocols (`masque`, `http` H2/H3, `ikev2`, `sstp`, `wireguard`, `openvpn`, `cloudflared`), Tailscale Exit Node/SSH/DERP, 16-hex MCP/RC tokens, coupled core upgrades. |
| `0.41` | Test-only metadata build of `0.40` (superseded by `0.42`). |
| `0.40` | Security-first positioning, unified latest `sing-box` preview core on both branches, dual `singbox.json` + ACL4SSR `clash.yaml` subscriptions, protocol compat tags. |
| `0.01–0.39` | Initial ClashGate port, core protocols, draft/apply, routing, clusters, SSH deploy, backup/restore, MCP, custom server mode, IPv6, Liquid Glass & default themes, update channels. |
