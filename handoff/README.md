# SingGate Agent Handoff Guide

This document is for whoever builds SingGate, agent or person. It records what the owner has decided, what was verified about sing-box, the proposed architecture, the iteration plan, and a **copy guide to ClashGate**: SingGate is built by copying ClashGate's features slice by slice, so this guide has to explain ClashGate as well, until the copy is finished.

> **Keep this file.** Nothing imports it, so a cleanup may think it is unused; it is the only record of these decisions. Do not delete, move or shorten it. Keep it in English (same rule as ClashGate). Update it in the same commit as every version bump: section 0 (status), the version table in section 4, and any new owner decision in section 1.

## 0. Handover to the next maintainer · 2026-12-27

The latest published [v0.48-test.4](https://github.com/ClashGate/SingGate/releases/tag/v0.48-test.4) points to [a144ba1](https://github.com/ClashGate/SingGate/commit/a144ba14c681fd6bb8594eac3e89adb94672181d). [Release workflow](https://github.com/ClashGate/SingGate/actions/runs/52097157651) succeeded. The stable release is v0.48 and main stayed at ad40c43. Start from the latest test branch including this handover. The next automatic test push would produce v0.48-test.5 if no other test release intervenes. A documentation-only push must use [skip ci] to avoid publishing another binary.

- The owner reported a missing port twice. v0.48-test.3 changed the confirmation but left the manual address choices showing only the hostname. v0.48-test.4 uses panelURL in web/src/pages/CertsPage.tsx for both, including the wildcard input preview. Format the actual settings.panel_port, even for 443, with brackets for IPv6. Keep the API host free of protocol and port. Check both screens when touching this code.
- web/src/App.tsx keeps update progress on the button. A no-update result gets one toast. Only an available upgrade opens the confirmation.
- Manual selection and rotation live in internal/config/manual.go and internal/panel/manual.go. The installer calls verify-cert --select in internal/cli/ops.go. Keep these aligned. The v0.48-test.2 command below pins the earlier version for reproduction. Use the panel test channel to upgrade an existing installation. Reinstallation regenerates credentials and nodes.
- No live VPS, browser or external CA verification of the latest UI fixes. The successful release workflow does not establish live acceptance. Do not access owner servers without explicit authorization. Desktop only. The sister project uses a different core and release process. Its 1.79 test changes are unverified.

## 0. Certificate preview · v0.48-test.4 (2026-12-27)

Use the same full HTTPS address in every manual candidate, the wildcard preview and the confirmation dialog. The API still receives the raw hostname. Test channel only.

## 0. Desktop update check and certificate confirmation · v0.48-test.3 (2026-12-27)

Show full HTTPS URLs with panel ports and IPv6 brackets when confirming certificate changes. Keep progress on the check button. Show a single toast on no update or error and the upgrade confirmation only for a newer version. Test prerelease only. No separate local test run requested.

---

## 0. Manual certificates · v0.48-test.2 (2026-12-27)

SingGate test only. Stable stays on v0.48. Leave ClashGate for a separate pass. The CLI menu says “更换证书 (cert)” / “Change certificate (cert)”. Use the panel test channel for an existing install. Reinstallation regenerates credentials and nodes. On a fresh install pin the test script and binary together.

```bash
curl -fsSL https://raw.githubusercontent.com/ClashGate/SingGate/test/install.sh | bash -s -- --version v0.48-test.2
```

- Choose manual in the installer, `singgate cert` or the desktop HTTPS page. Enter absolute paths to an existing PEM chain and key outside the SingGate root or upload both files. The installer creates the upload directory before prompting. The CLI stages replacements in `certs.new/`. The panel previews SANs and checks the leaf fingerprint again on confirmation. For unattended installation use `--cert-file PATH --key-file PATH` with optional `--domain HOST`.
- Prefer the current covered host, then an unambiguous concrete SAN or a unique local DNS match. IP candidates must match a server address. Ask when ambiguous. Wildcards need a concrete covered hostname. Preserve nodes, tokens and cluster trust on address changes. Verify public DNS and reachability separately.
- External paths are stored in `manual_source`. Read through symlinks and install validated copies under `certs/`. Never change source files, permissions or Nginx configuration. In managed mode the existing watcher checks every six hours. Renew via the original certificate manager. Keep the previous pair on read, validation or reload failure and report it on the HTTPS page. Uploaded files are one-time copies.
- Local coverage includes SAN choice, mismatched keys, changed preview, external rotation, rollback, uploads and installer selection with generated PEMs. No live VPS or public CA run. Mobile work remains deferred.

## 0. Panel address migration · v0.48-test.1 and v0.48 (2026-12-27)

Owner decision for both products. A certificate or host change must preserve cluster membership, existing nodes, ports, credentials, routing and subscription tokens. Upgrade all peers before switching. External clients using the old URL may need to replace the host while keeping the path and token. Ensure DNS and the new HTTPS port are reachable first. Desktop scope only.

Authenticated status announces the current origin. Treat third-party addresses as hints. Before committing a change, POST a fresh nonce and the receiver ID to /api/cluster/address-proof over HTTPS. Verify the original pairing key via HMAC-SHA256 over the newline-separated protocol label cluster-address-v1, sender ID, receiver ID, canonical origin and nonce. Never send a pairing key to the candidate. Reject conflicts and roll back failed local applies. Same-product relays follow the move. Mixed links retain SSO and node sharing without enabling mixed relays.

The certificate task reports acknowledgements. CLI changes are picked up after restart. Pending notifications retry on inventory refresh. Check can recover from another member. Preserve StableTag and rewrite matching imports and session origins. Local Go and mixed HTTPS fixture coverage includes moves in both directions. No live VPS or public ACME switch was performed. Publish test and stable. The shared desktop navigation uses 18px Lucide icons at stroke 1.8 with a separate trailing lock and 42px rows. ClashGate keeps its extra converter after shared items.

### 0. Certificate task progress on test (2026-12-27)

Target v0.47-test.6 on test only. A parent refresh used to cancel the active poll and discard a completed task. Polling now follows the task lifecycle, with non-overlapping requests. After three connection errors or three minutes of monitoring an active renewal, Check progress reads status without submitting another order. Minimize long-running renewal dialogs after two minutes. A client timeout does not cancel a server task.

The old issue was reproduced locally in a React DOM simulation during a parent rerender. Checked success, failure, interrupted status reads and recovery without resubmission. The remote panel could not be inspected because the browser rejected the certificate name. Its actual renewal result remains unknown. No live changes were made.

Changing the host still rotates subscriptions and resets local nodes. Peers store origins and relay destinations. Warn cluster members before a host change. No automatic address migration in this version. Preserve TLS verification and require proof of the same peer identity before any future migration.

### Managed certificate renewal on test (2026-12-27)

Target v0.47-test.5 on test only. The HTTPS page and scheduler use the final third of actual leaf validity for IP, port and DNS ACME certificates. The threshold is a SingGate policy. Manual uploads, custom configurations and Cloudflare Origin CA are excluded. The scheduler reserves up to three automatic jobs in cert-renewal.json, spaced by a quarter of the renewal window with a 1–12 hour bound. Manual requests share the task lock and preserve the automatic count. A successful replacement must cover the target, expire later and be outside its own renewal window.

Initial issuance uses the normal provider. Existing managed installations switch to file-backed TLS by a validated core reload. The panel starts a transient systemd-run worker under the core account with a 55-second deadline and the native provider. Keep the panel running for scheduled renewal. Preserve the renewed directory, ACME account store and renewal record on upgrade. Port validation can use the alternate free port. Never stop or modify nginx. HTTPS shows normalized errors and recovery actions. The desktop workflow, CLI labels and installer use singbox for display while integration identifiers stay unchanged.

Local coverage includes simulated port conflicts, fallback, retry accounting, stale-pair rejection and activation, plus frontend translation and build checks. No real CA, VPS or transient systemd service test was performed. Verify the short worker timeout with real DNS propagation before stable promotion.

### Cluster departure repair on test (2026-12-27)

Test-only iteration for v0.47-test.4. Keep main and Latest unchanged. A voluntary leave notifies peers concurrently. Native peers share explicit removal times via authenticated status for 30 days. A peer that missed a leave can remove the unavailable link on Check even if the departing server has shut down. An offline peer without a matching record stays. A rejected key drops only that link. Neither rollback nor rejection proves that the other panel left. Cross-product membership does not create relays.

Check also compares managed AnyTLS entries against the peer store, including with zero members, and removes orphaned imports. Use the existing validated reload and rollback path only on drift. Keep desktop priority. The panel and configuration Go suites passed locally, including a three-panel missed notification, preservation of an unrelated link, final orphan cleanup and a second check without reload. No live VPS changes.

### Shared desktop dialogs on test (2026-12-27)

Test-only iteration for v0.47-test.3. Keep main and Latest at v0.47. The shared Modal owns the record, heading and spacing. TaskProgress renders elapsed time and an indeterminate bar. Use progress inside an existing modal for a locked submission or TaskDialog for foreground requests lasting over 300 ms. Keep background refresh silent. Certificate signing can be minimized after submission and status reads cannot overlap. In-app navigation with unsaved edits uses ConfirmDialog. Browser unload warnings remain native.

Verified the web build, translation parity and mocked desktop Chromium at 1380 × 840 in light, dark and liquid fallback (WebGL disabled). Checked cluster cancellation, bottom spacing, Escape locking, password input retention after a failed request, timer and automatic dismissal. No live VPS, CA or upgrade operations. Phone-specific work remains deferred.

### Cluster dialogs on test (2026-12-27)

Published [v0.47-test.2](https://github.com/ClashGate/SingGate/releases/tag/v0.47-test.2) from `cc2d3e9` on test. [Build and publication](https://github.com/ClashGate/SingGate/actions/runs/51986731029) passed. Keep v0.47 as the stable release. Cluster dialogs use the SingGate record, a target summary, localized activity text and elapsed time. Confirm membership changes and upgrades before starting. Keep automatic inventory refresh silent. Upgrade progress describes request submission only. SSH shows submission, installation and joining separately, retries stalled status reads and directs the operator to singgate info if a tracked task disappears.

Verified the web build and translation coverage. Mocked Chromium checks covered removal confirmation, long addresses, upgrade progress and Escape locking at 1100 px (light), 375 px (dark with reduced motion) and 430 px (liquid fallback without WebGL). The WebGL confirmation was visually inspected only. No live server operations.

### Release 0.47 (2026-12-26)

Published [v0.47-test.1](https://github.com/ClashGate/SingGate/releases/tag/v0.47-test.1) from `5514863` and [v0.47](https://github.com/ClashGate/SingGate/releases/tag/v0.47) from `54f524b`. Both use the same application source. The stable release is Latest. The release-only trigger was removed after publication. Push normal changes to test for numbered prereleases and publish stable only on request.

- [Test build](https://github.com/ClashGate/SingGate/actions/runs/51952326541) and [stable build](https://github.com/ClashGate/SingGate/actions/runs/51952555818) passed the installer and certificate checks, version guards, deployment and mesh tests, MCP regression tests, embedded UI build and Linux amd64/arm64 checksum verification. These were targeted tests.
- Browser checks used simulated deployment responses at 1320 and 390 px. They covered cancellation, locking during execution, credential reveal, reopening the result, updating the member list, and continuing a failed join. A live VPS installation, live CA renewal and an external MCP client session were not exercised.
- For a deployment made with an older panel, look for the original result in the deployment log before upgrading. If unavailable, run `singgate info` on the target to see the panel address. Only `singgate reset-password` generates a replacement password and revokes existing sessions. Use Add existing panel to finish pairing without reinstalling.

The SSH deployment dialog confirms the target, locks while running and reports installation and pairing separately. The backend uses the same mesh join as Add existing panel. It reads the structured installer result, with a fallback for the stable v0.46 summary. Credentials are available to the initiating session for up to 15 minutes or until another deployment. A failed join can be retried without reinstalling. CI exercises local panel pairing without a live VPS.

The member summary counts online and offline members only. Mesh failure counts represent operations, so report partial sync only after an action. MCP now negotiates protocol versions, checks origins, handles ping and notifications, validates ports, preserves request IDs and exposes cluster, certificate, pending change and dual subscription queries. Keep the existing disable/re-enable token policy.

### Historical release 0.46 (2026-12-26)

Released `v0.46` from `d86efbc` after `v0.46-test.8`. The initial SSH / MCP changes also shipped as `v0.46-test.9` before promotion to 0.47. Earlier status entries below are historical.

- The installer uses TCP 80 first, then 443 for native TLS-ALPN-01. Port selection survives reloads. Interactive installs can switch to Cloudflare DNS with a domain and token. Cluster deployment reports both ports busy only on failure.
- Every 12 hours the panel checks local expiry. Within 24 hours of expiry or after expiration it can change a blocked challenge port. The core owns issuance and retries. The CLI offers recovery for invalid certificates and supports `singgate cert-repair`. Only changing the address or mode via the separate certificate wizard can reset nodes and subscriptions. Live CA issuance and long-term recovery on a VPS require independent verification.

- Local and cluster node badges share `config.ProtocolLabels`, falling back to the original protocol identifier when no label exists. Both cached and fresh inventories resolve labels on the receiving panel, without requiring a peer update or cache reset.

- Cluster layout uses two independent desktop columns. Tailscale sits below the add/deploy panel on the left. The single-column mobile order is unchanged. The Nodes page omits redundant sing-box badges for local and cluster nodes, retains Clash compatibility badges and recommends AnyTLS in incompatibility messages. The About page keeps the ClashGate link and uses the owner’s new Mihomo description.

- Batch JSON now uses the subscription compiler's node grouping, reserved tags, endpoint types and ShadowTLS detours. It includes saved imports even when the remote inventory is unavailable. Draft changes and pending removals stay out of this export. The single-node buttons still copy the individual source objects.
- Managed imports, removals and snapshot changes now commit through the existing validated reload and rollback path before publishing client copies. Custom mode remains manual. Member removal now uses the validated reload path for both legacy and mesh peers. On failure, the panel reports the error and rolls back membership so the user can retry.
- Inventory requests serialize per origin. Different peers may fetch concurrently. A cancelled bulk refresh no longer marks the entire cluster offline. Node actions use the shared busy guard and receive the updated panel state directly. A partial cache triggers one automatic fetch on the Nodes page.
- Default theme adds a moving sidebar marker, staggered status cards, matching card icons and reduced-motion handling. The mobile toolbar uses two rows. Cards wrap long rates and addresses. The dashboard badge reports configuration only, and the speed tooltip uses elapsed sample time. Session changes clear QR data and edit dialogs.
- Verification covered `go test ./...`, `go vet ./...`, the web production build, zh/en parity and Chromium with mocked panel responses at 320, 390, 480, 768, 1024 and 1366 px. Regression tests cover duplicate source tags, endpoint grouping, draft isolation, failed reload and per-peer locking. No VPS, real multi-host traffic or device import test.
- Follow-up fixes in the same candidate: local subscription copy failures are tracked by filename for the current process. An authenticated warning remains until a successful write for each affected file. The Nodes refresh action retries both copies. Mesh removal and config sync now update Clash as well as sing-box. Backup failures do not undo an already successful live reload.
- Both inventory refresh actions return `inventory_partial` and failed/total counts when any member lacks a successful snapshot. The UI keeps the updated state and displays a warning instead of a success toast. Removed the unused `all_outbounds_json` string and redundant local compilation from state responses. External integrations using that field should switch to `all_nodes.outbounds` and `all_nodes.endpoints`.
- Regression checks cover independent backup failure and recovery, removal of the legacy field, and inventory failure counts.

### Offline handling and background refresh after `930d50f`

- The Nodes page shows stored imports in the existing member card even if the peer is offline, inventory access is denied, or a snapshot is missing. Individual removal is local. The Cluster page and node cards use the offline flag from the panel. A confirmed remote deletion still follows normal reconciliation.
- Local removal, peer unlink and leaving the cluster use the same membership transaction. Leaving all links commits the local drops together before peer notification. The transaction filters imports by origin, sanitizes draft and live routing, updates the server config and refreshes both subscription copies. A failed reload leaves the member and its imports available for retry. Results from a different pairing at the same origin are ignored.
- HTTPS panels check cache age 30 seconds after startup. A full sweep runs when due, with a ten-minute interval and at most four requests at once per sweep. A manual full refresh postpones the next automatic sweep. A single peer lookup or cache prune does not reset the full inventory timestamp.
- Default-theme startup uses a compact logo and loading bar. Copy feedback and modal motion respect reduced motion. Chromium checks used mocked API responses for offline removal, sibling retention, missing cache and normal imports. Regression tests exercise expiry, rollback, cache pruning and both client formats. No live deployment.

### Previous published build

Following Decision 60, Decision 63, and Decision 64, **`test`** is at **v0.46** (`v0.46-test.4` Pre-release), while **`main`** remains on stable **`v0.45`** (`7037aa0`, GitHub `Latest`). What ships in **v0.46-test.4** (on top of `v0.46-test.1`..`3`):
- **Per-node & batch Copy JSON on NodesPage (`web/src/pages/NodesPage.tsx`, `web/src/lib/i18n.ts`):**
  - Added **「复制 JSON」** on both applied local inbound rows (via backend-supplied `outbound_json`) and cluster member node rows (`node.outbounds`), covering protocols without share URIs (ShadowTLS, MASQUE, IKEv2, SSTP, OpenVPN).
  - Added **「复制全部 JSON」** in the Inbound Nodes header, combining all applied local nodes and imported cluster nodes into a single deduplicated JSON payload split cleanly into `outbounds` and `endpoints` (`masque`, `ikev2`, `sstp`, `wireguard`, `openvpn`).

### Previous `v0.46-test.3` highlights (included in `v0.46-test.4`)
- **Mode-linked HTTPS certificate guide button & in-modal 5-mode tabs (`web/src/pages/CertsPage.tsx`, `web/src/lib/i18n.ts`):**
  - Moved the certificate guide button directly beside the **「证书方式」** `<SgSelect>` (matching the `How to get` side-by-side layout) with a dynamic mode-specific label (`IP 证书指引` / `端口模式指引` / `DNS 指引` / `Origin CA 指引` / `手动证书指引`).
  - Added 5-mode switcher tabs inside the centered guide `<Modal>` (initialized to the currently selected form mode) and removed stale "左侧" wording from guide steps.

### Previous `v0.46-test.2` highlights (included in `v0.46-test.3`)
- **About page brand & open-source project icons (`web/public/brand/clashgate.png`, `web/public/brand/sing-box.svg`, `web/src/pages/AboutPage.tsx`, `web/src/index.css`):**
  - Bundled ClashGate's official cat logo (`clashgate.png`), official SagerNet `sing-box` SVG (`sing-box.svg`), inline GitHub Octocat SVG on the GitHub pill, and clean `lucide-react` icons for `MiSans VF` (`Type`), `sing-geosite` (`Globe`), and `sing-box-dashboard` (`LayoutDashboard`). Section headings (`更新日志`, `友链`, `鸣谢`) remain icon-free.
- **Comprehensive UI, copy & default-theme polish (`web/src/pages/HomePage.tsx`, `ExitsPage.tsx`, `RoutingPage.tsx`, `ClusterPage.tsx`, `CertsPage.tsx`, `CustomPage.tsx`, `SettingsPage.tsx`, `App.tsx`, `index.css`, `lib/i18n.ts`):**
  - **HomePage & CSS:** Changed `#host-info-card`（「服务器信息」）from 100% full width to **50% width** (left column) with crisp horizontal key-value rows in default, dark, and Liquid Glass themes; removed the remaining title dots and `ACL4SSR 自动同步` pill; shortened `直连地址` / `API 密钥：`; tightened default-theme `--sg-border`, `--sg-host-row-border`, and card shadows.
  - **ExitsPage:** Removed unclosable top red error banner (routed all errors to global toast), removed `来源名称（可选）` field (backend auto-derives hostname), flattened nested `SourceRow` node cards, trimmed verbose copy/footnotes, and unified submit button size to `sm`.
  - **RoutingPage:** Passed `onNotify={showToast}` from `App.tsx`, replaced top unclosable save/error banners with global toast, and removed `1`/`2` numeric step badges in `RuleEditor`.
  - **ClusterPage:** Switched default tab to `existing` (**「添加已有面板」**), updated outdated mutual-relay copy, removed unclosable top red banner + `刷新配对状态` button (routed errors to toast), and unified `添加到集群` button size to `sm`.
  - **CertsPage:** Moved the right-hand setup guide card into a mode-linked button beside **「证书方式」** + centered `<Modal>` with 5-mode tabs, keeping the form card clean at 50% width on desktop.
  - **CustomPage & SettingsPage:** Replaced remaining `window.confirm` dialogs (`loadFile` in CustomPage, backup restore in SettingsPage) with centered `<Modal>`s; condensed CustomPage top warning to one line; unified `重置密钥` and modal copy buttons to `size="sm"`. Kept the disabled **「匿名统计」** placeholder card per owner preference (Decision 64).

### Previous `v0.46-test.1` highlights (included in `v0.46-test.2`)
- **Cluster member nodes local disk cache (`internal/config/paths.go`, `internal/panel/inventory.go`, `cluster.go`, `cluster_link.go`, `handlers.go`, `web/src/pages/NodesPage.tsx`):**
  - Persists fetched member node snapshots to `/etc/singgate/cluster-inventory.json` (`0600`). `/api/state` serves `cluster_inventory`, so `NodesPage` renders cached nodes immediately on open with **zero remote requests** when cache exists.
  - Cache updates only on explicit Refresh / Refresh Nodes, async warmup after cluster `add` / `mesh-sync`, cold cache (when members exist and cache file is absent), and prunes departed members on disconnect.
- **Login-page Terms of Use / Prohibited Uses modal (`web/src/App.tsx`, `web/src/lib/i18n.ts`):**
  - Intercepts every click on the login button with a centered modal (`服务条款与禁止用途`, Decline / Agree & Sign in) tailored for a proxy/VPN tool, including **「在中华人民共和国全境使用。」** (login modal only, not added to README).
- **Cloudflare MASQUE server outbound (`internal/panel/masque.go`, `server.go`, `handlers.go`, `internal/config/outbound_import.go`, `compiler.go`, `web/src/pages/ExitsPage.tsx`):**
  - Pure-Go Cloudflare WARP MASQUE registration (no `openssl` subprocess, manual click-only — no startup auto-register), persisted to `/etc/singgate/masque.json` (`0600`) and registered via `POST /api/masque/register`.
  - Emits a sing-box `1.15.0` `masque-client` endpoint (`protocol: "cf-connect-ip"`, `version: 3`, `http2_connect_mode: "plain"`, `disable_capsule_context_id: true`, 10-year self-signed P-256 client cert, SPKI SHA-256 pin) routed into top-level `endpoints` by `CompileRoutedServer` and selectable in Server Routing.
  - Added the Cloudflare MASQUE card above External Subscriptions in `ExitsPage.tsx`.

### Historical 0.45 on main and test (2026-12-24)

Following the ClashGate-style `test` → `main` release workflow (Decision 60), **`v0.45`** is now promoted unchanged to **both `test` and `main`** (GitHub `Latest` release `v0.45`, superseding `v0.45-test.1`..`7` and `v0.44` `d0ae6c0`). What ships in **v0.45**:
- **Default-theme divider fix, semantic color polish, Advanced badge removal & stability pass (final `v0.45`; `web/src/index.css`, `ClusterPage.tsx`, `ExitsPage.tsx`, `NodesPage.tsx`, `CustomPage.tsx`, `SettingsPage.tsx`, `AddNodeModal.tsx`, `App.tsx`, `internal/panel/handlers.go`):**
  - Added a Tailwind v4 `@layer base { *, ::before, ::after { border-color: var(--sg-border); } }` reset in `web/src/index.css` plus explicit `divide-[var(--sg-border)]` classes on `ClusterPage.tsx` and `ExitsPage.tsx`, eliminating black `currentColor` dividers in the default light theme.
  - Removed the `高级功能` warning pill from the Settings **「自定义服务端」** card and updated the locked-tab tooltip (`请先到设置页开启自定义服务端`).
  - Removed the 3 remaining `.sg-node-dot` dots inside ClusterPage count chips, added row hover highlight on member cards, removed dead `syncPassword` state, routed ExitsPage success notices through global auto-dismissing toast (`onNotify`), replaced hardcoded `slate-*` colors in `NodesPage.tsx` and `AddNodeModal.tsx` with semantic CSS variables, added an empty/retry hint in `NodesPage.tsx` when `cluster_member_count > 0` but inventory fails, and replaced `CustomPage.tsx` inline confirm banner + `window.confirm` reload with a centered `<Modal>`.
  - Deduplicated `readPeerStoreLocked()` in `buildClientState` (`internal/panel/handlers.go`) so `/api/state` reads `peerStore` once per request.
- **Cross-product mesh relay removal, dual client+server cluster node imports, and Cluster/Nodes/Exits UI polish (`v0.45-test.7`, Decision 62; `internal/config/compiler.go`, `routing.go`, `types.go`, `backup.go`, `internal/panel/cluster_mesh.go`, `inventory.go`, `handlers.go`, `routing.go`, `exits.go`, `cluster_link.go`, `web/src/pages/ClusterPage.tsx`, `NodesPage.tsx`, `ExitsPage.tsx`):**
  - Cancelled cross-product SingGate ↔ ClashGate AnyTLS mesh relays (`peerStore.compileOptions()` skips `product == "clashgate"` peers; paired with ClashGate `1.75` skipping `product == "singgate"` peers). Native SingGate ↔ SingGate AnyTLS mesh and ClashGate ↔ ClashGate VLESS Enc mesh remain intact; cross-product pairing remains panel-management-only (SSO open panel, remote upgrade, node inventory).
  - Upgraded NodesPage cluster node import so **「添加节点」/「移除节点」** adds/removes cluster member nodes (including ClashGate nodes) to **both** client subscriptions (`singbox.json` / `clash.yaml`) **and** live server `config.json` `outbounds` (validated and selectable in Server Routing via `ServerTargetsForCluster`, with automatic routing sanitization and hot reload).
  - UI fixes: removed unclosable top green notice banner in `ClusterPage.tsx` (routed to global auto-dismissing toast), removed all leading `.sg-live-dot` dots before machine names in `ClusterPage.tsx` and `NodesPage.tsx`, replaced inline `leave-all`/`remove`/`upgrade` confirmation banners with a centered `Modal` dialog, made the member header bar transparent in `NodesPage.tsx`, removed the `已启用互联出站` notice banner in `ExitsPage.tsx`, and added `cluster_member_count` to `/api/state` (`ClientState`) so the Cluster Member Nodes card renders immediately on page load without delayed pop-in.
- **Cluster UX overhaul & NodesPage Cluster Member Nodes (`v0.45-test.6`, `internal/panel/cluster.go`, `cluster_link.go`, `cluster_link_nodes.go`, `inventory.go`, `web/src/pages/ClusterPage.tsx`, `NodesPage.tsx`):**
  - Fixed bidirectional machine-name exchange (`meshIdentity` announces `LocalClusterNodeName` in `name`; `meshPair`/`meshSync`/`checkPeer`/`meshReadNodes` fall back to `name` when `node_name` is empty), persisted member `Offline` state across checks (eliminating the bogus `paired` /「已配对，尚未检查」state and inflated waiting counts), and allowed triggering remote upgrades on ClashGate peers (paired with ClashGate `1.74`).
  - Added an animated progress modal when adding a panel to the cluster; stripped verbose version/last-seen/relay-tag lines, per-row Check, Open Login Page, and「查看节点与更多操作」from ClusterPage member rows, keeping only machine name, green-tinted `ClashGate` badge, origin URL, and「打开面板 / 更新 / 移除」.
  - Added a ClashGate-style「集群成员节点」card directly to `NodesPage.tsx` (via `POST /api/cluster` `all-inventory`), showing real peer names, green `ClashGate` badges, one-click add/remove, and hiding incompatible nodes with clean `无节点` / `所有节点均不兼容` / `其他节点不兼容` placeholders.
- **NaiveProxy Mihomo v1.19.36 & mixed-cluster interop + sing-box `1.15.0-beta.6` WireGuard cleanup (`internal/config/clash.go`, `protocols.go`, `compiler.go`, `internal/panel/cluster_link_nodes.go`):**
  - Marked `ProtoNaive` as Clash/Mihomo-compatible in `EvaluateClashCompat`, exported local and cluster-imported Naive nodes in `clash.yaml` (`type: naive`, `protocol: https`, `udp: true`, `udp-over-tcp: true`), enabled `udp_over_tcp: true` on sing-box client Naive outbounds, and added NaiveProxy bidirectional import/export to SingGate/ClashGate mixed cluster inventory (`cluster_link_nodes.go`, paired with ClashGate `1.73` `panel/cg_cluster_nodes.py`).
  - Removed deprecated `allowed_ips` from single-peer WireGuard server and client configs for `sing-box 1.15.0-beta.5/6` compatibility.
- **Sidebar & Add/Edit Node modal Liquid Glass alignment + further GPU optimization (`web/src/App.tsx`, `AdaptiveControls.tsx`, `AddNodeModal.tsx`, `index.css`, `liquid-glass/engine.ts`, `glass-layer.tsx`, `controls/glass/runtime.ts`, `controls/Switch.tsx`):**
  - Removed the bottom-left sidebar version footer (`v{version}` + `sing-box {core_version}`).
  - Unified `SgSelect` with `SgInput` (same 40px height, 16px Liquid Glass radius, translucent sheen, and single-line `truncate leading-4` labels), fixing the mismatched GlassSelect vs input look and eliminating hover label wrapping on fields like `HTTP/3 伪装地址（可选）` while removing modal WebGL select lenses.
  - Capped Liquid Glass WebGL2 backing-store DPR at `1.25` (main engine) / `1.5` (controls), disabled idle `cursorLight` redraws by default, and gated `pointermove`/`scroll` `wake()` calls so ordinary mouse movement and scrolling perform zero WebGL redraws.
- **Moved Tailscale networking to the Cluster page right column (`web/src/pages/ClusterPage.tsx`, `web/src/pages/SettingsPage.tsx`):** Relocated **「Tailscale 组网」** (Exit Node / Tailscale SSH / subnet routes / self-hosted DERP relay) from Settings into the Cluster page right column directly beneath「本机名称」(matching half-width grid cards instead of 100% full width).
- **Always-visible node parameters & stacked guide modals (`web/src/components/AddNodeModal.tsx`, `web/src/pages/ClusterPage.tsx`, `web/src/lib/i18n.ts`):** Removed the collapse/expand toggle on「连接与协议参数」so protocol fields are always shown directly in the node modal; placed a matching right-side secondary `SgButton` (**「如何获取」**) beside shortened inputs for both **Cloudflare Tunnel Token** and **Tailscale Auth Key**, opening dedicated stacked `Modal` guides with step-by-step instructions.
- **Fixed last-row vertical alignment on Nodes page (`web/src/pages/NodesPage.tsx`):** Removed `last:pb-0` from inbound and cluster-imported node rows so the final row keeps symmetrical `py-4` / `py-3.5` padding and vertically centered text/buttons.
- **Liquid Glass pure-code wallpaper & topbar fix (`web/src/components/LiquidBackdrop.tsx`, `web/src/index.css`):** Replaced the 1.39 MB `opal.png` with a pure-code macOS 26/27-style procedural `<canvas>` wallpaper and eliminated the faint topbar `backdrop-filter` rectangle.

### Historical 0.44 on main and test (2026-12-24)

Both `main` and `test` advanced together to **v0.44** (`d0ae6c0`, intentionally skipping `0.43` to unify both branches cleanly onto the new ClashGate-style release channel workflow). What shipped in **v0.44**:
- **ClashGate-style same-version `test` → `main` release workflow (Decision 60):** `internal/update/channel.go`, `internal/update/update.go`, `scripts/package.sh`, `install.sh`, `web/src/pages/AboutPage.tsx`, and `.github/workflows/release.yml` now support `vX.YY-test` / `vX.YY-test.N` prereleases on `test` (visible only to test-channel panels) and promoting the exact same unchanged source to `main` as `vX.YY` `Latest`.
- **Node modal UX polish (`web/src/components/AddNodeModal.tsx`, `web/src/lib/i18n.ts`):**
  - **「连接与协议参数」** is now expanded by default in both Add and Edit node modals (still collapsible via summary).
  - Added a **「如何获取 Token？」** help toggle button beside **Cloudflare Tunnel Token** for `cloudflared` nodes, revealing clear step-by-step Cloudflare Zero Trust instructions.

### Historical 0.42 on main and test (2026-12-24)

Both `main` and `test` advanced together to **v0.42** (`f8f7534`, superseding the `v0.41` test metadata prerelease `1179426` and incorporating the `b02779a` polish fixes). What shipped in **v0.42**:
- **Batch 2 sing-box 1.14/1.15 server protocols (7 protocols, `internal/config/v042_crypto.go`, `protocols.go`, `compiler.go`, `clash.go`, `web/src/components/AddNodeModal.tsx`, `NodesPage.tsx`):**
  - **MASQUE (`masque`):** HTTP/3 CONNECT-IP VPN (`masque-server` / `masque-client` endpoints with `/24` IPv4 + `/64` IPv6 auto-allocated subnet via `AllocateVPNSubnetIdx`, TCP+UDP, Clash-incompatible).
  - **HTTPS Proxy H2/H3 + CONNECT-UDP (`http`):** TLS-backed `http` inbound/outbound with HTTP/2 & HTTP/3 ALPN and CONNECT-UDP support (TCP+UDP, **Clash-compatible** `type: http`, `https://` share URI).
  - **IKEv2 (`ikev2`):** IPsec VPN (`ikev2-server` / `ikev2-client` endpoints, single-port UDP NAT-T with `listen_port == nat_traversal_port`, PSK authentication + `post_quantum: "preferred"`, Clash-incompatible).
  - **SSTP (`sstp`):** TLS PPP VPN (`sstp-server` / `sstp-client` endpoints, username + password, TCP, Clash-incompatible).
  - **WireGuard Server (`wireguard`):** Auto-generated X25519 server/client keypairs (`crypto/ecdh`) + 32-byte base64 preshared key, UDP, **Clash-compatible** (`type: wireguard`), `wireguard://` share URI.
  - **OpenVPN Server (`openvpn`):** `openvpn-server` / `openvpn-client` endpoints in `mode: "tls"` with auto-generated 20-year pinned ECDSA P-256 self-signed cert/key (`verify_client_certificate: "none"`) + username/password and selectable `udp` or `tcp` transport (Clash-incompatible).
  - **Cloudflared Tunnel (`cloudflared`):** Portless (`port: 0`) Cloudflare Tunnel inbound (`token`, `protocol: auto|quic|http2|h2mux`, `post_quantum`), emitting no client proxy outbound (Clash-incompatible).
  - Client subscription compiler (`CompileRoutedClient`) splits client endpoint objects (`masque`, `ikev2`, `sstp`, `wireguard`, `openvpn` identified by `IsClientEndpointType`) into top-level `endpoints` while keeping their tags in `selector` / `urltest`.
- **Tailscale Mesh Networking (`internal/panel/tailscale.go`, `internal/config/compiler.go`, `core_ports.go`, `web/src/pages/SettingsPage.tsx`):**
  - New `POST /api/tailscale` endpoint and Settings **「Tailscale 组网」** card + configuration modal.
  - Supports server `tailscale` endpoint (`state_directory`, `auth_key`, `hostname`, `control_url`, `advertise_exit_node`, `advertise_routes`, `ssh_server`) and optional self-hosted `derp` service (`listen_port`, `config_path: <root>/derp.key`, `tls`, `verify_client_endpoint: ["tailscale-ep"]`, optional `stun` UDP port) with port collision checking, firewall open, `CheckCoreConfig`, and rollback on error.
- **Per-node traffic, Certs UX, Server Outbounds, MCP/RC tokens, coupled core upgrades, and cleaner Home sub card (carried from `b02779a`):**
  - **Fixed per-node traffic accounting for sing-box (`internal/config/system.go`, `internal/panel/server.go`):** parses `metadata.type = "<inboundType>/<inboundTag>"` with 2s polling and 10s throttled saves (`PollWithSaveInterval`) so local nodes (including ShadowTLS inner loopback) accumulate traffic accurately. (Cluster-imported nodes connect directly to peer VPSs and do not have local traffic counters on this host.)
  - **Refined HTTPS certificate card (`web/src/pages/CertsPage.tsx`):** title **「切换模式域名」**, unified submit **「校验切换信息」**, universal pre-flight confirmation modal, non-locking 5-mode dropdown, and automatic public IP resolution when address is blank in `IP 证书` mode.
  - **Streamlined Server Outbounds (`web/src/pages/ExitsPage.tsx`, `internal/panel/exits.go`):** renamed left card to **「出站节点」**, auto-derived manual source names from node tags, and made remote subscription source name optional (auto-derived from URL hostname).
  - **MCP & Remote Control modals, coupled core upgrades, and cleaner subscription card (`SettingsPage.tsx`, `HomePage.tsx`, `App.tsx`, `internal/panel/mcp.go`, `dashboard.go`, `updates.go`):** vertically centered copy buttons in `.sg-mcp-field`, shortened MCP & Remote Control tokens to 16 hex chars (`TokenHex(8)`), removed standalone `内核版本` card/triggers (sing-box upgrades alongside panel releases), and removed verbose client-import / Clash-filtered-node hints from the Home subscription link card. (Official sing-box clients store Remote Control servers in app-local DB and reject unknown JSON keys in `singbox.json`, so the Remote Control key cannot be written into client config JSON.)

### Historical 0.41 test prerelease (2026-12-24)

Published as GitHub Pre-release `v0.41` (`1179426` on `origin/test`, a version-metadata test build of `v0.40` source `b60b608`). Merged into `test` via `-s ours` so `v0.42` advances cleanly on top of both `origin/test` and `origin/main` without force-pushing.

### Historical 0.40 on main and test (2026-12-24)

Both `main` and `test` advance together to **v0.40** on top of v0.39 (`f0efbde`). Per owner decisions 55–57, SingGate now positions itself as a **security-first sing-box proxy and VPN gateway** (not a lightweight beginner-only ClashGate clone) and **unifies both `main` and `test` onto the newest sing-box release (including preview prereleases)** so there is no dual-kernel maintenance or channel-downgrade reset workflow.

What ships in **v0.40**:
- **Unified latest sing-box core across both `main` and `test`:** `internal/update/channel.go` (`selectLatestCoreRelease`), `install.sh` (tilde-normalized semver `sort -V`), and `.github/workflows/release.yml` (semver-aware `jq` comparator) all pick the newest published sing-box version (including preview builds such as `v1.15.0-beta.5`) on both `main` and `test`. Channel switching in Settings only changes the SingGate panel channel; no config-reset dialog or downgrade reset exists.
- **Dual client subscriptions (`singbox.json` + single-file ACL4SSR `clash.yaml`) & redesigned Home card:** Copied ClashGate's single-file ACL4SSR YAML template into `internal/config/resources/clash.yaml.tpl`, compiled by `internal/config/clash.go` and served at `/sub/{token}/clash.yaml` (plus `/etc/singgate/client/clash.yaml` local backup). Automatically filters out Clash/Mihomo-unsupported nodes (`naive`, `hysteria2` with `gecko` obfs) and falls back cleanly when no Clash-compatible nodes exist. Home `#sub-card` switches between `sing-box` and `Clash` with format-specific URLs, copy buttons, QR import links (`sing-box://import-remote-profile?...` vs `clash://install-config?url=...`), config previews, backup paths, and a subtle filter notice when Clash skips incompatible nodes.
- **Protocol compatibility tags (`sing-box` / `Clash`) + Refresh Nodes + dot cleanup:** Every inbound node (`NodesPage.tsx`), cluster member node, and cluster-imported node (`ClusterPage.tsx`, `NodesPage.tsx`) shows `sing-box` and `Clash` badges directly after protocol type, with Clash highlighted red when unsupported. Compatibility (`clash_compatible`) is computed and persisted on create/edit/import, and `POST /api/inbounds/refresh` (**「刷新节点」** in the Inbound Nodes header) refreshes imported cluster nodes from peers and re-evaluates Clash compatibility across all local and imported nodes. Removed the redundant leading dot before protocol types (`.sg-node-proto::before`) and status count chips (`.sg-node-dot`) on the Nodes page.
- **sing-box 1.14 / 1.15 enhancements (Batch 1):**
  - **Hysteria2**: added `gecko` UDP obfuscation (`min_packet_size: 512`, `max_packet_size: 1200`, automatically marked Clash-incompatible), `bbr_profile` (`conservative` / `standard` / `aggressive`), and optional HTTP/3 `masquerade` URL (when obfs is off).
  - **Client `singbox.json`**: removed deprecated TUN `stack: "mixed"` to enable sing-tun's native TCP/IP stack, enabled optimistic DNS caching (`dns.optimistic: true` + `experimental.cache_file.store_dns: true`), and enabled `resolve.route_only: true` gated to `version.ReleaseChannel == "test"`.
  - **Official sing-box client Remote Control**: new Settings card + one-time Bearer credential modal (`remote_control_enabled`, `remote_control_token`, `POST /api/remote-control/reset-token`) authorizing `/singbox-api/` via `Authorization: Bearer <remote_control_token>` (proxied upstream with `ClashAPISecret`).
  - **Cloudflare Origin CA 15-year certificate mode (`cf-origin`)**: sing-box native `certificate_providers` `type: "cloudflare-origin-ca"` (`origin-ecc`, `5475` days, auto-detects `v1.0-` `origin_ca_key` vs `api_token`) wired across `internal/config/compiler.go`, `cert.go`, `internal/panel/certs.go`, and `CertsPage.tsx`.
  - **Custom server JSON Schema & formatter**: `GET /api/custom/schema` runs `<CoreBin> schema` and `CustomPage.tsx` adds Format JSON + Download JSON Schema controls.
- **Planned next (`v0.41`, Batch 2 — approved by owner):** New sing-box 1.14/1.15 server protocols & Tailscale (`masque-server`, `http` H2/H3 + CONNECT-UDP, `ikev2-server`, `sstp-server`, `wireguard` server, `openvpn-server`, `cloudflared` inbound, and `tailscale` Exit Node / SSH / DERP). Section 4 items (Tailcat, USB/IP, netns, L3 bridge, TLS spoof/disorder, Hysteria Realm) remain deferred.

### Historical 0.39 on main and test (2026-12-24)

The owner requested a new stable release from the latest pushed source. Both branches advance to the same versioned commit on top of v0.38 (08edf188), which includes ca70244 and the v0.37 notification fix. The main branch was an ancestor of test with no main-only commits. Version 0.39 changes release metadata only, preserving all shipped fixes and the latest-stable installer entry point. Publish v0.39 from main via the existing Release SingGate workflow, with the exact candidate SHA and build_only unchecked. The stable build does not pin a prerelease sing-box core. Do not republish v0.38 or create a second release for the same tag.

### Historical 0.38 preparation (2026-12-24)

The v0.38 test candidate builds on v0.37 (`70ec04b`) with feature commit `ca70244`:
- **Record logo palette (`web/public/brand/singgate.svg`, `?record3`):** Replaced the cyan/blue/lilac + yellow disc with a deep obsidian-indigo vinyl disc, subtle concentric grooves, balanced ice-white sheen arcs, and a cobalt-blue center label with a light spindle hole and crisp bevel rim that reads clearly across default, dark, Liquid Glass, and login backgrounds. Harmonized floating note accents in `.sg-record`.
- **Default theme UI polish (`web/src/index.css`, `NodesPage.tsx`):** Refined light-mode architectural hierarchy (pure white sidebar against cool alabaster canvas, crisp card elevation, custom `<select>` chevron, recessed segmented-control tray with elevated active pill, pixel-aligned 38px desktop toolbar buttons including language picker, circular borderless mobile header logo, full-width horizontal Server Info stat tiles on desktop without regressing Liquid Glass's transparent vertical-divider layout, and clean disabled vs busy switch cursors).
- **Stability & compatibility fixes:**
  - `internal/panel/dashboard.go`: Dedicated `Proxy: nil` loopback transport so system `HTTP_PROXY`/`HTTPS_PROXY` env vars cannot break `/dashboard/`, `/singbox-api/`, or `/clash-api/`; cleared both read and write deadlines on streaming Clash API and sing-box API proxies.
  - `internal/panel/server.go`: Explicit `.pdf` and `.webp` MIME types in `serveEmbeddedFile` for minimal Linux hosts without `/etc/mime.types`.
  - `internal/config/system.go` & `internal/config/cert.go`: Bounded timeouts on `ufw`, `firewall-cmd`, `systemctl`, and `journalctl` commands; fixed per-line UFW rule matching; filtered CGNAT/non-public interface IPs in `GetHostInfo` via `IsPublicIP`.
  - `install.sh`: Support sing-box `2.x+` in major/minor check, fall back through `-musl` and `-glibc` tarballs on older glibc hosts, and use `mktemp` for Cloudflare verification responses.
  - Frontend: Added `AbortController` timeouts to all GET API helpers (`api.ts`) and backup restore (`SettingsPage.tsx`), iOS Safari `setSelectionRange` fallback in `clipboard.ts`, `max-w-lg` Glass modal width (`Modal.tsx`), `--sg-warn-btn` contrast (`ConfirmDialog.tsx`), text-selection preservation on revealed dashboard URL/secret (`HomePage.tsx`), and touch pointer drag reordering on routing rule handles (`RoutingPage.tsx`).
- Verified `npm run check-i18n`, `npm run build`, full `go test ./...` (including previously failing `TestGuardVersionConsistency` and `TestGuardAboutChangelog` now synced to `v0.38`), `go vet ./...`, and headless Chrome desktop visual checks across default, dark, and Liquid Glass themes.

### Historical 0.37 preparation (2026-12-23)

The v0.37 candidate includes 40bb9ce, which reapplies d35669a on top of v0.36 (a315dfd), preserving 5b8da44 and 57ba753. This supersedes the earlier top-centre placement on authenticated desktop pages. Keep notifications below the toolbar actions, aligned with the right edge of the cards even on wide displays. All tabs reserve 54px above the first row so a normal one-line confirmation fits without moving content. Keep login notifications separate.
Verified the production web build, translation parity and Go preview build. In local Chromium, toggling Auto Update on Settings showed a saved notification aligned with the toolbar and card edge in default and glass at 1440px and dark at 1920px.

For every development stage, fetch and integrate the latest target branch before making changes; push completed changes promptly. Before a release, confirm the intended changes are present on the remote branch. Publish v0.37 from test using the exact release candidate SHA; keep stable Latest unchanged.

### Historical 0.36 preparation (2026-12-23)

The v0.35 test release points to 23f37b3. The v0.36 candidate packages the pushed test changes at 5b8da44 and 57ba753: China group naming, routing order/UI, legacy reject cleanup, certificate UI, MCP, backup and outbound fixes. This release preparation only synchronizes package metadata and handoff. Release SingGate on test with tag v0.36 and the exact version commit; keep stable Latest unchanged. The GitHub Actions build and packaging checks are required; no additional full-suite or VPS tests are claimed.

### Historical 0.35 preparation (2026-12-23)

The v0.34 tag is at 2f40077. The v0.35 test candidate includes the desktop changes in 558bf4e and the wallpaper in f55db68. This version commit only updates release metadata and documentation. For publication, Dot should run Release SingGate on `test` with `tag=v0.35`, the full SHA of the 0.35 version commit and `build_only` unchecked. Pushing source does not publish the prerelease. Keep stable Latest unchanged.

- Glass uses an original generated wallpaper in `web/src/assets/opal.png`. It replaces the old SVG waves. Do not bundle Apple wallpaper assets. Vite fingerprints the local PNG and the embedded panel serves it. Keep the cover-fitted image in `LiquidBackdrop` so the glass renderer samples the same crop. Verified the built image checksum and reviewed Settings and Home in local Chromium.
- The record keeps the same geometry. Use the lighter cyan, blue and lilac palette with a warm centre. Keep the sidebar's accessible label without a visible navigation heading. Notifications now appear at the top centre, below the desktop toolbar.
- Bundle MiSans VF locally from the pinned `@luzixu/mi-sans` package. Keep the original WOFF2 files, Xiaomi credit and bundled license PDF in About. The interface uses MiSans for Chinese and Latin text. Preserve the dedicated monospace and display faces. There is no external font request.
- Settings follows the ClashGate test layout at 2a6cccf. The default and dark themes include descriptions. Glass keeps compact labels. Anonymous statistics is a disabled, unchecked placeholder with no backend or analytics.
- The active navigation lens and action canvases have invisible margins. Give the nav its remaining height and constrain canvas overflow inside the padded dialog body. The outer container scrolls when the content genuinely needs more room. Do not clip the select trigger.
- Verified the production build and translation parity. All 56 font resources and the license matched the font package checksums. Local Chromium checked all three settings themes, disabled statistics, a simulated clipboard error toast, the delete and core update prompts without confirming, and scrolling in a short window with advanced node options open.

### Historical 0.34 preparation (2026-12-23)

The last suffix tag is v0.32-test.3 at 3577314. The numeric tag v0.33 points to b96d793 and predates the desktop and MCP changes in 3fa7bfa. The next test candidate is v0.34. A source push does not publish it. Dot will run Release SingGate on `test` with `tag=v0.34`, the full SHA of the 0.34 version commit and `build_only` unchecked. Keep Latest on the stable release.

Since the v0.33 tag, the server routing editor shows full-width rules in priority order. New defaults place Proxy selection first and use `reject` for the block outbound. The earlier 0.33 notes below describe the previous ordering and tag.

### Desktop Glass, record mark and MCP follow-up

- `web/public/brand/singgate.svg` is the single vector source for the record, with two circles and one arc. `RecordMark` spins the disc independently from the five floating notes on the sidebar and sign-in page. The panel and favicon use a new asset query because the server caches SVGs for seven days. Keep the illustration and three-stripe flags.
- Use the installed [Liquid Glass UI](https://liquidglass.onemorethink.dev/docs) kit. The official [documentation source](https://github.com/bilalgursen/liquid-glass/blob/eb79ea775ff7f099145a2731c4468dc756337fbf/src/docs/content.ts) and components describe the host, canvas and WebGL2 fallback contract. `GlassPanel.tsx` uses a clear GlassLayer as the host's first child with a refracting bezel. Dashboard lenses exclude the shell so the backdrop supplies color without repeating foreground text. Navigation, grouped actions, inputs and dialogs use the kit. Keep the CSS fallback for startup and browsers without WebGL2. Toasts are at the top right, including during dialogs.
- The protocol selector retains the full WebGL stretch and its 48 px trigger. Avoid clipping the host, adding a permanent CSS outline, or forcing a different height. Keyboard focus has a separate ring. The local popup renderer in `glass-popup.tsx` splits the two canvases inside a rounded inset for width-matched stretch animations. Keep their masks complementary so the moving rim stays on one canvas. For an ongoing quick stretch the popup also accounts for elapsed time after a missed frame, capped at 250 ms. This avoids stretching an empty menu across multiple slow frames. Recheck both changes when pulling kit updates.
- Settings keeps MCP compact. Enabling it or confirming a key reset returns `mcp_token` once at the top level of the successful response with no-store caching. The manually dismissed dialog exposes separate copy actions for the endpoint and key. The token never belongs in ClientState, session refresh, or browser storage. A repeated enable while already enabled does not return it. Switching off suspends access. Switching back on preserves the configured key and shows it once for that activation. Only a confirmed reset rotates the key.
- Local checks used the production web build embedded in the Go preview, the translation parity check and the full Go panel package. Chromium at 1440 × 940 checked sign-in, home, routing, settings and About. The MCP card stayed 96 px tall across activation. Verified both clipboard values, dismissal, refresh without redisclosure, key rotation and disabling. A 64-character key fits on one line before and after reset. Chromium with SwiftShader showed no white box in sampled frames on hover or opening Add Node → Protocol and ArrowDown/Enter selected TUIC. A separate SwiftShader trace showed multi-second stalls on both first and subsequent openings. After the timing change, the last option reached over 95% opacity on the third sampled frame on both openings. Software rendering still took about 6.2 s and 7.2 s from pointerdown, respectively, including several seconds before the first frame. These are local diagnostic samples only. Smoothness on a hardware GPU remains unverified. No deployment or release was performed for these changes.

### Earlier 0.33 findings and investigation history

- **Original report: Glass controls show a white rectangle during motion.** On desktop Chrome, open Add Node and interact with the protocol selector. The owner reports that the first opening can be slow or stutter, and a white box appears behind the glass during expansion. They also observed a white box while hovering and controls stretch, so inspect shared glass controls as well as the select popup. The owner reports the problem still appears after the latest attempted fix. The exact cause and whether the first-open delay remains after that attempt are unconfirmed.
- Investigation history: `6bc7329` replaced only the protocol popup with a CSS frosted surface. The owner disliked its appearance and asked to retain the original liquid-glass animation. `ae0cb77` restored the WebGL selector and allowed its trigger canvas to overflow the project-level `overflow: clip` rule. The frontend build passed, but the owner subsequently reported the issue still appears. Do not treat either change as a confirmed fix. The latest build was prepared for the VPS and the owner was given a manual deployment command; successful deployment was not independently confirmed.
- Earlier investigation plan: reproduce on the desktop Glass theme and inspect computed backgrounds, borders, outlines, overflow and canvas layers during hover and popup animation. The trigger has project-specific translucent white background/outline styles and the upstream select has its own background/border. Determine which layer creates the rectangle before modifying it. Profile the first opening separately. Relevant files are `web/src/components/AddNodeModal.tsx`, `web/src/components/AdaptiveControls.tsx`, `web/src/components/liquid-glass/glass-select.tsx`, `web/src/components/liquid-glass/glass-popup.tsx` and `web/src/index.css`. The installed framework is [bilalgursen/liquid-glass](https://github.com/bilalgursen/liquid-glass), not the separate moerat library. Preserve the liquid-glass appearance and keyboard accessibility. Record actual desktop verification and any remaining limitations.
- Issue 18. The pending panel on Home uses a translucent background on Glass, a bounded scroll area and theme-aware scrollbars. The desktop login is settled and unchanged.
- Issue 19. Only server defaults change. Fresh installs, preview and Restore routing defaults use Microsoft, Apple, Telegram, Streaming, Proxy selection and 🇨🇳 China Direct in this order. China still expands into three sets. Unmatched traffic follows Proxy selection. Existing installations retain their saved policies until the operator restores defaults, saves and applies. Never overwrite a legacy or empty policy at startup.
- New groups start on direct. The block outbound uses the existing internal tag `singgate-reject`. With `all_exits` the compiler adds available imported and cluster exits to Dashboard choices without persisting their names in the group. An existing group retains its explicit members. The owner reverted the half-width layout. Show all Routing rules in priority order at full workspace width without a search field, keep the footer for draft actions only and give both condition fields the same container, label, input and help styles. Keep implementation details, matching logic and workflow tutorials out of persistent UI copy. Use short input syntax hints and actionable errors. Edit names and conditions here, change the current outbound in Dashboard.
- External HTTPS .srs URLs share the rule_sets array with existing preset IDs. Saving a draft downloads missing files through the public-address subscription transport. The local path under `rule-set-imports` uses a hash of the entire URL. The core receives only a local binary reference. URLs can contain private query strings and must stay out of logs. Limit 32 distinct imports per policy, 16 MiB each, 64 MiB inflated, 30 seconds per batch. The panel verifies the SRS envelope and compressed stream. Application still passes through core config checking. Existing bundled presets retain their seed and refresh logic.
- The URL is the cache key. Use a versioned URL to import new content. There is no scheduled refresh or cache eviction for custom files. Backup and sync carry URLs, so a new machine needs upstream access on first import. Template changes never alter client subscriptions.
- Verification covered the web build, translations, targeted Go tests for config, update selection and authenticated draft/apply with a simulated transport, invalid data, reuse and local paths. Chrome used the built frontend with fixture data to inspect the Glass pending panel and routing list and add a URL. Both Linux package architectures contained the test marker. The initial 0.33 build upgraded a 0.32-test.3 VPS without changing state or config hashes. Chrome showed both pending themes and six defaults. Applying an external GitHub SRS produced a local binary reference, passed sing-box check and allowed a live direct/block/direct switch via the controller API. Testing stopped with the extra test group still on direct. The later full-width UI revision was not deployed to that host. GitHub release publication remains unverified.

## Historical v0.32-test.3 — server routing defaults

Fresh installs and the preview initialize draft and live server routing from the client's ordered ACL4SSR list plus GeoIP CN. Existing installations keep their own policies, including deliberately empty ones. Restore routing defaults replaces the editor draft only. Save and apply to activate. Keep the cluster inbound direct rule first. The server does not copy client DNS or automatically use imported nodes. ProxyLite and unmatched traffic share the proxy selector, initially direct. BanAD and BanProgramAD default to block with direct available. The single China choice expands to ChinaDomain, ChinaCompanyIp and GeoIP CN. Preserve old GeoSite and GeoIP selections when editing unrelated rules.

AI search covers 12 provider/tool sets and two regional categories. The 13 additional SRS files were checked against SagerNet/sing-geosite rule-set tree e544a9dda8539174c1d2682c331bdea1352d5ad3. Chromium preview verified adding Claude and Gemini, saving and restoring the 11 groups. Both 1.14.10 and 1.15.0-beta.4 loaded all 29 sets with upstream unavailable, blocked an ad match and passed loopback traffic.

## Historical v0.32-test.3 — direct-only server routing

Keep direct as the built-in fallback even without any imported outbounds. The server rule download client must dial normally. Explicit detour to an empty direct outbound passes static checks but breaks initial downloads on sing-box 1.14.10 and 1.15.0-beta.4. Provision bundled public SRS files under rule-set-seeds at panel startup and upgrade for initial_path. Keep upstream refresh enabled. The dashboard only lists active groups. An ads match routed to direct allows the traffic.

Verified the three direct-only groups (CN, ads, AI) through authenticated save/apply tests with real config checks and simulated reload. Separately started both real cores with offline seeds and with a loopback rule server without seeds. Checked group listings and local proxy traffic. No VPS or systemd verification.

## 0. Test channel v0.32-test.2 (historical)

The old process used the next numeric test suffix on the same base version. The release workflow sets the runtime label. Keep the source version at 0.32 and leave stable Latest unchanged.

- Desktop login animation is settled. Keep the lighter frame, static blue fur accents and lit windows at night.
- Logout requires confirmation from the server or an expired session. A late background state response cannot supersede newer accepted state. Clipboard failures are reported consistently. The custom editor uses the existing unsaved-navigation guard plus confirmations before reloading or importing over local edits. Preview generates its baseline from applied nodes.
- The cluster page reads the existing deployment task on mount and retries status reads after connection failures. It never retries the deployment request automatically. A concurrent deployment receives HTTP 409. Task state remains in memory and does not survive a panel restart.
- Confirm backup restoration before uploading. Check API listener ports during reload and restore the prior server config on reload or state persistence failure. The optional client copy is written after commit. Recovery is best effort and does not undo firewall changes.
- Verified with targeted Go tests, translation checks, production builds and Chromium against a local preview. Covered clipboard failure, aborted logout, unsaved edits, delayed refresh, invalid archive and cancellation. Deployment polling used simulated responses. Core operations were simulated. No live deployment.

## 0. Desktop sign-in after 0.32

The owner removed the V relay, the flying star and butterfly sequence, and the balloon emblem. Keep the independent music-box notes, the rabbit's cap badge and the privacy gestures. All watchtowers use the same simplified blue, pink and white three-band motif. The SVG flags share the canvas tower coordinates and sit outside the dark theme's luminosity blend.

## 0. Status for 0.32 (historical)

The stable release candidate on `main` includes the desktop UI work through `7fb7f41` and the illustrated sign-in revision below. Use the existing manual release workflow for v0.32. Check GitHub Latest for publication status. Keep the test branch and prereleases independent.

- Focus on desktop. The signed-out form in `web/src/App.tsx` keeps the existing authentication endpoints, language selector, autofill and password visibility button. A successful login now resets password visibility for the next session.
- `web/src/components/Valley.tsx` paints a seeded landscape once on mount. The watchtowers and wall represent the GFW. `LoginSky.tsx` draws the pilots in SVG. The blue cat shields its eyes while the rabbit raises a telescope. Keep the decorative input limited to a boolean indicating whether the password field is nonempty.
- `SkyFlight.tsx` keeps the butterfly, ribbon and V relay. Its final note targets the SVG inside `.sky-music-box`. The continuous notes in `login-sky.css` are independent of that journey. Respect reduced motion. The single vector source for the music box, favicon, navigation, Settings, About and both READMEs is `web/public/brand/singgate.svg`. Preserve its `music-box` group ID. The old PNG clip and sizing guidance is historical.
- Checked translation parity, production TypeScript/Vite build and the version and About guards. Local desktop Chromium ran against the built Go binary with `serve --preview` on loopback. Exercised Chinese and English, bad credentials, login, visibility controls, clearing, logout, session reload and reduced motion across the default, Glass and dark themes. The preview uses temporary credentials and simulated core operations. No live VPS or mobile acceptance.

### Earlier desktop UI and sign-in work (0.31 source, superseded by 0.32)

Update this guide alongside meaningful UI or workflow changes even between releases. Record the owner's decisions, what was checked and what still needs a live environment. This iteration keeps 0.31 and the existing manual release process.

- Commits `7e22de8` and `f30ab8a` cover the desktop Glass navigation, language selector, notification close control, certificate actions and node editor. Keep the existing React stack and WebGL glass renderer. Check mode changes at desktop width, especially when extra certificate fields appear.
- The signed-out branch in `web/src/App.tsx` owns the form, language selector and version footer. `web/src/components/LoginSky.tsx` and `login-sky.css` own the decorative SVG scene, theme colors and motion. `SkyFlight.tsx` drives an 18-second Canvas sequence. A star passes a V-shaped relay, grows wings and becomes a note that lands on the brand mark. The note sits above the form with pointer events disabled. The flight stops on hidden tabs and is disabled at widths up to 960px. Only a boolean indicating whether the password field has text reaches the scene. It slows the flight, makes the cat cover its eyes and brings the pink rabbit closer with a telescope. Clearing the field reverses both gestures. Never pass the password, its length or keystrokes to decorative components.
- The sign-in panel uses a feathered backdrop. The login music box emits notes independently of the flight. The clip path for the login and navigation marks follows the existing square brand artwork. Recheck it if the artwork changes. Desktop Chrome was checked with an empty field, dummy input and a cleared field without submitting credentials. Keep only the language menu in the upper corner. Reduced motion disables animation and transitions. The scene needs no external assets or animation library. Authentication and session APIs are unchanged.
- To preview from `web/`, install dependencies with `npm ci --no-audit --no-fund` if needed, then run `npm run dev -- --host 127.0.0.1 --port 5173`. The local Mac launcher in `.scratch/` is optional and untracked. Vite proxies API calls to port 18443. Rendering the form alone does not verify sign-in.
- Both `npm run check-i18n` and `npm run build` passed. Desktop Chrome checks covered the flight, password interaction, Chinese and English forms, and an invalid-credentials alert with a mocked API. Successful authentication needs a running backend. Keep temporary test pages out of commits.

## 0.31 baseline (historical)

### Update channels

The owner requested a test branch and paired channel switches. **Settings → Update channel** asks for confirmation before changing both binaries. The backup card uses compact export and restore actions on one row.

- `main` ships stable releases. `test` ships published prereleases for opt-in users. Publishing is manual on either branch. Keep the README installer on GitHub Latest. A source push alone does not deliver a binary.
- The test build sets `version.Running` to e.g. `0.31-test.1` at link time. `version.Version` stays numeric for backups and peer compatibility. The running binary selects the channel for manual checks, weekly checks, self-updates and core updates. Missing prereleases fail explicitly.
- `singgate switch-channel stable|test` is also the detached job behind the confirmed UI action. It validates both versions and checks the current config before swapping, then restarts both services and attempts to restore both binaries on failure. It preserves live config and drafts. Downgrades are intentional when returning to stable.
- Verification included browser checks with mock responses, update handler tests, simulated download/restart failure and rollback tests, and generated server and client configuration checks with official sing-box 1.15.0-beta.4. No customer VPS is involved.

### HTTPS in 0.31

- **切换证书模式** operates on the existing host. Keep node credentials and subscription links intact. A mode requiring a different host guides the operator into the separate address workflow. DNS token-only updates still use the token endpoint.
- **更换地址** sits next to the address on the certificate card. Both workflows share the certificate selector and setup instructions. During address changes, filter methods by the new host and keep the preferred method when compatible. Manual replacements can be staged under `/etc/singgate/certs.new/`.
- The owner confirmed that a successful address change replaces all inbound nodes with one fresh default Hysteria2 node and rotates the subscription token. **Keep the panel login password and port.** This default node uses TLS and an automatically generated node password. Do not generalize that to custom authentication configurations.
- Reject unchanged addresses across modes, including equivalent IPv6 spellings. Check for drafts again after issuance. On credential write failure attempt to restore the previous state, core config and staged certificate changes. Multi-file recovery is best effort.
- Verified with targeted Go tests (real temporary state and auth files, simulated core and issuance), a production web build, translation parity and Chromium with simulated API responses across three themes. No live ACME request or VPS change.

## 0. Status for 0.30

**Historical 0.30 baseline.** Check GitHub Releases for publication status.

The owner now permits choosing the glass framework on visual quality. A local comparison of the same routing list and editor with Glisse 1.0.2 and Liquid Glass UI retained Liquid Glass UI for its refractive controls and translucent dialog. No Glisse dependency was added. The new backdrop and surface styles live outside the registry. The mobile header groups actions into two rows and centers the current navigation item.

- Inbound cards expose the share link only. The API representation is unchanged.
- Server routing uses first-match order. Search includes conditions and targets. Clear the search before reordering. The first selector member is the primary exit. Additional members allow manual switching. A new rule must never capture unmatched traffic. Only renaming an existing group referenced by the final route should rename that reference. Empty and explicit direct final values display as one choice.
- The UI trims and deduplicates matches and checks prefix syntax and policy limits before saving. Keep Go validation authoritative. A separate baseline follows refreshed drafts when clean and blocks saving an observed conflict until the operator discards local edits. There is no server-side compare-and-swap guarantee. Save the draft, then apply it globally.
- HTTPS shows the current address next to an inline edit action and asks for an address automatically when the new mode requires a different kind of host. Keep the destructive-change warning, outstanding-draft guard and final confirmation. Changing the target resets nodes and subscription links after certificate success. Token-only updates still use the token endpoint.
- Validation used the production web build, Chinese/English parity checks and local Chromium with simulated session, state and routing responses. Covered rule search, primary selection, IPv4 rejection, IPv6 acceptance, deduplication, final-route preservation, rename, reorder, refresh conflict and discard, certificate confirmation cancellation and node actions. No live certificate issuance, service reload, traffic test or release.

## 0.29 baseline (historical)

The following notes describe 0.29. The 0.30 changes above supersede the older panel behavior.

- **The Glass skin is rebuilt, not removed.** The owner clarified that removing it in 0.28 misunderstood the request. Settings again offers **默认 / 深色 / 玻璃** (Glass), using the unchanged official WebGL2 registry components for buttons, inputs, selects, tabs, switches, dialogs and toasts. Information panels remain stable and readable instead of using glass everywhere; the background is a restrained coloured stage (owner decision 42, superseding decision 40's removal clause).
- The language menu is viewport-positioned outside the toolbar's clipping/scroll container, and its outside-click check includes the portal itself. English → Chinese is verified with real clicks in Glass mode. Certificate target changes are hidden behind a button and edited in an independent dialog, including IP/domain mode transitions. The misleading **Copy links from local nodes** section is removed from Server outbounds; applied nodes expose Copy link on the Nodes page instead.
- Public outbound fetching now uses one IANA-aware public-address policy for URL validation, DNS answers, redirects and actual connections. IPv4-mapped addresses are unmapped consistently, literal public addresses skip DNS, mixed public/private answers are rejected, and peer checks use the same classifier. Unit tests cover these paths.
- Server routing is now a concise ordered rule list with a separate editing dialog. The dialog separates basic information, match conditions and outbound selection; it includes searchable `.srs` presets, selected-rule chips, custom domain/IP help, an explicit default outbound, unsaved-change confirmation and a clear draft/Apply distinction. Rename updates a group's fallback reference, concurrent background refreshes cannot overwrite unsaved edits, and navigation/back/reload guards protect unsaved work.
- The shared Modal keeps stable input focus, traps keyboard focus, and only the topmost nested dialog responds to Escape. Mobile dialogs scroll their content independently. Local mock browser checks exercised add/edit/search/outbound selection/draft save/errors, nested Escape, navigation protection and a 375×667 viewport.
- Backend hardening includes authenticated dashboard, sing-box API and legacy Clash API proxies; the advanced custom editor is server-gated while restore remains available. Subscription fetching rejects private/special destinations on DNS and redirects without discarding public IPv4 support. Outbound fetch failures return `502 source_fetch_failed`. Browser and MCP Apply now share one transactional implementation covering configuration, state, subscription-token and rollback errors.
- Platform and maintenance fixes cover Linux dual-stack bind probing, Linux `/proc` socket ownership, removing Windows `netstat` ownership guesses, complete expected core listener checks during certificate changes, certificate-file restoration (including previously missing files), Cloudflare token redaction, and CLI update error propagation. Failed core startup does not silently discard the recovery backup or print “update complete”.
- The browser panel is re-aligned with ClashGate's shell, home cards, status rail, pending-change panel, settings, About page and management pages. Language stays in the header rather than Settings; **Node converter** is removed from navigation. Custom server editing is opt-in and locked behind **Settings → Advanced features** until enabled. The 0.25 certificate page keeps target changes inside the certificate-mode card, and Cluster has a local-name card.
- The subscription is a compact sing-box 1.14 native config with ACL4SSR-style policy groups, TUN/mixed inbounds, DNS split routing, cache and 28 binary `.srs` rule sets. Every referenced file is embedded in SingGate and served from the panel's local `/rule-sets/` path; the client still refreshes from that local URL daily, but no upstream GitHub host appears in the subscription. It uses `http_clients` + `route.default_http_client` rather than the deprecated `download_detour`. The generated config is about 19 KiB instead of the 424 KiB inline Tower export.
- The subscription QR encodes `sing-box://import-remote-profile?url=…&…#SingGate - <host>`, which opens the iOS sing-box profile form with both URL and name populated.
- The runtime control panel is the official `SagerNet/sing-box-dashboard`, served by sing-box's native 1.14 `services` API (`type: "api"`) on a loopback port with the existing API secret. The core downloads the dashboard assets to `<root>/acme/dashboard`. The panel exposes same-origin `/dashboard/` assets and `/singbox-api/` gRPC-Web/WebSocket proxy, and a login-protected `/dashboard-launch` page writes the API URL and secret into the dashboard's browser-local server list before redirecting. No new public port is opened and the secret is never placed in a URL. `zb_url` remains only as a compatible wire field pointing to the launcher.
- Client routing is no longer configurable: every subscription uses the fixed compact ACL4SSR profile. Legacy client-routing data is ignored, removed from sync/backups, and `/api/client-routing` rejects writes; server routing remains editable through `/api/routing`.
- Node credentials are edited directly. Add and Edit expose the fields that apply to the selected protocol: username, password, UUID, PSK, Hysteria2 obfuscation and its password, ShadowTLS inner password, SNI, Host/Path and client TLS fingerprint. Edit prefills current plaintext values. Omitting a field keeps it, a prefilled unchanged value preserves it, clearing one credential regenerates only that field, and a supplied value is preserved after server-side validation. The Nodes page again has **Copy config**, which copies the applied node's sing-box outbound JSON; pending drafts still expose no copyable configuration.
- The browser UI continues to follow ClashGate closely across Home, nodes, dialogs, Exits, cluster, certificates, custom server, settings and About. The server-information card no longer spans both columns on wide layouts.
- Server routing can attach the 13 curated `.srs` presets to policy groups alongside custom domain/IP rules. Server configs point those presets at their maintained GitHub upstreams (SagerNet sing-geosite/sing-geoip and pinned ACL4SSR conversions from Tower). The 38 bundled snapshots remain available without authentication at `/rule-sets/{name}` with a one-hour public cache, but in 0.26 they exist solely for the fixed client subscription. Client subscriptions still contain only SingGate-local `/rule-sets/...` URLs and have no GitHub dependency (owner decision 38, refining decision 37).
- Server outbounds are share-link first: imports accept safe native sing-box JSON, HTTPS subscriptions and common share links for VLESS, VMess, Shadowsocks, Trojan, Hysteria2, TUIC, AnyTLS, Naive, Snell, HTTP and SOCKS. Imported nodes can be copied again as share links, and the Server outbounds page lists applied local nodes whose share link round-trips through that importer. Standard URIs are used where the protocol has one; NaiveProxy uses the community `naive+https://` convention because no official URI specification exists. ShadowTLS v3 needs a Shadowsocks + ShadowTLS two-outbound chain and is deliberately not accepted by the generic one-node importer. Insecure TLS, custom detours and file/network override fields remain rejected.
- The 0.22 cluster behavior below remains current: direct reciprocal AnyTLS exits, one-time quick-open, verified same-project sync, membership rollback, and applied-import refresh. See the end-of-file verification notes.
- The one-line README entry runs `main/install.sh`, which selects the latest published stable tag by default. A new commit on `main` alone does not change that installed version.

### 0.29 verification and remaining work

- `npm run check-i18n` (498 UI keys + 95 backend API codes), the production frontend build, `go test -count=1 ./...`, `go vet ./...`, Windows and Linux `go build ./...`, `npm audit --audit-level=moderate` (0 vulnerabilities) and `git diff --check` passed on the final tree. The official Liquid Glass registry files remain byte-identical to the previously installed registry sources.
- Local browser checks verified the real Glass controls, English → Chinese selection, certificate target dialog opening/focus/cancellation, and the 375×667 layout. The final mobile title and description do not overlap, input focus is retained, and form text does not overflow horizontally. Desktop content panels stay opaque and readable; mobile dialog sizing was adjusted through its documented classes without modifying engine or shader files.
- A local mock panel (not the production server) verified add/edit/search/outbound/default selection, draft save, validation errors, stable text-input focus, nested-dialog Escape, navigation guards and the 375×667 mobile layout.
- Official **sing-box 1.14.10** accepted a generated manual-certificate server config using two Chinese-named groups, `.srs` presets, custom domains, an IPv6 prefix and direct fallback, plus the fixed ACL4SSR client config. An earlier local source build without `with_quic`/`with_clash_api` was correctly rejected and was not counted as a valid check.
- The full unit suite includes dashboard and legacy-proxy anonymous rejection, subscription SSRF/DNS/redirect handling, source-fetch/read failure status mapping, shared Apply transactions, custom-mode locking, certificate rollback including absent originals, full expected listener ports, Cloudflare token redaction, Linux socket ownership and update failure propagation.
- Linux and Windows compilation is checked locally. A real Linux VPS with `bindv6only=1`, systemd reload/restart, firewall integration, real ACME, official dashboard downloads and an iOS sing-box import still needs a separate deployment test. No tag, release or deployment is part of this source update.
- Follow-up product work: move cluster SSH deployment state into an application-level resumable task, deduplicate completed certificate-task notifications across page remounts, unify clipboard error reporting, and make Settings/MCP toggles reconcile to authoritative server state after failure. These are usability improvements, not reasons to restore Liquid Glass.

### Manual release workflow

SingGate follows ClashGate's branch lifecycle while distributing compiled Go binaries through GitHub Releases (Decision 60, superseding Decision 51):

- **Day-to-day development happens on `test`:** set the target numeric version in source once (e.g. `0.43` in `internal/version/version.go`, `install.sh`, `web/package.json`, `web/package-lock.json`, `web/src/App.tsx`, `web/src/pages/AboutPage.tsx`, `README.md`, `README.en.md`, and `handoff/README.md`).
- **Publishing a test prerelease (`test` branch only):** publish with tag **`vX.YY-test`** (e.g. `v0.43-test`). If more bug-fix iterations are needed before `0.43` stabilizes, keep the source version at `0.43` and publish **`v0.43-test.1`**, **`v0.43-test.2`**, etc. GitHub marks these as **Pre-release** (`make_latest=false`), so **only test-channel panels detect and upgrade to them**; stable panels ignore them completely.
- **Promoting to stable (`main` branch, same version number):** once `test` is verified stable, fast-forward / sync `test` directly into `main` **without changing any source code or bumping the version**, then publish from `main` with tag **`vX.YY`** (e.g. `v0.43`). GitHub marks it as **Latest** (`prerelease=false`, `make_latest=true`), so **stable-channel panels immediately detect and upgrade to `v0.43`** (the exact same version number as `test`).

A push to `test` automatically builds the pushed commit and publishes `vX.YY-test.N` using the next numeric revision for the source version. Superseded pushes skip publication. Pushes to `main` and tags do not trigger releases.

Manual builds and stable promotion remain available through [Actions → Release SingGate](https://github.com/ClashGate/SingGate/actions/workflows/release.yml):

1. Select branch **`test`** (for prerelease) or **`main`** (for stable).
2. Enter **`tag`**:
   - On `test`: `vX.YY-test` or `vX.YY-test.N` (e.g. `v0.43-test`, `v0.43-test.2`). Base version `X.YY` must match `version.Version` (`0.43`) in source and must be `>=` the current `Latest` stable release.
   - On `main`: pure numeric `vX.YY` (e.g. `v0.43`). Must match `version.Version` (`0.43`) in source and must be strictly newer than the current `Latest` stable release.
3. Paste the full 40-character lowercase **`commit`** SHA from the chosen branch (`git ls-remote origin refs/heads/test` or `git ls-remote origin refs/heads/main`). The workflow verifies the commit is an ancestor of the dispatched branch tip and builds that exact commit.
4. Leave **`build_only`** unchecked to publish, or check it for a read-only build rehearsal with no tag/release write job.

How packaging and update detection work:

- `scripts/package.sh` injects `-X .../version.ReleaseChannel=<stable|test>` and (when `SG_TAG` is set by the workflow) `-X .../version.Running=<tag without leading v>` (e.g. `0.43-test`, `0.43-test.2`, or `0.43`). Meanwhile `version.Version` stays pure numeric (`0.43`) across both channels so backups, cluster peer checks, and About changelog matching remain 100% compatible between `test` and `main`.
- `install.sh` inside the release tarball is rewritten by the workflow to match the exact `SG_VERSION="${TAG#v}"` and latest sing-box preview/stable core version (`SINGBOX_VERSION`). Both `main` and `test` use the latest sing-box release (including preview prereleases) per Decision 55.
- Stable panels query `/releases/latest` (non-prerelease `vX.YY` only). Test panels query published prereleases matching `^v[0-9]+\.[0-9]{2}(-test(\.[1-9][0-9]*)?)?$` and compare revisions with `0.43-test < 0.43-test.1 < 0.43-test.2 < 0.43` (`internal/update/channel.go`).
- Note on one-time transition from v0.41 / earlier v0.42 builds: binaries built before Decision 60 used the old pure-numeric `panelTestTag` regex (`^v[0-9]+\.[0-9]{2}$`), so existing test installs need one manual or stable-channel upgrade to a build containing Decision 60 before automatic `-test` / `-test.N` discovery works seamlessly.
- Only the `publish` job has `contents: write`. It downloads the verified `build` artifact, verifies `SHA256SUMS` and uploaded asset digests, creates the Git tag without moving existing refs, and publishes the release. Release runs are serialized; on failure, inspect and clean up any partial draft/tag explicitly before retrying. Never replace assets or move an existing tag.

### Earlier verification records

- Both gates passed before the bump. The formerly uncompiled 0.03 settings and maintenance slice (section 3.8) passed the web build, both language checks and Go verification, including update and About guards. See the verification notes below. Live upgrades still require a published release and a separate authorized test.
- 0.03 copy notes: the server info card (ClashGate `host_info`) was already copied in 0.01, so nothing was added there. ClashGate's formal / test update channel was **not** copied (decision 12: no branch process); there is one stable channel = latest GitHub release. Anonymous telemetry was not copied (decision 21: the remote endpoint does not exist yet).
- v0.02 is built and compiled (`npm run check-i18n`, `npm run build`, `go build ./...`): added 5 new inbound protocols (**NaiveProxy**, **Snell v6**, **ShadowTLS v3** with loopback Shadowsocks `aes-256-gcm` detour, **VMess + TLS + WS** for CDN, and **Mixed** HTTP/SOCKS5) plus full **HTTPS certificate management** in the web panel (mode switch, domain/IP change with rollback, Cloudflare API Token update without re-issue, failure reason recording in `cert-failed.json`, async task polling) and CLI **`singgate cert [domain]`**.
- Per owner workflow instruction on 2026-12-21, automated/manual test runs were skipped for v0.02 to move rapidly through feature slices; only `web/scripts/check-i18n.mjs`, frontend Vite build (`web/dist`), and `go build ./...` compilation were executed.
- Verified in v0.01 against real `sing-box v1.14.10`: `sing-box check -c` passes for IP / port / DNS-01 ACME server configs and native 1.14 `singbox.json` client configs without contacting the CA; `GET /connections` on `experimental.clash_api` returns a JSON snapshot (`uploadTotal`, `downloadTotal`, `connections`); `dns.independent_cache` is deprecated in 1.14 (omitted from client config). Real-VPS end-to-end ACME issuance (section 2.5 items 1–4) still awaits a Linux VPS test run.
- Reference project: ClashGate, `D:\Cloud\Git\ClashGate` (public repo `github.com/ClashGate/ClashGate`). The original reference snapshot was 1.65. New cluster work targets test 1.69. Read `ClashGate/handoff/README.md` before copying a feature: it is the authoritative history of why ClashGate behaves the way it does.
- sing-box latest stable on 2026-12-21: **v1.14.10**.

---

## 1. Owner decisions (updated 2026-12-27)

- Keep manual certificate input consistent across all three entry points. Infer the panel host from the certificate before asking for an address. External certificate management stays independent of SingGate.


- Address changes retain all nodes, subscriptions and cluster identities. See the migration section above. This supersedes earlier reset instructions.

- **Renewal UI (2026-12-27).** Show manual renewal throughout the automatic window and hide it after replacement. Keep remaining days for display. Show the cause of failure and recovery instructions, and stop after three automatic attempts.

- **Desktop first (2026-12-27).** Defer phone-specific layouts, interactions and mobile acceptance testing until the owner explicitly resumes mobile work. Keep existing responsive behavior. Earlier small-viewport checks are historical and do not establish a mobile support requirement.

These were decided by the owner in the planning conversation. Do not reopen them without the owner.

| # | Decision |
| --- | --- |
| 1 | SingGate is a sister project of ClashGate: same product positioning (one-click proxy server + web panel for beginners), same interaction and core features. Only the proxy core changes: Mihomo -> **sing-box**. |
| 2 | **Code is written from scratch.** ClashGate is a reference, not a fork. Do not port Mihomo details (YAML, field names, reload behaviour); redesign them for sing-box. |
| 3 | **Copy first, agile.** Many small iterations, each copying a slice of ClashGate's existing features and flows, until most of ClashGate is copied. **Do not spend early iterations redesigning architecture or rewriting for its own sake.** New features only start after the copy is done. |
| 4 | **When unsure, leave it out.** Do not design features you are not sure about; skip them and note them here. |
| 5 | **Frontend: React** (not Vue), and it should look very polished ("特别华丽"). ClashGate was small and light; SingGate may change that mindset for the UI. |
| 6 | **Backend: Go.** Backend and ops layer may get a new architecture, but see decision 3: only as much as the copy needs. |
| 7 | **Certificates: sing-box's own ACME (`certificate_providers`) is the primary source**, and the panel should reuse the certificate sing-box obtained. |
| 8 | **Protocols for the first versions: only Hysteria2, TUIC, AnyTLS.** Other sing-box protocols later; the Mihomo-only ones (Snell, Mieru, Sudoku, TrustTunnel, ShadowQUIC, VLESS Encryption) are simply dropped. |
| 9 | **No no-certificate mode.** Let's Encrypt IP certificates make it unnecessary (ClashGate's no-cert / VLESS Reality mode is not copied). |
| 10 | **Install order (same as ClashGate 1.48):** the installer waits until the certificate is issued, and only then prints the panel address. If issuance fails, the install stops with the error. No temporary or self-signed certificate, ever. |
| 11 | **Skins: only 默认 (default, light) and 深色 (dark).** No glass, no Christmas. |
| 12 | **No branch process yet.** There are no users: just write code on one branch. ClashGate's `test`/`main` release flow does not apply for now. |
| 13 | This handoff guide must exist and must also describe ClashGate, because it is the copy guide until the copy is finished. |
| 14 | **Versions start at `0.01`** and are compared per integer segment like ClashGate (`0.09 < 0.10`); never write `0.1` or `0.2`. Next after 0.01 is 0.02. |
| 15 | **Panel languages for the first versions: 中文 (default) + English.** Build the i18n mechanism (with a parity check) from 0.01; Русский / فارسی (with RTL) come in a later copy slice. |
| 16 | **Default node on fresh install:** create **1 Hysteria2** node only (standard HTTP/3, no obfs). |
| 17 | **v0.01 subscription format:** serve only **`singbox.json`** (sing-box 1.14+ native client config) at `/sub/<token>/singbox.json`. Additional formats (`clash.yaml` / `links.txt`) wait for a later slice if needed. |
| 18 | **Binary distribution:** pre-compiled Linux `amd64` / `arm64` archives published via GitHub Releases (`scripts/package.sh`); `install.sh` and `singgate update` download prebuilt binaries rather than compiling on the VPS. Repository finalized in decision 22. |
| 19 | **v0.02 protocol set expansion:** add **NaiveProxy** (`naive`, reuses local cert, TCP H2 + UDP H3), **Snell v6** (`snell`, sing-box 1.14 native, `version: 6`, `mode: "default"`), **ShadowTLS v3** (`shadowtls`, auto-paired with loopback `127.0.0.1` Shadowsocks `aes-256-gcm` detour — explicitly **NOT** SS-2022), **VMess + TLS + WS** (`vmess-ws`, CDN-capable with optional Host/Path), and **Mixed** (`mixed`, plain HTTP/SOCKS5 with random auth). Explicitly **skip VLESS Reality** (sing-box does not track Xray's newer Reality/XHTTP/VLESS Encryption changes) and **skip Trojan** (easily fingerprinted, no special sing-box anti-DPI overhaul). |
| 20 | **Workflow pace (2026-12-21):** owner instructed to skip verification/test runs during upcoming rapid feature-copy iterations and focus on advancing versions cleanly (keep `handoff/README.md` updated on every version). |
| 21 | **No anonymous telemetry for now** (owner, 2026-12-21): the remote endpoint does not exist yet. Do not copy ClashGate's TelemetryDeck heartbeat (1.62) or its Settings toggle until the owner creates the endpoint and says so. |
| 22 | The former SingboxGate name is retired. Use SingGate, singgate and ClashGate/SingGate. No installed base or migration. Verify both stages for 0.04, superseding decision 20. |
| 23 | Push each validated stage to ClashGate/SingGate main, fast-forward only after inspecting the remote tip and workflows. Verify the remote SHA. Do not tag, release or deploy. |
| 24 | **Superseded by 0.18 and decision 32.** Disable all custom activation and edits. Existing installations retain their active file until explicit validated restoration. Prioritize manual cluster administration before backup. |
| 25 | Approved 0.08 identity — the left-leaning music box with milk-white/lavender body, softly blended sky-blue, pink and white trans pride lid and crisp musical note. Keep the approved orientation and composition. |
| 26 | **Indefinitely defer Russian / Persian (RTL), additional protocols, and anonymous telemetry** (owner, 2026-12-21). Do not schedule or implement these items unless the owner explicitly reopens them. |
| 27 | **Rapid development workflow (2026-12-21):** do minimal tests and verification per version, push code directly to `main` after each version without building release archives/packages (still no tagging/releasing/deploying), and do not maintain backward compatibility with older versions (no installed user base yet). |
| 28 | **Skip extra client subscription formats (`clash.yaml` / `links.txt`) for now** (owner, 2026-12-21); keep Backup & Restore and MCP API as "Under construction" UI placeholders in Settings until scheduled. |
| 29 | **Protocol refinement (2026-12-21):** replace `vmess-ws` with `vmess-httpupgrade` (VMess + TLS + HTTPUpgrade for Cloudflare/CDN) and add classic `shadowsocks` (`aes-256-gcm`, not SS-2022) for relay/landing compatibility. |
| 30 | Use only the existing **Add an existing panel** UI for cross-project enrollment. Enter an address and password once; build native memberships, reciprocal encrypted exits and SSO. Do not ask the owner to configure a separate bridge key. Mixed links never sync server configuration. |
| 31 | Both READMEs must always retain a copy-paste one-click command for the latest published stable Release. The original separate bootstrap was superseded by Decision 67. Keep routine tests limited to affected behavior, and verify the build and critical path for Releases. |
| 32 | Custom mode can be enabled. Editing a managed node in ordinary mode must work independently of that switch. Keep the direct cluster rule fixed and preserve supported custom edits through membership changes. |
| 33 | Removing a member tells the entire cluster to disconnect it. Leaving disconnects this machine from every member. Ignore temporary unreachability when deciding whether a link was revoked. |
| 34 | Same-project sync requires the current destination password and copies the source password with the applied configuration. Resolve conflicting node ports automatically and show the changes. Exclude mixed peers. SSH authentication is separate from panel sign-in. |
| 35 | **0.23 UI and usability reset (2026-12-22):** follow ClashGate's interaction and visual language closely, remove the visible node converter, treat custom server editing as an opt-in advanced feature, keep language in the header, fix iOS sing-box QR import, and replace the oversized inline rule export with compact remote ACL4SSR-style sing-box rule sets. |
| 36 | **0.24 official dashboard and fixed client template (2026-12-22):** use the official SagerNet sing-box-dashboard backed by sing-box's native runtime API instead of Zashboard or MetaCubeXD; keep client routing fixed to the ACL4SSR template; edit node credentials in place; and close the remaining ClashGate UI gaps. |
| 37 | **0.25 local rule sets and share-link outbounds (2026-12-22):** serve common binary `.srs` files from SingGate itself and leave scheduled upstream refresh for later; prefer protocol share links over sing-box JSON for copying/importing server outbounds; use `naive+https://` as the documented NaiveProxy community format; keep ShadowTLS out of the generic one-node importer until its required two-outbound chain is modelled explicitly. |
| 38 | **0.26 rule-set source boundary and editable node protocol fields (2026-12-22):** server-side routing may depend on maintained GitHub upstream `.srs` URLs; client routing must remain fully locally hosted by SingGate and must never depend on GitHub. Keep the embedded snapshots for the fixed client template. Restore per-node **Copy config**, expose protocol-specific editable credentials on Add and Edit, and ensure pending drafts cannot copy live configuration. |
| 39 | **0.27 optional Liquid Glass skin (2026-12-22):** add the official Liquid Glass design system as an optional third browser skin. Install its registry components through the shadcn CLI or copy the official files unchanged; interactive actions must use the real WebGL2 components. Do not imitate glass with CSS `backdrop-filter`, and do not rewrite or simplify the official engine or shader constants. Preserve **default** and **dark** unchanged. This supersedes only the no-glass clause of decision 11. |
| 40 | **0.28 remove Liquid Glass and rebuild server routing (2026-12-22):** the owner rejected Liquid Glass as visually poor and difficult to use. Remove the entire skin and its engine/dependencies rather than keeping an optional implementation. Use the compact ClashGate-style default/dark UI, and rebuild server routing as an ordered rule list plus an independent editing dialog. Preserve sing-box-native server routing and the fixed local ACL4SSR client template. This supersedes decision 39. |
| 41 | Use the manual Release SingGate workflow to build and publish an explicitly chosen version and source commit. Normal pushes stay source-only. Keep stable installer behavior and the three asset names unchanged. |
| 42 | **0.29 Glass correction (2026-12-22):** do not remove the Glass skin. Rebuild its visual and interaction design and label it **玻璃**. Certificate target editing belongs in a dialog opened on demand. Remove the misleading local-node copy section from Server outbounds and keep applied node link copying on the Nodes page. This supersedes decision 40's removal clause; the 0.28 routing rewrite remains. |
| 43 | Prioritize desktop. Use Apple-inspired Glass for navigation and controls, with quieter surfaces for dense content. Preserve light and dark themes. |
| 44 | Give HTTPS settings and guidance comparable widths and align their tops. Let the guidance card keep its own compact height when controls expand. Show address impact once and use 切换模式并更改证书 when replacement is required. Keep node creation simple with advanced options available on demand. |
| 45 | Use a playful animated sign-in background with an unobstructed form. Keep this guide current between releases as well as at each version bump. |
| 46 | The blue, pink, white, pink and blue ribbon and butterfly represent trans femininity and transformation. The original headphone cat, V relay and blue paper plane pay tribute to Clash, V2Ray and Shadowsocks. Keep the animation narrative and omit a separate pause button. |
| 47 | Blend the logo and sign-in form into the sky without visible tiles. Continuous musical notes come from the box. Contrast the dark cat shielding its eyes with the original pink rabbit spying through a telescope, a visual critique of state surveillance and violations of privacy. |
| 48 | The 0.32 login page is desktop only for now. Use an original illustrated landscape, blue cat, cute rabbit, wall and a simpler code-drawn musical box. Preserve the privacy contrast and continuous notes. Art direction and balloon details are flexible. This supersedes the specific colors and form treatment in decision 47. |
| 49 | Superseding the flight requirement in decision 46, remove the V and butterfly animations and balloon star. Use three equal blue, pink and white stripes on every tower flag. |
| 50 | Keep the login design settled. Polish pending changes and scrollbars on Glass and default themes. Server routing uses six English defaults and Dashboard switching. Replace the preset picker with remote SRS URLs backed by local files. |
| 51 | Both release channels consume consecutive numeric versions starting at 0.33. Retire the panel test suffix. Continue to distinguish stable and test by branch, prerelease status and the binary channel marker. |
| 52 | Replace the music box with a minimal code-drawn record that turns and emits notes. Keep the desktop illustration. Use clear refractive Glass across the panel with upper-right notifications. |
| 53 | Show MCP endpoint and key once on enable in a dialog with separate copy buttons. The user closes it manually. Keep the settings card compact. |
| 54 | Keep the record shape, lighten its colors and embed the interface font. Match the ClashGate settings grid with descriptions outside Glass and a disabled anonymous statistics placeholder. Drop the visible navigation heading. The old top-right notification position in decision 52 is superseded. |
| 55 | **Positioning & unified latest sing-box core (2026-12-24):** SingGate is a **security-first** sing-box proxy and VPN gateway panel (not a stripped-down "lightweight VPS / beginner" copy of ClashGate); remove copied lightweight/beginner positioning text. Both `main` and `test` channels use the latest sing-box release (including preview prereleases) — do not maintain two different sing-box core channels or add test-to-stable config-reset warnings/logic. Keep client `resolve.route_only: true` enabled only on the `test` release channel. |
| 56 | **Dual sing-box + Clash subscription & compatibility badges (2026-12-24):** Redesign the Home subscription card to support both `singbox.json` and ClashGate's single-file ACL4SSR `clash.yaml`, automatically filtering out Clash/Mihomo-unsupported nodes. Show `sing-box` and `Clash` tags right after the protocol label on inbound nodes and cluster nodes (with `Clash` highlighted red when unsupported), evaluate on create/edit/import, add a **Refresh nodes** button in the Inbound Nodes header that refreshes cluster nodes and re-checks Clash compatibility, and remove the unnecessary leading dot before status/protocol labels on the Nodes page. |
| 57 | **sing-box 1.14/1.15 capability expansion (2026-12-24):** Ship Batch 1 in v0.40 (Hysteria2 Gecko/BBR/Masquerade, native client TUN stack + optimistic DNS cache + test-only `route_only`, Official Client Remote Control, Cloudflare Origin CA 15-year cert mode, Custom JSON Schema download) and follow up with Batch 2 in v0.42 (MASQUE, HTTP/3 proxy, IKEv2/SSTP/WireGuard/OpenVPN servers, Cloudflared inbound, Tailscale Exit Node/SSH/DERP). Skip experimental Section 4 items (Tailcat, USB/IP, netns, L3 bridge, TLS spoof/disorder, Hysteria Realm). |
| 58 | **v0.41 Certificate UX, Outbound naming, and per-node traffic (2026-12-24):** Keep per-node traffic stats on local nodes by parsing sing-box's `metadata.type` (`<type>/<tag>`). Title the cert form **「切换模式域名」**, unify its button to **「校验切换信息」**, always open a review/confirmation dialog before validation and issuance, auto-resolve the server's public IP when address is blank in `IP 证书` mode, and keep the host-change node/subscription reset policy. On Server Outbounds, rename the left card to **「出站节点」**, remove the manual source name field (auto-name from node tags), and make remote subscription source name optional (auto-name from URL hostname). |
| 59 | **v0.41 MCP/RC keys & layout, coupled core upgrades, clean sub card, v0.42 batch (2026-12-24):** Keep Batch 2 sing-box 1.14/1.15 protocols & Tailscale as **v0.42** (not v0.41). Vertically center copy buttons in MCP and Remote Control credential modals and shorten both tokens to 16 hex chars (`TokenHex(8)`). Do NOT write Remote Control keys into `singbox.json` (verified unsupported by official sing-box clients, which store Remote Control servers in their app-local DB and reject unknown JSON keys). Remove the standalone Core Version card from Settings and standalone core update triggers so sing-box preview core always upgrades alongside the SingGate panel. Remove verbose client-import and Clash-filtered-node copy from the Home subscription link card. |
| 60 | **ClashGate-style same-version `test` → `main` release workflow (2026-12-24, supersedes decision 51):** Day-to-day development happens on `test` with a pure-numeric source version (`0.43`, etc.). Publish `test` builds as GitHub Pre-releases with tag `vX.YY-test` (or `vX.YY-test.1`, `vX.YY-test.2`, … for additional test builds of the same version) so **only test-channel panels detect and upgrade to them**. Once stable, sync `test` into `main` **unchanged with the exact same version number** and publish a stable Latest release with tag `vX.YY` so stable-channel panels upgrade to that same version. `scripts/package.sh` injects `version.Running=${SG_TAG#v}` alongside `version.ReleaseChannel`, keeping `version.Version` pure numeric across both channels for backup/cluster/UI parity. |
| 61 | **v0.45 UI/UX refinements, Liquid Glass procedural backdrop & Option 1 performance, and collaboration rule (2026-12-24):** (1) Place **Tailscale 组网** in the Cluster page right column beneath「本机名称」(50% width), not in Settings or at 100% width. (2) Never collapse「连接与协议参数」in the node modal—always display protocol fields directly. (3) Put「如何获取」buttons beside shortened inputs (Cloudflare Tunnel Token, Tailscale Auth Key) and open dedicated stacked `Modal` guides rather than inline expanding blocks. (4) Replace PNG wallpaper (`opal.png`) with a pure-code macOS 26/27-style procedural `<canvas>` backdrop; keep WebGL2 refraction on sidebar, nav lens, cards, modals, selects, switches, tabs, toasts, and `md`/`lg` buttons while rendering repeated `sm` buttons and `SgInput` as lightweight CSS translucent glass; keep Liquid Glass `.sg-top` non-sticky with `-webkit-backdrop-filter: none; backdrop-filter: none;` (prefix first so LightningCSS preserves both). (5) **Always reply and discuss/confirm design & changes with the owner before editing code.** |
| 62 | **Cancel SingGate ↔ ClashGate AnyTLS mesh relays; dual client+server cluster node imports; ClashGate maintenance mode (2026-12-24):** Do NOT build cross-product AnyTLS relay tunnels between SingGate and ClashGate (`SingGate ↔ SingGate` keeps AnyTLS mesh; `ClashGate ↔ ClashGate` keeps VLESS Enc mesh). Cross-product pairing remains panel-management-only (SSO open panel, remote upgrade, node inventory). In SingGate NodesPage, **「添加节点」/「移除节点」** adds/removes cluster member nodes (including ClashGate nodes) to **both** client subscriptions and live server `config.json` `outbounds` (selectable in Server Routing). ClashGate enters maintenance mode; primary feature development focuses on SingGate. |
| 63 | **v0.46 cluster node cache, login ToS modal, manual Cloudflare MASQUE outbound, and test-channel release rule (2026-12-25):** (1) Cache cluster member nodes on disk (`cluster-inventory.json`, `0600`) and do NOT auto-fetch on `NodesPage` mount when cache exists. (2) Show a Terms of Use & Prohibited Uses confirmation modal on every login submission (explicitly prohibiting use anywhere in the territory of the People's Republic of China —「在中华人民共和国全境使用。」); keep it in the login modal only (not in README). (3) Port ClashGate's Cloudflare MASQUE server outbound in pure Go (`masque-client` endpoint for sing-box 1.15.0) with **manual** registration only (no startup auto-register). (4) Because `selectTestRelease` only matches `Prerelease` tags, `v0.45` (stable on `main`) is invisible to `v0.45-test.7` panels; whenever releasing on `main` after `test` changes, also publish a matching `-test.N` or next-version `-test.1` prerelease on `test`. |
| 64 | **v0.46-test.2/.3 About page icons & default-theme UI/copy polish (2026-12-25):** (1) Add brand/open-source project icons only on AboutPage cards & GitHub pill (`clashgate.png`, `sing-box.svg`, Octocat SVG, `lucide-react` icons for `MiSans VF` / `sing-geosite` / `sing-box-dashboard`); keep section headings (`更新日志`, `友链`, `鸣谢`) icon-free. (2) Keep HomePage「服务器信息」at **50% width** (left column) with clean horizontal key-value rows. (3) Default ClusterPage to the **「添加已有面板」** (`existing`) tab. (4) Place the CertsPage mode-linked guide button directly beside **「证书方式」** (`IP 证书指引` / `端口模式指引` / `DNS 指引` / `Origin CA 指引` / `手动证书指引`) opening a centered `<Modal>` with 5-mode switcher tabs. (5) **Keep** the disabled **「匿名统计」** placeholder card in `SettingsPage.tsx` untouched. |
| 65 | **Personal-use scope and offline semantics (2026-12-26).** Keep imported nodes when a peer goes offline and allow local removal. Removing a member clears all imports associated with that member. Refresh the inventory infrequently in the background without showing timestamps. Keep UI improvements limited to loading and interaction feedback. Do not add charts, filters, bulk tools or new management screens for this pass. Push completed changes with this handoff to `test` by default. Stable promotion and stable releases require a separate request. |
| 66 | **Full functionality, simple interaction (全量简洁，全量不意味着复杂化).** Preserve the full feature set. Keep common tasks direct, group related options and reveal advanced controls when needed. Personal use informs the interface, not a reduced feature scope. Publish a GitHub Pre-release by default after pushing to `test` (supersedes Decision 41 for this branch). Only promote to `main` or publish stable when explicitly requested. |
| 67 | **One installer (supersedes Decision 31 on entry points).** Use `main/install.sh` for both README commands and cluster deployment. The source script resolves the stable release directly. Release archives pin their own tag, explicit `--version` selects a release and `--binary` skips panel downloads. Remove the old wrapper without a compatibility alias. |
| 68 | **Certificate recovery.** Keep HTTPS only. Never edit Nginx, run a separate ACME client, or silently switch IP certificates to DNS. Keep the README short and keep deployment feedback quiet unless installation fails. |
| 69 | Confirm SSH deployment, then add the panel to the local cluster automatically. Show the panel URL and initial admin password to the initiating session. Keep installation and pairing failures distinct. |

Answered by the planning conversation and accepted by the owner:

- Backend language Go was the assistant's recommendation, accepted (reasons: one binary with the React build embedded via `embed`, same ecosystem as sing-box, no Python version issues).
- Certificate source: "sing-box `certificate_provider` first" was chosen over "panel issues with certmagic itself".

Not decided yet (do not invent; ask the owner or copy ClashGate when the slice comes up):

- CLI / installer languages (ClashGate: zh / en / ru). Proposal: same as the panel (zh + en) until the owner says otherwise.
- Subscription formats beyond what the first iteration needs (proposal in section 3.6).

---

## 2. Verified sing-box facts (docs read on 2026-12-21)

Official docs: https://sing-box.sagernet.org/en/docs/ (the non-`/en/docs/` URLs render empty without JavaScript).

### 2.1 Certificates (ACME)

- `certificate_providers` is a **top-level array** (`type`: `acme`, `tailscale`, `cloudflare-origin-ca`; plus `tag`). Inbound TLS points at one with `tls.certificate_provider: "<tag>"`. The old `tls.acme` block is deprecated: do not use it. Docs: `configuration/shared/certificate-provider/`, `configuration/shared/tls/`.
- ACME provider fields: `domain` (required list), `data_directory`, `default_server_name`, `email`, `provider` (`letsencrypt` default, `zerossl`, or a custom directory URL, e.g. LE staging), `account_key`, `disable_http_challenge`, `disable_tls_alpn_challenge`, `alternative_http_port`, `alternative_tls_port`, `external_account`, `dns01_challenge`, `key_type` (`ed25519`, `p256`, `p384`, `rsa2048`, `rsa4096`), `profile`, `http_client`. Doc: `configuration/shared/certificate-provider/acme/`.
- **IP certificates are native:** with Let's Encrypt and an IP in `domain`, sing-box uses the `shortlived` profile automatically. This replaces ClashGate's acme.sh + ARI + 6-hour timer.
- `dns01_challenge` fields: `ttl`, `propagation_delay`, `propagation_timeout`, `resolvers`, `override_domain`, `provider`. Cloudflare: `{"provider": "cloudflare", "api_token": "...", "zone_token": "..."}` (`zone_token` optional). Also `alidns`, `acmedns`. When DNS-01 is set, the other challenges are disabled. Doc: `configuration/shared/dns01_challenge/`.
- Storage is certmagic's layout under `data_directory` (default `$XDG_DATA_HOME/certmagic`). Expected layout (certmagic convention, **verify on a real install**): `<data_directory>/certificates/<issuer-key>/<name>/<name>.crt|.key|.json`, where `<name>` is certmagic's "safe" key (lowercase; `*` -> `wildcard_`, `:` -> `-`, so IPv6 changes form). The panel should glob `certificates/*/<name>/<name>.crt` rather than hard-code the issuer directory (staging and production differ).
- ACME needs the `with_acme` build tag, which is **on by default** in official builds.

### 2.2 Reload behaviour (big difference from Mihomo)

- `SIGHUP` reloads by closing the whole Box and creating a new one: **every open connection is dropped**, and in-memory counters reset. There is no Mihomo-style in-place hot reload. Source: sing-box issue #4059 (V2Ray stats lost on every SIGHUP).
- Consequences: (1) ClashGate's draft -> 「应用配置」 model matters even more: batch changes, reload once. (2) Any traffic total must be persisted by the panel, not read from the core alone. (3) ClashGate's rule "hot reload, restart only for a new binary / new certificates" becomes "reload (SIGHUP) to apply; restart only if the reload fails". Since sing-box loads certificates from its provider, renewed certificates need no restart (verify).

### 2.3 Build tags (official release builds)

On by default: `with_quic` (Hysteria / TUIC / HTTP3), `with_utls`, `with_acme`, `with_clash_api`, `with_wireguard`, `with_dhcp`, `with_tailscale`, `with_naive_outbound`, `with_cloudflared`, `with_ikev2`, `with_sstp`. **Off:** `with_v2ray_api` (so no per-user stats service in official builds), `with_grpc`, `with_gvisor`, `with_embedded_tor`. Building sing-box 1.14 from source needs Go 1.26.0+; 1.15 needs Go 1.26.11+. Doc: `installation/build-from-source/`.

=> Traffic: use the Clash API (`experimental.clash_api`, `GET /connections` returns `uploadTotal` / `downloadTotal`) bound to `127.0.0.1` with a secret, and persist totals across reloads in the panel. Per-node traffic (ClashGate 1.60) needs per-connection inbound tags from `/connections`; verify before copying it.

### 2.4 Inbound schemas for the three protocols

Common: `type`, `tag`, Listen Fields (`listen`, `listen_port`, ...), `tls` (required for all three).

- **Hysteria2** (`configuration/inbound/hysteria2/`): `users[] {name, password}`, `up_mbps` / `down_mbps`, `obfs {type: salamander|gecko, password}`, `ignore_client_bandwidth`, `masquerade`, `bbr_profile`, QUIC fields, `realm` (NAT traversal; ignore).
- **TUIC** (`configuration/inbound/tuic/`): `users[] {name, uuid (required), password}`, `congestion_control` (`cubic` default, `new_reno`, `bbr`), `auth_timeout`, `zero_rtt_handshake` (keep **false**, replay risk), `heartbeat`.
- **AnyTLS** (`configuration/inbound/anytls/`): `users[] {name, password}`, `padding_scheme` (line array), `tls`.

### 2.5 Things to verify on a real machine before relying on them

1. Does an ACME provider obtain the certificate at startup even when no inbound uses it yet? (Matters for install order and for a server with zero nodes.)
2. Is issuance asynchronous (core starts, listeners up, cert arrives later) or does startup block / fail?
3. Exact storage path and file names under `data_directory`, for domains, IPv4, IPv6 and wildcards.
4. Port 80 for HTTP-01: the core runs as a non-root user, so the unit needs `CAP_NET_BIND_SERVICE`; nothing else may hold port 80.
5. `sing-box check -c` with a `certificate_providers` block: must not contact the CA.
6. Whether `certificate_providers` already exists in 1.13 (docs are for 1.14+). Until verified, require **1.14**.
7. Does `GET /connections` on the Clash API return a JSON snapshot (not only WebSocket)? Do its totals reset on SIGHUP?
8. Whether DNS needs an explicit `route.default_domain_resolver` on the server (1.12+ moved DNS to typed servers, e.g. `{"type": "local", "tag": "local"}`).
9. Whether Zashboard works against sing-box's Clash API (ClashGate's home page has a Zashboard card).
10. (0.03) `systemd-run --collect -p KillMode=process` started from the panel service really survives `systemctl restart singgate`, and `upgrade-status.json` ends as `done`.
11. (0.03) The musl / glibc core builds actually run on the target distros when the default build does not (fallback order in section 3.8).

---

## 3. Proposed architecture (to be built by copying, not redesigning)

### 3.1 Shape

```text
React panel (embedded in the binary)
        | JSON API over HTTPS (same certificate as the core)
singgate (one Go binary: panel server + CLI)
        | writes /etc/singgate/config.json, runs `sing-box check`, systemctl reload
sing-box core (separate process, systemd; a panel crash never stops the proxy)
```

- **Backend:** Go, preferably **standard library only** (ClashGate is stdlib-only Python; Go 1.24+ has `crypto/pbkdf2`). Go 1.22+ `http.ServeMux` patterns (`"POST /api/inbounds/{id}/delete"`) are enough for routing.
- **Frontend:** React + TypeScript + Vite + Tailwind CSS v4, built into `web/dist` and embedded with `//go:embed`. Suggested libraries: framer-motion (motion), lucide-react, a QR code library. Strict CSP like ClashGate: no inline scripts, no external CDN; fonts and icons bundled. Theme picked before first paint by a small external script (not inline, so CSP needs no hash).
- **CLI:** subcommands of the same binary (replaces ClashGate's Bash CLI + TSV i18n). `install.sh` stays Bash and only bootstraps (download binaries, units, call the binary).
- **State:** the panel owns a structured state file; `config.json` is a compiled output, never parsed back (ClashGate assembles YAML fragments and parses them back; do not copy that).
- **Concurrency:** one state mutex; never hold it during network I/O (ClashGate's `LOCK` deadlock lesson, section 6.5).

### 3.2 Runtime layout (proposal)

`/etc/singgate/`: `sing-box` (core binary), `bin/singgate` (+ symlink `/usr/local/bin/singgate`), `config.json` (compiled, root:sing-box 0640), `state.json` (settings + draft inbounds + live baseline, 0600), `panel.json` (username, PBKDF2 hash, subscription token, panel port, 0600), `sessions.json`, `traffic.json`, `acme/` (certmagic data, owned by the core user), `certs/` (manual `fullchain.pem` / `privkey.pem`), `install.sh` (copy for update / uninstall). Since 0.03 also: `update-check.json` (weekly check record), `upgrade-status.json` + `upgrade.log` (detached panel upgrade), `core-update-failed` (marker written by `singgate update` when the core could not be updated), `update.lock` (one update at a time), and during an update `sing-box.old` / `sing-box.new`, `bin/singgate.new`.

systemd: `singgate-core.service` (core, user `sing-box`, `ExecStartPre=sing-box check`, `ExecReload=kill -HUP`, `AmbientCapabilities=CAP_NET_ADMIN CAP_NET_BIND_SERVICE`) and `singgate.service` (panel, root). Avoid the name `sing-box.service`: distro packages use it.

### 3.3 Draft -> apply (copy of ClashGate `cg_pending.py`, simpler)

- `state.json` keeps `inbounds` (draft) and `live` (what the running core serves). Pending changes = diff of the two by node id (added / deleted / credentials changed). Discard = `inbounds := live`.
- Apply: compile draft -> write `config.json.new` -> `sing-box check -c` -> atomic rename -> open firewall ports -> `systemctl reload` -> wait for the expected ports -> on failure restore the old file and restart -> `live := inbounds`.
- **Subscriptions and copy buttons are generated from `live` only** (ClashGate 1.47 rule: draft credentials never leak).

### 3.4 Certificates

- Modes (`cert_mode`): `ip` (default in the installer menu), `port` (domain, HTTP-01 on 80), `dns` (Cloudflare token, wildcard allowed), `manual` (user files in `certs/`).
- `ip` / `port`: ACME provider with `disable_tls_alpn_challenge: true` (port 443 is not ours), firewall TCP 80 opened before issuance. `dns`: `dns01_challenge` cloudflare. Wildcard: put both `*.example.com` and `example.com` in `domain`. `key_type: p384` (ClashGate 1.57 uses EC-384). Tests and development: LE staging directory URL, never production re-issues.
- `manual`: inbound TLS uses `certificate_path` / `key_path`; no provider.
- Panel HTTPS: `tls.Config.GetCertificate` loads the newest matching file from `acme/certificates/*/<name>/` (or `certs/` in manual mode), cached and re-checked every ~30 s, so renewals apply without a panel restart.
- Risk to watch: renewal only happens while the core runs. Applies always pass `sing-box check` first; a later iteration may add a panel watchdog that renews with certmagic on the same storage if the core is down and the certificate is close to expiry (only if needed).

### 3.5 Mapping of the three protocols (ClashGate defaults copied)

| | Server (sing-box) | ClashGate default copied |
| --- | --- | --- |
| Hysteria2 | `users:[{name:"user", password}]`, `tls:{alpn:["h3"], certificate_provider}` | Password `token_urlsafe(18)`; **no obfs by default** (Salamander drops the HTTP/3 cover; owner rule); reset keeps the node's obfs choice and renews the obfs password |
| TUIC | `users:[{name, uuid, password}]`, `congestion_control:"bbr"`, `zero_rtt_handshake:false`, `alpn:["h3"]` | UUID v4 + password; cc choice `bbr` / `cubic` / `new_reno` (default `bbr`); client `udp-relay-mode: native`; labelled "TUIC" (no "v5") |
| AnyTLS | `users:[{name:"user", password}]`, `padding_scheme: [...]` | Random padding scheme per node (algorithm in section 6.7); client fingerprint random from `chrome, safari, firefox, ios`; reset renews password + padding |

Client side: `server` and `sni` = the panel domain or IP (wildcard: the base domain), `alpn: h3` for QUIC ones, `udp: true`. Never put `insecure` / `skip-cert-verify` in a client config (ClashGate rule). Port range for new nodes: random 20000-39999. Firewall specs: Hysteria2 / TUIC UDP, AnyTLS TCP.

### 3.6 Subscriptions (proposal)

`https://<host>:<panel-port>/sub/<token>/<file>` with `<file>` in:

- `clash.yaml`: Mihomo / Clash clients, built from ClashGate's `resources/client.yaml.tpl` (ACL4SSR rules, `@@PROXIES@@` / `@@PROXY_NAMES@@` placeholders). Keeps ClashGate users' clients working.
- `singbox.json`: sing-box clients (SFA / SFI / SFM), 1.12+ format (typed DNS servers, `action` route rules, remote `.srs` rule sets). New; verify on a real client.
- `links.txt` (optional): base64 of `hysteria2://`, `tuic://`, `anytls://` share links.

Wrong token -> 404. `profile-update-interval: 24` header like ClashGate.

### 3.7 API (proposal, JSON, mirrors ClashGate's routes)

Public: `GET /healthz`, `GET /sub/{token}/{file}`, `POST /api/login`, `GET /api/session`.
Signed in (cookie `HttpOnly; Secure; SameSite=Lax`, 14-day sliding TTL; every POST needs the session's CSRF token in a header): `GET /api/state`, `POST /api/logout`, `POST /api/inbounds`, `POST /api/inbounds/{id}/delete`, `POST /api/inbounds/{id}/reset`, `POST /api/apply`, `POST /api/discard`, `POST /api/password`, `POST /api/reset-sub`, later the certificate, settings, update, backup, cluster and MCP routes.
Since 0.03 (signed in): `POST /api/settings` (`{auto_update}`), `POST /api/check-update`, `POST /api/upgrade`, `GET /api/upgrade-status`, `POST /api/core/update`, `GET /api/core/task`. SPA route `/about`.
Errors as `{ok:false, code, params}`; the frontend translates `code` (cleaner than ClashGate's Chinese messages + `i18n_en.py` table, and the i18n parity check covers it). Mutations return the new state like ClashGate's `respond_mutation`.

### 3.8 Maintenance (v0.03, copy of ClashGate `cg_update.py` + `clashgate update`)

Code: `internal/update/update.go` (shared by CLI and panel), `internal/panel/updates.go`, `internal/cli/ops.go` (`cmdUpdate`, `cmdUpdateFinish`, `finishUpdate`), `web/src/pages/SettingsPage.tsx`, `web/src/pages/AboutPage.tsx`, the update flows in `web/src/App.tsx`.

- **Release lookup** (`update.FetchLatestRelease`): GitHub API `releases/latest`, tried twice, then the `github.com/<slug>/releases/latest` redirect (tag only; download URLs are built from file names). Panel releases come from `version.RepoSlug` (env `SINGGATE_REPO` overrides); the core from `SagerNet/sing-box`.
- **Core update** (`update.UpdateCore`): already the latest -> nothing to do. Otherwise try `sing-box-<v>-linux-<arch>.tar.gz`, then `-musl`, then `-glibc` (verified file names of the v1.14.10 release); a build that fails to download or whose `version` fails is skipped silently (ClashGate 1.39 / 1.43). The new binary must pass `sing-box check -c config.json`, then it is swapped in with `sing-box.old` as backup. Panel path (`Restart: true`): the check, swap and restart run while holding the panel's `stateMu` (downloads happen before taking it), the core is restarted (a new binary needs a restart, SIGHUP keeps the old one) and must stay `active`, otherwise the old binary is restored and restarted. Refuses a release older than `version.SingBoxMinVersion`.
- **Panel core update** is a background task like the certificate task: `POST /api/core/update` starts or attaches, the page polls `GET /api/core/task` (ClashGate `/api/update-core-status`).
- **Check for updates** (`POST /api/check-update`): latest SingGate release vs `version.Version`; only a strictly newer version counts. A newer one opens 「检测到新版本 … 是否立即升级？」.
- **Self-upgrade** (`POST /api/upgrade` -> `update.StartUpgradeJob`): writes `upgrade-status.json` `{state:"running"}` and runs `singgate update` through `systemd-run --collect -p KillMode=process` (else `setsid`), i.e. outside the panel's cgroup, because the update restarts the panel. The shell writes `{state:"done", rc, started_at, finished_at}` (numbers only; ClashGate learned that raw log text breaks the JSON). `GET /api/upgrade-status` adds `version` (running panel), `core_failed` (marker newer than `started_at`), `tail` (last log lines on failure), `stale` (running > 10 min). The page polls through the restart, treats a changed `version` as done, then reloads; a page opened mid-upgrade resumes tracking (`state.updates.upgrading`).
- **`singgate update`**: `update.lock` (stale after 30 min) -> core (`Restart: false`; a failure prints a warning, writes `core-update-failed` and the panel update goes on) -> SingGate binary (strictly newer release only, new binary must run `version`) -> **if the binary changed, the new binary runs `singgate update-finish [--core-updated]`**, so the config is compiled by the new version. **Keep `update-finish` and its flag stable**: every version calls it on the next one. `finishUpdate`: recompile the live config unless drafts are pending (ClashGate 1.35), `sing-box check` it, restart the core only for a new core binary (restore `sing-box.old` if it does not start), otherwise **reload only when `config.json` actually changed** (a sing-box reload drops every connection, section 2.2), restart the panel only when the panel binary changed.
- **Weekly check and auto update** (`StartUpdateWatcher`, ClashGate `start_weekly_update_check`): first run 2 min after start, then hourly; each component is checked when its record is older than 7 days. With 自动更新 on (`settings.auto_update` in `state.json`) and the last auto run older than 7 days: check both, mark the run first, then start the same detached upgrade if either has a newer version.
- **UI**: home status rail version card shows 「有新版本 vX」 badges, a core update button and 「检查更新」 (ClashGate 1.36 per-component shortcuts). Settings order copies ClashGate: password, 自动更新, 内核版本 (更新内核), skin, language (SingGate addition), 关于. About page (`/about`, opened from Settings): version, sing-box version, GitHub link (`version.RepoURL`), `CHANGELOG` (zh + en per entry, newest first, max 8, must start with the current version: `TestGuardAboutChangelog`), credit to sing-box.
- Not copied: update channels (formal / test), telemetry (decision 21), ClashGate's Snell migration and geodata download in `update`.

---

### 3.9 Server outbounds and conversion

Read ClashGate handoff, panel/cg_http.py, OutboundsPage.vue, ReadablePage.vue and useConverter.js as references, but use sing-box schemas and prefer share links over Mihomo YAML or raw JSON. In /outbounds add named batches by pasted share link/JSON or an HTTPS subscription URL. POST /api/outbounds accepts a name and either raw or url. POST /api/outbounds/{id}/refresh replaces a provider snapshot only after a successful fetch and parse. POST /api/outbounds/{id}/delete removes a batch. All three edit the draft. Apply validates and reloads, Discard restores the live snapshot. The default server route stays direct unless a policy is applied. Never publish server sources in client subscriptions. Private state stores URLs and credentials, so protect state.json and backups.

The compatibility converter still uses POST /api/convert with raw input, but it is hidden from navigation. Treat inputs and results as secrets. Every endpoint requires login and CSRF. Import accepts safe native objects, arrays, full outbounds envelopes, standard base64 lists and share links. The one-node importer covers HTTP/HTTPS, SOCKS/SOCKS5, VLESS, VMess, classic Shadowsocks, Trojan, Hysteria2, TUIC, AnyTLS, NaiveProxy and Snell. Naive exports use `naive+https://user:password@host:port` as a community convention, not an official standard; Snell uses SingGate's `snell://` form carrying version and mode. Imported nodes expose a generated link through the authenticated state and the UI can copy it. Applied local nodes also expose their normal share links from the Server outbounds page when that link is importable; ShadowTLS is omitted because it needs two linked outbounds. Selector, urltest, direct and block entries are skipped in JSON envelopes. Unsupported nodes or unsafe fields reject the batch. No YAML, MASQUE, automatic upstream rule-set refresh or advanced protocol options in this slice.

Limits are 512 KiB per input, 256 nodes per batch, 128 batches, 512 total nodes and 2 MiB serialized draft sources. Names and node tags must each be unique. HTTPS fetches use a 12 second deadline, three redirects, no environment proxy, verified TLS, and fresh DNS with public IP checks and literal dialing on every connection.

## 4. Iteration plan (copy order)

Each iteration copies a slice from ClashGate, ships, and updates this file. Version numbers are proposals (see section 1).

| Version | Slice | ClashGate source to read |
| --- | --- | --- |
| 0.01 | Skeleton: Go module, embedded React app, `install.sh` (cert modes ip / port / dns / manual, waits for the certificate, prints panel URL + password + subscription), units, CLI `status / info / sub / reset-sub / reset-password / restart / log / update / uninstall / help`; panel login (PBKDF2, rate limit, CSRF, sessions); home page status rail (core state + nodes online, traffic, versions), subscription card with QR; nodes page: add (Hysteria2 / TUIC / AnyTLS: name, port, optional TUIC cc), delete, reset credentials, copy link / config, QR; draft banner with 应用配置 / 丢弃草稿; certificate page read-only; settings: password, skin (default / dark), language; firewall open-only | `install.sh`, `scripts/cmd/clashgate.sh` (`do_install`, `verify`, `print_summary`), `scripts/lib/*.sh`, `panel/cg_http.py` (`do_login`, `session`, `do_add`, `do_delete`, `do_reset_inbound_password`, `do_action`, `do_discard_pending`, `build_client_state`, `do_sub`), `panel/cg_inbounds.py` (`build_inbound`, `rotate_inbound_credentials`), `panel/cg_config.py` (`pick_port`, `port_is_available`, `sync_ufw`, `hash_password`), `panel/cg_pending.py`, `web/src/App.vue`, `pages/InboundsPage.vue`, `composables/usePanel.js`, `useInbounds.js` |
| 0.02 | HTTPS certificate page actions (switch mode ip / port / dns / manual, change domain / IP, update Cloudflare token without re-issue, failure reasons) + CLI `cert [domain]` + 5 new inbound protocols (NaiveProxy, Snell v6, ShadowTLS v3 + SS `aes-256-gcm`, VMess + TLS + WS, Mixed) | `panel/cg_http_certs.py`, `scripts/certctl.sh`, `CertsPage.vue`, `useCerts.js`, ClashGate 1.37 / 1.47 / 1.58 notes |
| 0.03 | Settings and maintenance: check update / self-upgrade (one stable channel), core update, weekly auto update, about page with changelog (server info card already in 0.01) | `panel/cg_update.py`, `SettingsPage.vue`, `AboutPage.vue`, `useUpdates.js`, `useSettings.js` |
| 0.04 | Implemented — Server outbounds and external subscription sources, node converter page | `panel/cg_http.py` (`/proxies/*`, `/providers/*`, `/api/convert-readable`), `OutboundsPage.vue`, `ReadablePage.vue`, `useConverter.js` |
| 0.05 | Implemented — Server-side routing groups (sing-box `route.rules` + `rule_set`), client routing customisation | `panel/routing_mgr.py`, `resources/routing/`, `RoutingPage.vue`, `useRouting.js` |
| 0.06 | Implemented — Custom server mode (edit the full `config.json`), strict isolation from default mode | `cg_inbounds.parse_custom_config_state`, `apply_custom_config`, `disable_custom_config`, `AdvancedPage.vue`, `useCustomConfig.js`, ClashGate 1.47 / 1.50 |
| 0.07 | Implemented — Manual pairing of two panels, member health and local revocation | Administration only. Backup and restore postponed to a later version. |
| 0.08 | Implemented — manual member inventory refresh and normal login shortcut | ClashGate NodesPage.vue (display only) |
| 0.09 | Implemented — single-owner pairing defaults and private Linux installation kit | INSTALL.md |
| 0.10 | First public Linux packaging | INSTALL.md |
| 0.11 | Implemented — Multi-member manual cluster pairing (up to 32 peers), per-member health, read-only inventory, sharing toggles, and removal/leave | `panel/cg_cluster.py`, `ClusterPage.vue` |
| 0.12 | Implemented — Cluster SSO quick-open, remote member upgrade, member node share links and one-click import/removal into local `singbox.json` subscriptions | `panel/cg_cluster.py`, `cg_http_cluster.py`, `ClusterPage.vue`, `NodesPage.vue` |
| 0.13 | Implemented — Shared cluster inbound (`cluster-in` -> direct), `<host>|Cluster` exits, portable cluster config sync, and SSH TOFU one-click deploy | `panel/cg_cluster.py`, `cg_deploy.py`, `ClusterPage.vue` |
| 0.14 | Implemented — Home Zashboard card + `/clash-api/` proxy, MCP API Settings placeholder, and ClashGate-style README refresh | `panel/cg_http.py`, `InboundsPage.vue`, `README.md` |
| 0.15 | Implemented — Portable Backup & Restore (`GET /api/backup`, `POST /api/backup/restore`) and opt-in MCP JSON-RPC API (`POST /mcp`) with Settings UI | `panel/cg_backup.py`, `panel/cg_mcp.py`, `SettingsPage.vue` |
| 0.16 | VMess HTTPUpgrade and classic Shadowsocks | `internal/config/protocols.go` |
| 0.17 | Edit typed managed nodes, preserve credentials and pair installers with archives | `internal/config/protocols.go`, INSTALL.md |
| 0.18 | Enable guarded custom editing and refresh imported nodes | `internal/panel/custom.go`, `internal/panel/inventory.go` |
| 0.19 | Historical separate bridge experiment, retired | See 0.22 |
| 0.20 | Historical anchor discovery experiment, retired | See 0.22 |
| 0.21 | Native enrollment and direct AnyTLS exits plus quick-open | `internal/panel/cluster_link.go` |
| 0.22 | Membership rollback and removal, live configuration integrity, same-project sync and stable imports | `internal/panel/cluster_mesh.go`, `web/src/pages/ClusterPage.tsx` |
| 0.23 | ClashGate-aligned UI, compact ACL4SSR-style sing-box subscription, iOS import QR, Zashboard/outbounds/routing fixes, opt-in custom server | `internal/config/client_template.go`, `web/src`, `internal/panel/zashboard.go` |
| 0.24 | Official sing-box-dashboard over native runtime API, fixed ACL4SSR client template, direct credential editing, ClashGate-aligned UI | `internal/config/runtime_api.go`, `internal/panel/dashboard.go`, `web/src` |
| 0.25 | Certificate/cluster UI refinements, locally hosted server/client `.srs` rule sets, share-link-first server outbounds and NaiveProxy/Snell round trips | `internal/rulesets`, `internal/config/rule_sets.go`, `internal/config/share_links.go`, `web/src/pages/RoutingPage.tsx`, `web/src/pages/ExitsPage.tsx` |
| 0.26 | Protocol-specific node credential/options editor, Copy config, and separate GitHub-upstream server rule sets from locally hosted client rule sets | `internal/config/protocols.go`, `internal/config/rule_sets.go`, `internal/panel/handlers.go`, `web/src/components/AddNodeModal.tsx`, `web/src/pages/NodesPage.tsx` |
| 0.27 | Optional official Liquid Glass skin with real WebGL2 controls, theme persistence and fallback to the existing default/dark skins | `web/components.json`, `web/src/components/liquid-glass`, `web/src/components/AdaptiveControls.tsx`, `web/src/components/LiquidBackdrop.tsx`, `web/src/lib/theme-context.tsx` |
| 0.28 | Remove Liquid Glass, rebuild server routing, harden authenticated proxies and configuration/certificate/update transactions | `web/src/pages/RoutingPage.tsx`, `web/src/components/Modal.tsx`, `internal/panel/apply.go`, `internal/config/system.go`, `internal/cli/ops.go` |
| 0.29 | Rebuild the official Glass skin, repair the language portal, move certificate targets into a dialog, correct node-link placement and harden public-address fetching | `web/src/components/AdaptiveControls.tsx`, `web/src/components/Modal.tsx`, `web/src/App.tsx`, `web/src/pages/CertsPage.tsx`, `internal/config/public_ip.go` |
| 0.30 | Refine Glass, simplify node sharing and HTTPS target editing, preserve the default route when adding rules | `web/src/pages/RoutingPage.tsx`, `web/src/pages/CertsPage.tsx`, `web/src/pages/NodesPage.tsx`, `web/src/index.css` |
| 0.31 | Paired channels, compact backup card, separate certificate replacement and address changes | `internal/update/channel.go`, `web/src/pages/SettingsPage.tsx`, `internal/panel/certs.go` |
| 0.32 | Desktop sign-in scene and music box, refined Glass navigation, certificates and node forms | `web/src/App.tsx`, `web/src/components/LoginSky.tsx`, `web/src/components/Valley.tsx`, `web/public/brand/singgate.svg` |
| 0.33 | Compact server rules, external SRS imports, Glass pending details and shared version sequence | `internal/config/server_template.go`, `internal/panel/external_rules.go`, `web/src/pages/RoutingPage.tsx`, `.github/workflows/release.yml` |
| 0.34 | Record mark, desktop Liquid Glass, one-time MCP details dialog and full-width server routing rules | `web/src/components/RecordMark.tsx`, `web/src/components/GlassPanel.tsx`, `web/src/pages/SettingsPage.tsx`, `internal/panel/mcp.go` |
| 0.35 | Local MiSans, new Glass wallpaper, brighter record, settings layout, notification placement and scrollbar fixes | `web/src/pages/SettingsPage.tsx`, `web/src/components/LiquidBackdrop.tsx`, `web/src/index.css` |
| 0.36 | Package the latest test branch routing, certificate, MCP, backup and outbound fixes | 5b8da44, 57ba753 |
| 0.37 | Restore desktop notification alignment and first-row spacing | 40bb9ce |
| 0.38 | Redesign record logo palette, polish default theme UI, and harden proxy/firewall/installer/frontend stability & compatibility | ca70244 |
| 0.39 | Promote the latest verified test source to the stable release channel | 08edf188 |
| 0.40 | Unified latest sing-box preview core on main & test, dual sing-box/Clash ACL4SSR subscription, compatibility badges + Refresh Nodes, Hysteria2 Gecko/BBR/Masquerade, Cloudflare Origin CA, Official Client Remote Control, native TUN/optimistic DNS/`route_only`, and Custom JSON Schema | `internal/config/clash.go`, `internal/panel/dashboard.go`, `internal/panel/certs.go`, `internal/update/channel.go`, `web/src/pages/HomePage.tsx`, `NodesPage.tsx`, `SettingsPage.tsx`, `CertsPage.tsx`, `CustomPage.tsx` |
| 0.41 | Published v0.41 test prerelease metadata build based on v0.40 source | 1179426 |
| 0.42 | Batch 2 sing-box 1.14/1.15 protocols (`masque`, `http` H2/H3 + CONNECT-UDP, `ikev2`, `sstp`, `wireguard`, `openvpn`, `cloudflared`) & Tailscale (`Exit Node` / `SSH` / self-hosted `DERP`), plus sing-box per-node traffic fix, refined Certs switching, Outbounds naming, 16-char MCP/RC keys + centered copy buttons, coupled core upgrades, and trimmed subscription card copy | `internal/config/v042_crypto.go`, `protocols.go`, `compiler.go`, `clash.go`, `internal/panel/tailscale.go`, `web/src/components/AddNodeModal.tsx`, `web/src/pages/SettingsPage.tsx`, `CertsPage.tsx`, `ExitsPage.tsx`, `HomePage.tsx` |
| 0.44 | ClashGate-style same-version `test` (`vX.YY-test` / `vX.YY-test.N`) → `main` (`vX.YY`) release workflow, default-expanded node connection & protocol parameters, and inline Cloudflare Tunnel Token acquisition guide button (`0.43` skipped) | `internal/update/channel.go`, `update.go`, `scripts/package.sh`, `.github/workflows/release.yml`, `web/src/components/AddNodeModal.tsx`, `AboutPage.tsx` |
| 0.45 | Move Tailscale card to Cluster right column, remove collapse on node options, add side-by-side input + modal guides for Tunnel Token & Tailscale Auth Key, fix last-row node alignment, replace `opal.png` with procedural macOS 26/27 `<canvas>` backdrop, Option 1 Liquid Glass perf, and fix topbar `backdrop-filter: none` | `web/src/pages/ClusterPage.tsx`, `SettingsPage.tsx`, `NodesPage.tsx`, `web/src/components/AddNodeModal.tsx`, `LiquidBackdrop.tsx`, `AdaptiveControls.tsx`, `web/src/index.css` |
| 0.46 | Native ACME port selection, recovery and a unified installer. Cluster member nodes local disk cache (`cluster-inventory.json`), login-page Terms of Use modal, manual pure-Go Cloudflare MASQUE outbound (`masque-client`), AboutPage brand/project icons, half-width Server Info card, Certs guide modal, Cluster default Existing tab, and full-site UI/copy/toast polish, node JSON export, transactional imports and member cleanup, offline node removal, low-frequency inventory refresh and responsive default theme (source after `v0.46-test.4`) | `internal/panel/inventory.go`, `masque.go`, `web/public/brand/`, `web/src/pages/AboutPage.tsx`, `HomePage.tsx`, `ExitsPage.tsx`, `RoutingPage.tsx`, `ClusterPage.tsx`, `CertsPage.tsx`, `CustomPage.tsx`, `SettingsPage.tsx`, `web/src/index.css` |
| 0.47-test.6 | Recover certificate task status and warn before clustered host changes | Test only |
| 0.48 | Verify and sync panel address changes while keeping nodes, subscriptions and cluster trust. Both channels. |
| 0.48-test.2 | Manual certificate host discovery, upload and read-only external synchronization. Test only. |
| 0.48-test.3 | Suppress duplicate update dialogs and show the complete HTTPS address including port when switching certificates. |
| 0.48-test.4 | Show the panel port in certificate address choices and wildcard previews. |
| 0.47-test.5 | Managed ACME scheduling, manual renewal and failure guidance | Test only |
| 0.47-test.4 | Native relay cleanup on leave and Check, including missed notifications | Test only |
| 0.47-test.3 | Shared desktop dialog layout, waiting feedback and unsaved navigation prompts | Test only |
| 0.47-test.2 | Branded cluster dialogs, operation feedback and SSH status recovery | Test only |
| 0.47 | SSH deployment confirmation and credentials, automatic cluster membership, online/offline summaries and MCP updates | v0.47-test.1 and v0.47 published |
| later | Deferred items only (Section 4 experimental features; ru/fa RTL and telemetry indefinitely deferred per decision 26) | — |

Version history (fill in as versions ship):

| Version | Highlights |
| --- | --- |
| 0.45 (`v0.45-test.4` on `test`) | Moved Tailscale networking (Exit Node / Tailscale SSH / subnet routes / self-hosted DERP) into the Cluster page right column beneath「本机名称」(50% width); removed collapse toggling on「连接与协议参数」in Add/Edit Node modal; unified shortened inputs + right-side「如何获取」buttons opening stacked `Modal` guides for Cloudflare Tunnel Token and Tailscale Auth Key; removed `last:pb-0` on Nodes page rows; replaced 1.39 MB `opal.png` with a pure-code macOS 26/27 procedural `<canvas>` wallpaper, applied Option 1 Liquid Glass performance optimization (CSS translucent glass for repeated `sm` buttons & `SgInput`, WebGL2 kept on hero surfaces), and fixed the faint Liquid Glass topbar rectangle (`position: static` + `-webkit-backdrop-filter: none; backdrop-filter: none;`). |
| 0.44 (main & test source) | Unified `main` and `test` onto ClashGate-style same-version releases (`vX.YY-test` / `vX.YY-test.N` prereleases on `test` visible only to test channel, promoted unchanged to `main` as `vX.YY` Latest; `0.43` skipped); expanded「连接与协议参数」by default in Add/Edit Node modal; added a「如何获取 Token？」toggle button with step-by-step Cloudflare Zero Trust instructions beside Cloudflare Tunnel Token. |
| 0.42 (main & test source) | Added 7 sing-box 1.14/1.15 server protocols (MASQUE HTTP/3 VPN, HTTPS proxy H2/H3 + CONNECT-UDP, IKEv2 single-port NAT-T, SSTP, WireGuard server with auto X25519 keys + PSK, OpenVPN server TLS mode with auto pinned P-256 cert, Cloudflared portless tunnel inbound) with client `endpoints` splitting in `singbox.json` and Clash support for `http`/`wireguard`; added Tailscale networking (`POST /api/tailscale`, Exit Node, Tailscale SSH, subnet routes, and self-hosted DERP/STUN service) in Settings; carried all `b02779a` fixes (per-node traffic `metadata.type` parsing + 2s poll, Certs `切换模式域名` / `校验切换信息` universal confirm + auto public IP, Server Outbounds `出站节点` + auto/optional names, 16-char MCP/RC keys with centered copy buttons, coupled panel/core upgrades, and trimmed Home subscription card copy). |
| 0.41 (test prerelease) | Published GitHub Pre-release `v0.41` (`1179426`) metadata build from v0.40 source. |
| 0.40 (main & test source) | Unified both `main` and `test` onto the newest sing-box preview core; updated positioning to security-first gateway; added single-file ACL4SSR Clash subscription (`/sub/{token}/clash.yaml`) with auto-filtering and redesigned Home subscription switcher; added `sing-box`/`Clash` badges on local and cluster nodes, Refresh Nodes action (`POST /api/inbounds/refresh`), and removed redundant leading dots on Nodes page; added Hysteria2 Gecko/BBR/Masquerade, native client TUN stack + optimistic DNS + test-only `route_only`, Official Client Remote Control (`/singbox-api` Bearer key), Cloudflare Origin CA 15-year cert mode, and Custom JSON Schema download (`GET /api/custom/schema`). |
| 0.39 (stable source) | Promote v0.38 changes to main and synchronize release metadata on both branches. |
| 0.38 (test source) | Redesigned obsidian-indigo & cobalt vinyl logo (`?record3`), polished default theme layout/controls/topbar alignment/full-width server info strip, and hardened API proxy streams, firewall checks, installer fallbacks, fetch timeouts and touch drag reordering. |
| 0.37 (test source) | Includes right-aligned notifications below the toolbar and consistent first-row card spacing. |
| 0.36 (test source) | Release preparation for the latest pushed fixes; see section 0. |
| 0.35 (test source) | MiSans and original wallpaper bundled locally, brighter record palette, five settings rows, top-center notifications and corrected scroll bounds. Anonymous statistics remains disabled. |
| 0.34 | Rotating record and notes, clear Glass controls and cards, upper-right notifications, MCP details on enable and reset, priority-ordered server rules. |
| 0.33 | Six server groups, imported local SRS files, Dashboard switching, Glass pending details and numeric channel builds. |
| 0.32 | Illustrated desktop login and new music box logo, refined Glass navigation, certificate guidance and node editing. |
| 0.31 | Switch both components between stable and test builds, streamline backups and separate certificate changes from server address changes. |
| 0.30 | Refined Glass and mobile navigation, added routing search, primary selection, prefix checks and conflict warnings, preserved unmatched traffic routing, simplified node sharing and inlined certificate target editing. |
| 0.29 | Restored and redesigned **玻璃** with unchanged official WebGL2 controls and readable content panels; fixed language-menu clipping, certificate target dialogs and misleading outbound link placement; strengthened subscription/peer IP validation. |
| 0.28 | Removed Liquid Glass and WebGL dependencies, rebuilt server routing around a list/editor workflow with unsaved-change protection, tightened dashboard/custom/subscription access, and fixed apply, certificate, listener and update failure handling. |
| 0.27 | Added the optional official Liquid Glass skin with verbatim WebGL2 controls, a colorful layered backdrop, persisted theme selection, official dialogs/toasts/menus, and unchanged default/dark fallbacks. |
| 0.26 | Restored per-node Copy config, added protocol-specific plaintext credential and protocol option editing for Add/Edit with independent preserve/update/regenerate semantics, moved server routing presets to their maintained GitHub upstreams, and kept the fixed client subscription entirely on SingGate-local `.srs` URLs. |
| 0.25 | Consolidated certificate target changes into the mode card, added the Cluster local-name card, embedded and locally served common `.srs` sets, rebuilt server routing around selectable rule sets, and made server outbounds share-link first with export/import round trips for NaiveProxy and Snell. |
| 0.24 | Replaced Zashboard with the official sing-box-dashboard through sing-box 1.14's native API service and same-origin authenticated proxy; fixed subscriptions to the ACL4SSR template; made credentials directly editable; aligned the remaining UI cards and dialogs with ClashGate. |
| 0.23 | Re-aligned the React panel with ClashGate, fixed iOS sing-box QR import, Zashboard and outbounds, removed node conversion from navigation, made custom server mode opt-in, and replaced the 424 KiB inline rule export with a ~19 KiB remote `.srs` ACL4SSR-style subscription. |
| 0.22 | Both projects use the original enrollment UI. Removed residual bridge code. Added verified password sync for SingGate, automatic port adjustment, membership-aware custom mode, rollback and refreshed imports. |
| 0.21 | Restored native enrollment. Follow-up commits reinstated the latest stable one-line README installer. |
| 0.20 | Historical anchor discovery. Removed in 0.22. |
| 0.19 | Historical keyed bridge. Removed in 0.22. |
| 0.18 | Reopened the custom editor and added import refresh. |
| 0.17 | Managed node editing and version-matched installer. |
| 0.16 | Replaced `vmess-ws` with `vmess-httpupgrade` (VMess + TLS + HTTPUpgrade for CDN) and added classic `shadowsocks` (`aes-256-gcm`, TCP + UDP, `ss://` share URI). |
| 0.15 | Enabled portable Backup & Restore (`GET /api/backup`, `POST /api/backup/restore`) and opt-in MCP JSON-RPC 2.0 API (`POST /mcp`, Bearer token toggle & rotation) in Settings. |
| 0.14 | Home Zashboard runtime dashboard card (via `/clash-api/` reverse proxy to sing-box Clash API), MCP API under-construction placeholder in Settings, and ClashGate-style `README.md` / `README.en.md` refresh. |
| 0.13 | Shared cluster inbound (`cluster-in` AnyTLS routed direct, no multi-hop loops), `<host>|Cluster` server routing exits, portable cluster config sync (`sync-config`), and SSH TOFU one-click remote VPS deployment (`/api/cluster/deploy`). |
| 0.12 | Cluster SSO quick-open (`/cluster-login`, session revoked on member removal/leave), remote member upgrade, and member node share links + one-click import/removal in local `singbox.json` client subscriptions (auto-pruned on member leave). |
| 0.11 | Multi-member manual cluster pairing (up to 32 peers), per-member health checks, read-only inventory snapshots, directional sharing toggles, per-member removal/leave, and backward compatibility with legacy single-peer `cluster.json`. |
| 0.10 | First public release: Linux amd64/arm64 archives with the panel, installer and systemd units, plus SHA256SUMS. |
| 0.09 | New pairs share node summaries. Local panel archives include installer and unit copies. |
| 0.08 | One-way inventory scope, live node summaries and a credential-free login link. |
| 0.07 | Two-panel manual pairing, version and health check, local revocation and best-effort unlink. Inactive backup groundwork. Custom mode restore-only. |
| 0.06 | Isolated custom server JSON with masked managed fields, explicit confirmation, core check, rollback and byte-exact default restoration. |
| 0.05 | Ordered routing groups, native selectors, inline rule sets and fallback for server and subscription drafts. Client-only Apply skips core reload. |
| 0.04 | SingGate rename across packaging and runtime, server outbound drafts, manual HTTPS subscription refresh and node conversion (section 3.9). |
| 0.03 | Settings and maintenance (2026-12-21), see section 3.8: shared `internal/update` package (GitHub API + redirect fallback, core build fallbacks default / musl / glibc, `sing-box check` with the new binary, swap with `.old` backup and rollback on a failed restart, self-update, `update-check.json`, detached upgrade job, `update.lock`); panel routes `POST /api/settings`, `/api/check-update`, `/api/upgrade`, `GET /api/upgrade-status`, `POST /api/core/update`, `GET /api/core/task`; weekly version check + optional auto update; `singgate update` rewritten on the shared package with `update-finish` (new binary finishes the update, reload only when the config changed); home rail update badges and shortcuts; Settings reordered (password, auto update, core version, skin, language, about); new About page; 19 new API codes (zh / en). **Not compiled by its author: build and test before release (section 0).** |
| 0.02 | Protocol expansion & HTTPS certificate management (2026-12-21): added 5 inbound protocols — **NaiveProxy** (local cert, TCP H2 + UDP H3, `bbr`), **Snell v6** (sing-box 1.14 native inbound & outbound, `version: 6`, `mode: "default"`), **ShadowTLS v3** (outer TLS handshake camouflage with SNI pool + automatic loopback `127.0.0.1` Shadowsocks `aes-256-gcm` detour and 2-outbound client chain), **VMess + TLS + WS** (CDN-capable with optional WS Host/Path, `alterId: 0`), and **Mixed** (HTTP/SOCKS5 with random auth) — while skipping VLESS Reality & Trojan per owner decision; upgraded Certificates page with live mode switching (`ip`/`port`/`dns`/`manual`), Cloudflare API Token update without re-issuing a certificate (`POST /api/cert/token` with Cloudflare Zones API verification), domain/IP change (`POST /api/cert/domain`) with pre-issuance check, full rollback on failure, and post-success node/sub regeneration, background task polling (`GET /api/cert/task`) resilient to page refresh, and `cert-failed.json` failure notice (omitted in manual mode); added CLI `singgate cert [domain]` and interactive menu item; refreshed `CertReloader.Invalidate()` for instant TLS reload after cert switch; bumped version to `0.02`. |
| 0.01 | Initial release (2026-12-21): stdlib-only Go single binary with embedded React + TypeScript + Tailwind v4 panel (default light & dark skins, zh/en with i18n parity checks); `install.sh` (IP / port / Cloudflare DNS / manual cert modes, waits for real cert issuance before showing panel URL, creates 1 default Hysteria2 node); systemd units (`singgate-core.service`, `singgate.service`); CLI (`status / info / sub / reset-sub / reset-password / restart / log / update / lang / uninstall / help` + interactive menu); PBKDF2-SHA256 login, IPv4 & IPv6 `/64` rate limit, 14-day sliding sessions, CSRF, strict CSP; home status rail (core status, persistent traffic across SIGHUP, versions), `singbox.json` subscription + QR, host info card; nodes page (Hysteria2 / TUIC / AnyTLS add, reset credentials, delete, copy share link / outbound JSON / QR, header state counts & flowing protocol tag borders); draft -> apply / discard with strict live subscription isolation; read-only HTTPS certificate page; settings (password, skin, language); open-only firewall; CI & Linux amd64/arm64 release workflows. |
| — | Planning only (2026-12-21) |

---

## 5. Rules carried over from ClashGate

Apply these to SingGate unless section 1 says otherwise:

- Beginners first: make choices for users; no extra options, subcommands, explanatory asides or scope. Keep user-facing output and docs short.
- The installer sets up every dependency up front; updates fix existing installs automatically.
- Development language (code comments, commit messages, dev docs) English; user-facing source strings Chinese, translated with CI parity checks.
- Never issue a temporary / self-signed certificate; if a certificate cannot be had, stop and say why.
- Never put `skip-cert-verify` / `insecure` in client configs. No CDN mode. No 0-RTT defaults.
- Firewall: only ever open ports (ufw / firewalld), never close them, not on delete, not on uninstall.
- Secrets (panel password, Cloudflare token, SSH passwords) never on command lines; mask them in logs and errors.
- Bracket IPv6 literals in every URL / Host header.
- Shell scripts, systemd units and tables LF-only (`.gitattributes`); the Windows checkout introduces CRLF otherwise.
- Lists show states as header counts, not a pill per row (1.56); busy buttons show a spinner; buttons use shared classes.
- The repository is public: no private addresses, domains, passwords or internal tooling.
- Tests never re-issue certificates against Let's Encrypt production (use staging).
- Keep quality gates: equivalents of ClashGate's `check_guard.py`, `check_i18n.py`, `check_shell_i18n.py`.

---

## 6. ClashGate copy guide

Everything below describes ClashGate 1.65 so SingGate can copy it. Paths are relative to `D:\Cloud\Git\ClashGate`.

### 6.1 What ClashGate is

One-click Mihomo proxy server + HTTPS web panel for beginners on common Linux VPS (Ubuntu, Debian, Rocky, Alma, Fedora, CentOS; systemd). Single machine out of the box; several VPS can form a fully meshed cluster. MIT license. Install: `curl -fsSL https://raw.githubusercontent.com/ClashGate/ClashGate/main/install.sh | bash`.

Stack: Python 3.9+ standard library only (panel runs from `/etc/clashgate/panel/`, serves HTTPS itself, PBKDF2 passwords, CSRF, 14-day sliding sessions); Vue 3 + Vite + Tailwind v4 frontend with committed `panel/dist/`; Bash install / ops scripts with zh / en / ru. No Caddy or reverse proxy.

### 6.2 Repository map

```text
install.sh / uninstall.sh      one-click entry (downloads the branch tarball, hands off to scripts/cmd/clashgate.sh)
resources/server.yaml.tpl      server config template (placeholder assembly)
resources/client.yaml.tpl      client subscription template (ACL4SSR rules)  <- reusable for SingGate's clash.yaml
resources/routing/             default routing groups (节点选择 / 漏网之鱼)
scripts/certctl.sh             issue / renew / deploy certificates (wraps acme.sh 3.1.8)
scripts/cmd/clashgate.sh       CLI and the install / update / uninstall flow
scripts/init/                  mihomo.service, clashgate.service, clashgate-cert.service/.timer
scripts/lib/                   common (versions, paths, env), core (deps, core download, geodata, render, systemd, firewall), cert, acme, panel, i18n (+ .tsv)
panel/panel.py                 entry, constants, binds module symbols; subcommands serve / hash-password / cluster-leave
panel/cg_http.py               HTTPS server, routing, login / session / CSRF, SPA render, core actions
panel/cg_http_certs.py         certificate + backup routes (mixin)
panel/cg_http_cluster.py       cluster UI routes + peer-to-peer API (mixin)
panel/cg_config.py             config assembly, ports, firewall, validate / reload core, subscription, sessions, settings
panel/cg_inbounds.py           protocol builders, credential rotation, custom config parser
panel/cg_pending.py            draft baseline + pending-reload log
panel/cg_cluster.py            cluster protocol, shared cluster inbound, SSO tokens, background watch
panel/cg_deploy.py             SSH one-click deploy, Cloudflare DNS, cluster config sync bundle
panel/cg_backup.py             backup export / atomic restore (.tar.gz, no certs, no cluster identity)
panel/cg_mcp.py                MCP JSON-RPC API (POST /mcp, Bearer token, off by default)
panel/cg_update.py             traffic stats, core update, self-upgrade, channel checks
panel/routing_mgr.py           server routing groups / rule providers
panel/cg_cert.py, cg_yaml.py, cg_masque.py, cg_qr.py, i18n_en.py
panel/web/src/                 App.vue (login, frame, status rail, dialogs), pages/ (10 pages), composables/ (use*.js per domain), locales/ (ru, fa; en in i18n.js), theme*.css, theme.js
tests/                         test_panel.py, test_seed_load.py, test_certctl.py, cluster_e2e.py, check_guard.py, check_i18n.py, check_shell_i18n.py, api_surface.txt, golden/
handoff/README.md              ClashGate's own handoff guide (read it)
```

Pages: 首页 / 节点 (inbounds), 集群节点 (NodesPage: other members' nodes), 出站 (outbounds), 分流 (routing), 集群 (cluster), 节点转换 (readable / converter), 证书 (certs), 自定义服务端 (advanced), 设置 (settings), 关于 (about).

### 6.3 Features (what "copy ClashGate" means)

1. **Home / status:** fixed 3-column status rail (running state + online nodes, total traffic + live speed, core / panel versions with update shortcuts); subscription link + QR; panel controls; Zashboard card; trimmed server info card (IPv4 / IPv6 rows only when present, uptime); when drafts exist, a banner with the change list and 应用配置 / 丢弃草稿.
2. **Inbound nodes:** add via modal form, reset password / keys, delete, copy one node's config, per-node traffic; header counts per state; a node's state is its protocol tag's flowing border (green live, amber pending, rose down). Read-only list of cluster members' nodes with copy / import into this server's client subscription.
3. **Outbounds and routing:** custom server outbounds and external subscription sources (incl. Cloudflare MASQUE); visual server routing groups (order, edit, rule sets); client routing customisation; multi-format node converter.
4. **Custom server mode:** edit the full server config; locks the default-mode routing page; turning it off restores the default mode exactly.
5. **Cluster:** SSH deploy a new VPS and auto-join, or add an existing panel; members link over an encrypted mesh and appear as `<name>|Cluster` outbounds; SSO quick-open of a member's panel; remote member upgrade; leave / remove; config sync to chosen members.
6. **HTTPS certificates:** port mode, Cloudflare DNS, manual, Let's Encrypt IP certificate; switch between them on the page.
7. **Ops:** MCP API; backup / restore; panel + core update check and self-upgrade (formal / test channels, optional weekly auto update); anonymous telemetry (opt-out).

### 6.4 Install flow (`scripts/cmd/clashgate.sh do_install`)

Language pick -> OS check -> interactive setup (mode, then certificate method: 1 port, 2 DNS API, 3 IP certificate; manual is its own mode; domain / token prompts with format checks; wildcard only for DNS / manual) -> existing install check (offers uninstall + reinstall) -> deps -> detect public IP (prefers IPv4, falls back to IPv6) -> certificate preflight + DNS check (stop before installing anything if the domain does not point here) -> save env -> install core, user, files -> **certificate first** (manual: wait for files; else acme.sh issue; failure stops the install with the reason, before any state exists, so rerunning is a clean install) -> generate nodes -> geodata -> render server / client configs, services -> panel -> open firewall -> `verify` (core active, every node port listening, panel answers HTTPS `/healthz`, subscription returns a config, wrong token gives 404) -> summary (ports to open in the cloud firewall, subscription URL, panel URL, user `admin`, password shown once, warnings).

`clashgate update`: lock, deps, core update (skip download if latest; on failure continue and report), self update, validate, reload (restart only for a new core binary), restart the panel. Keeps the live config while panel drafts are pending.

CLI (1.65): `status`, `info`, `log`, `restart`, `sub`, `reset-sub` (old link dies immediately), `reset-password` (random), `cert [domain]` (new certificate first, nothing changes on failure; then like a reinstall of nodes / token; refuses with pending drafts or custom mode), `update`, `lang zh|en|ru`, `install`, `uninstall` (leave cluster first; never touch firewall), `help`; no argument = menu. Removed and not to be re-added: `passwd`, `reset-secret`, split `update core` / `update self`. Hidden dev flags: `--domain`, `--cert-mode port|dns|manual|ip`, `--cf-token`, `--panel-port`, `--controller-port`, `--staging`, `--production`, `--tls-internal`.

### 6.5 Core mechanisms and pitfalls (must be copied as behaviour)

1. **Lock deadlocks:** `LOCK` is non-reentrant. Never hold it during remote HTTP / SSH; never call another `LOCK`-taking helper inside it. Long cluster jobs use `_CLUSTER_OP_LOCK`; sessions / in-memory config use `_SESSION_LOCK`.
2. **Draft -> check -> atomic write -> reload:** edits are drafts with a pre-draft baseline; 应用配置 assembles, validates with the core, writes atomically (temp file + `os.replace`, keeps the core group), reloads, and rolls back on any failure. A pending new subscription token / API secret becomes real only after a successful apply.
3. **Draft isolation:** subscriptions come from the baseline, so unapplied nodes or rotated passwords never reach clients; pending nodes have no copyable config.
4. **Ports:** checking the config is not enough; probe with a real `bind()` for the protocol's TCP / UDP; avoid 80, 443, panel port, controller port, cluster ports. A port held by the running core for a node deleted in the draft is fine (freed on apply). New ports random in 20000-39999. Open ufw / firewalld to match.
5. **Default vs custom mode never mix** (1.47); custom mode keeps the default state aside and restores it exactly.
6. **Cluster state belongs to the machine:** `cluster.json` and cluster entries are generated and injected at assembly; user edits or config overwrites never drop them; backups and config sync never carry certs, IP / domain, panel port, node name, `cluster.json` or imported member nodes. Synced inbounds get the target's `server` / `sni` / cert paths; routing references to self or unknown members are stripped; the password hash is overwritten only after a fully successful apply, then other sessions are revoked; any failure rolls back everything.
7. **Cluster peer lifecycle:** SSO sessions of a departed member die at once; imported member nodes are pruned when the member leaves or deletes the node, never when it is just offline; refresh health / version caches after upgrades.
8. **IPv6 and IP certificates:** bracket IPv6 everywhere; IP certificates only via HTTP-01 on port 80 (no DNS-01), short-lived, timer-renewed; restoring an old backup that contains certs skips them silently.
9. **Security / frontend:** CSRF on every state change; strict CSP (no eval, no external resources); Vite ES entry must keep `type="module"` (1.58 blank-page bug); LF line endings.
10. **Gates:** `check_guard.py` (public symbols, golden config templates, version consistency), `check_i18n.py` (UI + server keys aligned across languages), `check_shell_i18n.py`, `test_user_messages_are_translated`, `test_panel_modules_use_only_bound_names`.

### 6.6 Auth constants

`PBKDF2_ITER = 600000`, hash format `pbkdf2_sha256$<iter>$<b64 salt>$<b64 dk>` (16-byte salt, SHA-256); `SESSION_TTL = 14 days`, refreshed when more than a day old; login limits: 5 failures per IPv4 or IPv6 /64 per 10 minutes, 50 failures total (sources that signed in before are spared); signed-in visit to `/login` redirects to `/`; `/api/*` answers 401 JSON when the session expired. Subscription token: `secrets.token_hex(24)`.

### 6.7 Protocol builder details (`panel/cg_inbounds.py`, `cg_config.py`)

- Node name: 1-48 of `[A-Za-z0-9._-]`, unique; default name per protocol, `<default>-<port>` if taken.
- Hysteria2: `users {user: pw}`, `alpn [h3]`, real certificate, `ignore-client-bandwidth: false`; obfs only in custom mode (`salamander` + `token_urlsafe(16)` password). Client: `server`/`sni` = domain, `alpn [h3]`, `udp: true`.
- TUIC: `users {uuid: pw}`, cc from form (`bbr` default, `cubic`, `new_reno`), `alpn [h3]`; client `udp-relay-mode: native`. No `reduce-rtt` (1.45).
- AnyTLS: `users {user: pw}`, random `padding-scheme`; client `client-fingerprint` random from `ANYTLS_FP_POOL = (chrome, safari, firefox, ios)`.
- `random_anytls_padding()` (copy exactly): `stop = rand(6..9)`; `0=p0-p0` with `p0 = rand(30..60)`; `1=rand(100..160)-rand(320..450)`; `2=a,c,b,c,c',c,d` with `a = rand(300..400)-rand(500..600)`, `b = rand(500..600)-rand(950..1150)`, `c' = rand(550..650)-rand(1100..1300)`, `d = rand(450..550)-rand(900..1100)`; `3=f-f,rand(400..500)-rand(850..1050)` with `f = rand(10..18)`; then for each index 4..stop-1: `<i>=rand(400..550)-rand(950..1250)`. First line `stop=<stop>`. (sing-box takes it as a line array.)
- Rotation: Hysteria2 new password (and new obfs password only if obfs was on); TUIC new UUID + password; AnyTLS new password + new padding scheme.
- Firewall specs (`ufw_specs_for_node`): Hysteria2 / TUIC UDP; AnyTLS falls in ClashGate's "tcp + udp" default, but AnyTLS is TCP-only, so SingGate opens TCP only.
- Custom mode (`advanced=True`) accepts typed passwords / usernames / UUID / obfs (`adv_*` fields) with validation; copy in the custom-mode slice, not before.

### 6.8 Panel API (ClashGate routes, for reference when copying a slice)

GET: `/healthz`, `/assets/*`, `/login`, `/cluster-login`, `/sub/<token>/mihomo.yaml`, `/api/cluster/hello`, SPA pages (`/`, `/outbounds`, `/routing`, `/readable`, `/advanced`, `/certs`, `/settings`, `/about`, `/nodes`, `/cluster`), `/api/backup`, `/api/state`, `/api/upgrade-status`, `/api/cert-task-status`, `/api/cluster-task-status`, `/api/cluster/nodes`, `/api/update-core-status`, `/api/status`, `/server.yaml`.
POST (peer API, link-authenticated): `/api/cluster/{join,leave,status,expect,introduce,connect,forget,apply,node,inbounds,upgrade,sso,sync-config}`, `/mcp`, `/login`.
POST (session + CSRF): `/logout`, `/action/{reload,discard-pending,change-password,settings,masque-register,update-core,check-update,upgrade-self,mcp-reset-token,cert,cert-mode,cert-token,reset-secret,reset-sub}`, `/api/backup/restore`, `/inbounds/add`, `/inbounds/<id>/delete`, `/inbounds/<id>/reset-password`, `/nodes/<name>/delete|reset-password`, `/cluster/{add,remove,upgrade,open,deploy,sync-config,sync,leave,dismiss,retry}`, `/cluster/client-nodes/{add,remove}`, `/proxies/{add,delete}`, `/providers/{add,delete}`, `/routing/{add,import,delete,rename,reorder,rules}`, `/routing/provider/{add,delete}`, `/config/custom`, `/config/reset-template`, `/api/convert-readable`.
Every mutation answers with `{ok, msg, detail, state, zb_url, sub_url}` (`respond_mutation`), so the page refreshes from one response. Duplicate add requests are de-duplicated by `req_id` for 60 s.

### 6.9 What not to copy

- Mihomo-only protocols, VLESS Reality / no-cert mode, Snell migration, geodata download (`geoip.metadb`, `GeoSite.dat`, `ASN.mmdb`: sing-box uses rule-set `.srs` files instead; decide in the routing slice), acme.sh and the certificate timer (sing-box ACME replaces them), YAML fragment assembly / parse-back, Python `i18n_en.py` message table, glass and Christmas skins, `test`/`main` branch process (for now), Mihomo hot-reload assumptions.
- Zashboard and MASQUE: Mihomo features; only copy after verifying sing-box support.

### 6.10 ClashGate owner decisions worth keeping in mind (from its section 9)

Keep handoff docs; cluster identity belongs to the machine; SSH deploy verifies host keys (trust on first use); password changes affect only this panel; header counts instead of row pills; short About changelog (max 8 entries, newest first); no 0-RTT defaults; Hysteria2 obfs off by default; default and custom modes never mix; changing only the Cloudflare token never requests a certificate; `|Cluster` suffix reserved; cluster entries never editable by hand; background cluster check light (about hourly, status calls only); never a temporary certificate; one shared cluster inbound per panel; never reload the core in the middle of a cluster batch; no multi-hop cluster relays (members are exits only, cluster inbound goes DIRECT); AI config assistant deferred; README must not mention internal repositories; do not add unrequested features.

### 0.04 stage 1 review

Mounted work at 87f8da7. Baseline and renamed 0.03 passed npm ci (baseline), npm run check-i18n (241/79), npm run build, go vet ./..., go test ./... and go build ./... on Node 24 and Go 1.24.13. Renamed CLI printed SingGate v0.03 and both installer scripts passed bash -n.
Keep embedded React/Vite for one offline binary, stdlib Go and the existing CLI/systemd split for simple operations and independent core reloads. Keep private JSON state and explicit draft/live snapshots for single-host administration. All regeneration paths must preserve live outbounds, and fetching must stay outside the state lock. The checkout lacks the historical release workflow, so scripts/package.sh builds both installer/updater archives locally after the web build.


### 0.04 stage 2 verification

Before bumping, npm run check-i18n (260 UI keys, 80 API codes), npm run build, go vet ./..., go test ./..., go build ./..., CLI version and shell syntax passed. TestOutboundLifecycle uses the real HTTP mux and login with temporary state and controlled provider and core operations. It covers auth, CSRF, conversion, duplicate rejection, draft/apply/discard, client isolation, failed refresh, reload rollback and deletion. TestSourcePolicy and TestSubscriptionBounds check destination restrictions, redirect controls and streamed size bounds. TestParseExits and TestPanelOutboundImport cover parsing and local export compatibility. No browser interaction, external provider, real sing-box check/reload, live systemd, ACME, upgrade or publication was exercised in this run.

Post-bump verification repeated the web and Go gates, shell syntax and CLI build. Both the local CLI and extracted Linux amd64 binary printed SingGate v0.04. bash scripts/package.sh produced dist/singgate-linux-{amd64,arm64}.tar.gz, each containing a single statically linked singgate ELF of the expected architecture. ARM64 was inspected only.

### 0.05 server stage

Reference reading included ClashGate routing_mgr.py, RoutingPage.vue and useRouting.js. The /routing editor saves ordered server groups via authenticated CSRF-protected POST /api/routing. A group compiles to a selector (first member preferred), an inline rule set and a route action. Match one domain suffix, =exact.domain or CIDR per line. Fallback defaults to direct. Inline sets avoid remote downloads. No YAML, arbitrary file paths or user-specified rule URLs. Limit 32 groups, 64 members per group, 1024 total matches and 256 KiB per request. Edit references before deleting or refreshing a source that would invalidate them. Live rebuilds use LiveRouting and LiveSources. Apply validates before replacement. Discard restores both.

The separate 0.04 follow-up check used official sing-box 1.14.10 on an applied fake SOCKS fixture. The server routing stage passed Go tests including TestServerRouting with SINGGATE_TEST_CORE pointing to that binary (manual cert mode, no inbounds, two selectors, ordered inline rule sets, fake SOCKS, no traffic). Reload and firewall were mocked. Web i18n passed 276 UI keys and 81 codes, and the frontend build passed. This checkpoint retained version 0.04 pending client routing.

### 0.05 client stage and verification

Verified main checkpoints [0.04](https://github.com/ClashGate/SingGate/commit/cd4bf9b8f91e91ebdd8440449e26df3767a8862b) and [server routing](https://github.com/ClashGate/SingGate/commit/52c7271a9bd1032b297976a81f6e189315bf7546). No GitHub workflows were present at those tips.

The Client routing tab uses POST /api/client-routing with the same authentication, CSRF, ordered group editor and size limits. Members are proxy and direct, independent of server outbounds. The client: selector prefix avoids inbound name collisions. Keep sniff, DNS interception and private-address direct rules first. Custom matches precede the optional built-in mainland China routing and DNS rules. The original proxy fallback and regional rules remain the default on fresh installs and upgrades. Reset by saving and applying defaults. Refresh the subscription to receive changes.

Custom client policies are checked on a private temporary candidate before promotion. A client-only change skips server reload and firewall operations. Subscription responses and certificate/CLI regeneration always use the live policy. Rule sets for new groups are inline only. Remote rule providers, custom server mode, backups and clusters are outside this version.

Verification used npm run check-i18n (280 UI keys, 81 API codes), npm run build, go vet ./..., go test -count=1 ./..., go build ./... and CLI version. Set SINGGATE_TEST_CORE to the official 1.14.10 executable to reproduce both routing checks. TestClientRouting uses a synthetic Mixed node and disables remote regional rules, verifies auth, draft isolation, failed validation, apply without server reload, subscription bytes, local copy and discard. TestClientRoutingDefaults checks default compatibility and priority with regional rules retained. No browser, production traffic, real service reload, firewall, public install or upgrade test.

### 0.06 backend stage

Reviewed ClashGate custom mode parsing and HTTP save flow for isolation semantics. No public mode switch at this checkpoint. The native editor accepts the live document with managed credentials masked. Only reconstructed logging and routing fields can change. Listeners, paths, DNS, providers, credentials, outbounds and privileged features are compiler-owned. Require a clean draft and a matching managed baseline, retain the exact original bytes in private state, check a private candidate, reload and only then commit mode. Roll back the file and restart on failure. A failed recovery requires operator intervention. Block managed edits during custom mode and skip CLI update regeneration. No new firewall operations. Focused Go tests covered restrictions, rollback, stale revisions, restoration, default routing/outbound regressions and CLI parity. UI parity passed. Final integration and real-core fixture remain for the next stage.

### 0.06 editor stage

[Backend checkpoint](https://github.com/ClashGate/SingGate/commit/43f9f97f20136d17e68cae2d61d82181fe9bba0b). /advanced uses authenticated CSRF-protected POST /api/custom with read, apply and restore actions and a revision check. The full masked document is limited to 4 MiB and 24 nesting levels. Editable fields are log level (warn/error/fatal), timestamp, existing selector defaults and native routes with existing targets, exact domains, suffixes, CIDRs and inline rule sets. Use lowercase domains and canonical prefixes. New listeners, credentials, remote loads, arbitrary files, commands and other facilities are outside this editor. The server JSON view uses the same masking. No browser storage of drafts.

Default nodes, outbound sources, server and client routing, certificate changes and subscription rotation in the panel are locked during custom mode. Existing subscriptions continue using the original live state. Resolve pending drafts before entry. No independent custom draft survives exit. External changes to managed sections require operator reconciliation. Keep state.json private since default_config contains the original bytes. Backup support stays in 0.07.

Closing verification passed frontend parity (294 UI keys and 84 codes), TypeScript/Vite build, Go vet, uncached full Go tests, Go build, installer syntax and CLI version (SingGate v0.06). SINGGATE_TEST_CORE selected official 1.14.10 for TestCustomTransaction with a synthetic SOCKS target, managed selector and inline rules in manual certificate mode. TestCustomHTTP covered session, CSRF, draft conflicts and locked mutations. No real reload, firewall, ACME, upstream traffic, browser interaction, install or upgrade was tested. Simulated failure tests exercise rollback, not crash recovery.

### Pre-0.07 checkpoint

Supersedes the 0.06 editor workflow above. POST /api/custom accepts read and restore only. Applying a document is rejected even with a current revision. Preserve the original draft guards, CSRF, validation and rollback. Focused tests cover disabled activation, disabled edits on a seeded legacy installation and restoration. Backup drafts are outside this source checkpoint.

### Inactive backup checkpoint

The portable gzip JSON format and synthetic tests are retained as internal groundwork only. No backup or restore handlers are registered, even for signed-in administrators. Settings shows Under construction. Custom mode carries the same label with legacy exit retained. Neither is part of functional 0.07 cluster administration. The earlier decision to leave backup drafts untracked is superseded.

### 0.07 cluster administration

[Restore-only checkpoint](https://github.com/ClashGate/SingGate/commit/764a919b459e5ae964c53d57146dd89ec40103d0) and [inactive backup checkpoint](https://github.com/ClashGate/SingGate/commit/1f506d1684f72f35aebcb52c8c8b7a291c2e67f6) remain at 0.06. The backup library has no registered export or import endpoint.

Use /cluster on two existing public HTTPS installations. Each administrator enters and approves the other origin. The inviter shares the one-time code privately. The recipient submits it within five minutes. Redemption consumes it before a return challenge to the preapproved origin. A restart clears pending invitations. Only authenticated administrators with CSRF can manage membership. Peer requests can check panel version or revoke their own link only. No proxy traffic, discovery, provisioning, SSO, upgrades or config exchange.

Trust is local to cluster.json (0600), separate from State and backup. Never copy this file. Directional keys use independent random values. The incoming verifier is hashed. Use normal TLS verification and fresh public-only DNS checks with literal dialing. Reject local interfaces, own configured/resolved IPs, mixed answers and redirects. No private peers or HTTP preview. Remove immediately revokes local access. Leave revokes first and tries to unlink remotely. Check both sides after interruption or offline leave and remove any residual record before retrying. Health is a manual panel check, not core telemetry. Last success and version survive a failed check. Re-pair after an address change.

Checks passed for 0.07: frontend i18n (313 UI keys and 85 API codes), TypeScript/Vite build, go vet ./..., uncached go test ./..., go build ./..., CLI version and installer syntax. TestPeerPairing and TestPeerPolicy use synthetic HTTP transports and local fixtures for expiry, single use, auth scope, health, revocation, address restrictions and redirect refusal. TestBackupUnavailable checks authenticated direct requests. No real network peers, DNS or TLS handshake, live services, browser, packaging or production operations were tested.

### 0.08 member inventory

Reference: ClashGate NodesPage.vue member listing and refresh. SingGate keeps these on /cluster. A local authenticated administrator confirms sharing with the current peer via POST /api/cluster (CSRF required). In 0.08, share_inventory defaulted to false on old and new records. It applies in one direction only. Revocation or unlink stops further reads. Snapshots already displayed cannot be recalled. A separate directional HMAC credential bound to both halves of the existing link authorizes only POST /api/peer/inventory. No new secrets are stored or placed in URLs.

Manual refresh uses the registered HTTPS origin, existing destination protections and a 12-second total deadline. Limit 256 live managed nodes and 64 KiB. Return node name, protocol and listener status only. Keep sensitive material out of node names. No drafts, connection details or traffic. Denied requests may use a health check to identify older peers. No automatic refresh or persisted inventory. The shortcut opens /login on the registered origin without a referrer or credentials. Normal browser session rules apply. No SSO, import, routing, deployment or remote management changes.

Verified with in-memory peer transports (permission separation, default denial, live-only output, revocation, old/denied/offline responses and schema/size limits), frontend parity (329 UI keys, 85 codes), TypeScript/Vite build, Go vet, uncached Go tests and build, CLI v0.08 and installer syntax. No real peer, browser login, production or deployment tests.

### 0.08 branding checkpoint

The approved 256 px project source is `web/public/brand/singgate-mark.png` (Git blob dd47c806a315605f6e407e4302ae2627be3a1ec1). Both public READMEs reference it directly. Resize without mirroring or recoloring to singgate-96.png for the login, desktop sidebar and mobile header and singgate-32.png and singgate-64.png for the favicon, all in the same directory. Wordmark colors are scoped to the brand in both themes. No version or functional changes.

### 0.09 private installation preparation

Only newly paired 0.09 sides grant read-only inventory on successful manual pairing. Existing missing/false values cannot distinguish an opt-out from the old default, so preserve both. Use Cluster administration → Share local inventory on each desired source. Revocation remains directional. See 0.08 for scope and transport limits.

See INSTALL.md. Extract the matching archive in a clean directory and as root run `bash ./install.sh --lang en --binary "$PWD/singgate"`. This skips the SingGate download only. Dependencies and upstream sing-box still need network access. Installer cleanup keeps the private summary path available to the EXIT trap.

Passed synthetic pairing and revocation, frontend i18n/build, Go tests/vet, Linux amd64/arm64 builds, architecture and archive inspection, SHA256SUMS verification, matching bundled and inline units, installer syntax/help and isolated local binary copy/link checks. Ran amd64 CLI version only. No live installation.

The owner selected v0.10 for the first public release, which has been published. This was not authorization to deploy or publish subsequent versions.

### 0.10 public packaging and handoff

Use scripts/package.sh after building web/dist, then generate SHA256SUMS as described in INSTALL.md. Passed i18n and frontend build, focused Go package and pairing tests, Bash syntax, archive and checksum inspection, matching units, unprivileged staging of the --binary branch, and native amd64 version/help. Still require separate authorization to test clean VPS installation, service startup, TLS, two owned panels, upgrade and rollback. Native arm64 execution remains unchecked.

At that checkpoint, maintainers used the published `v0.10` tag as the stable comparison point, and read section 4 before selecting the next small cluster milestone. The current cluster scope is manual pairing, health, revocation and read-only member inventory. Backup/restore and new custom-mode activation remain unavailable. Source pushes are separate from GitHub Releases. No 0.11 implementation or live deployment was started as part of this handoff.

### 0.11 multi-member cluster

Upgraded `cluster.json` (0600, separate from `state.json` and backups) from a single `peerRecord` to `{"members": [...]}` supporting up to 32 manually paired public HTTPS panels while transparently reading legacy single-peer `cluster.json` files from v0.07–v0.10 and preserving their `share_inventory` state. One in-memory pending invitation/challenge is allowed at a time (5-minute TTL, consumed before network I/O). Duplicate origins and ambiguous empty-origin mutations when multiple members exist are rejected. Incoming `health`, `unlink`, and `inventory` peer requests scan all members in constant time and affect only the matching member. When the last member is removed, `cluster.json` is deleted cleanly. `/cluster` now renders a header member count, an always-available pairing card when no invitation is pending, and per-member cards with independent health/inventory snapshots, directional sharing toggles, login shortcut, and per-member confirmation.

Verified with frontend i18n parity (331 UI keys, 85 API codes), TypeScript/Vite build, `go vet ./...`, uncached full `go test -count=1 ./...` (including `TestPeerPairing`, `TestMultiMemberCluster`, `TestLegacySinglePeerCompatAndCap`, `TestPeerPolicy`, `TestInventoryResponses`, and all guard tests), `go build ./...`, CLI version (`SingGate v0.11`), and `bash -n install.sh uninstall.sh`. No real network peers, live services, browser tests, tagging, or release publication were run.

### 0.12 cluster SSO, remote upgrade, and subscription import

Added directional HMAC-scoped peer actions `sso` and `upgrade`, `GET /cluster-login?token=<one-time>` (30s in-memory single-use token creating a `PeerOrigin`-tagged browser session immediately revoked on `remove`/`leave`/`unlink`), and extended `inventory` to return live `share_uri` and client `outbounds` (512 KiB limit). Added `import-node` / `unimport-node` actions persisting `imported_nodes` in `state.json`, compiled into `/sub/{token}/singbox.json` without tag collisions, and auto-pruned when a member leaves or is removed. Dropped legacy single-peer `cluster.json` compatibility per decision 27.

Minimal checks per decision 27: `npm run check-i18n`, `npx tsc -b`, `go vet ./...`, and targeted `go test` on `./internal/panel` (cluster tests) and `./internal/config` (guard tests). No archive build, tagging, or release.

### 0.13 cluster mesh, config sync, and SSH deploy

Added machine-local shared cluster AnyTLS inbound (`cluster-in` stored in `cluster.json`, routed unconditionally to `direct` to prevent multi-hop loops) and `<host>|Cluster` server routing exits via `POST /api/peer/relay` + `sync-relay`. Added portable `POST /api/peer/sync-config` + `sync-config` (syncs live inbounds, outbounds, sanitized routing, and client routing while preserving target certificates, domain, panel port, `cluster.json`, and imported nodes, with `sing-box check` + rollback). Added `POST /api/cluster/deploy` + `GET /api/cluster/deploy-task` for SSH TOFU one-click remote VPS installation without placing passwords or tokens on command lines.

Minimal checks per decision 27: `npm run check-i18n`, `npx tsc -b`, `go vet ./...`, and targeted `go test` on `./internal/config` (guard tests) and `./internal/panel` (cluster tests). No archive build, tagging, or release.

### 0.14 Zashboard card, Settings placeholders, and ClashGate-style READMEs

Added `internal/panel/zashboard.go` with `/clash-api/` reverse proxy to `127.0.0.1:<clash_api_port>` (with CORS for `https://board.zash.run.place`) and `zb_url` / `clash_api_secret` in `ClientState`. Added the Home Zashboard card (one-click open + copy API secret) and an MCP API "Under construction" placeholder alongside Backup & Restore in Settings. Rewrote `README.md` and `README.en.md` to mirror ClashGate's structure with SingGate branding and one-click install command.

Minimal checks per decision 27: `npm run check-i18n`, `npx tsc -b`, `go vet ./...`, and `TestGuard*` in `./internal/config`. No archive build, tagging, or release.

### 0.15 backup & restore and MCP API

Wired `internal/config/backup.go` to `GET /api/backup` and `POST /api/backup/restore` (portable `.json.gz`, excludes certs, credentials, and `cluster.json`, validates with `sing-box check` and rolls back on reload failure). Implemented `POST /mcp` JSON-RPC 2.0 server (`initialize`, `tools/list`, `tools/call` for status/nodes/subscription/draft/apply/discard, off by default, Bearer token in `Settings`) plus `POST /api/mcp/reset-token`. Replaced both Settings "Under construction" placeholders with live Backup & Restore and MCP API cards.

Minimal checks per decision 27: `npm run check-i18n`, `npx tsc -b`, `go vet ./...`, `TestGuard*` in `./internal/config`, and `TestBackupExportAndRestore` + `TestMCPJSONRPC` in `./internal/panel`. No archive build, tagging, or release.

### 0.16 VMess HTTPUpgrade and classic Shadowsocks

Replaced `vmess-ws` with `vmess-httpupgrade` (`transport.type = "httpupgrade"`, optional CDN Host/Path, `vmess://` with `"net": "httpupgrade"`) and added classic `shadowsocks` (`aes-256-gcm`, random password, TCP + UDP, SIP002 `ss://` URI) across `internal/config` and `web/src`.

Minimal checks per decision 27: `npm run check-i18n`, `npx tsc -b`, `go vet ./...`, and `go test -count=1 ./internal/config`. No archive build, tagging, or release.

### Historical v0.16 checkpoint (superseded by section 0)

- **Branch & release gap:** `main` is at `v0.16` (`a9128d4` + this handoff doc commit). The latest published GitHub Release is still `v0.10`, so `v0.11`–`v0.16` are source-only on `main` (per decision 27, no release archives were built or published). `README.md`, `README.en.md`, and `INSTALL.md` now feature the ClashGate-style one-click install command (`curl -fsSL https://raw.githubusercontent.com/ClashGate/SingGate/main/install.sh | bash`), and `install.sh` copies its bundled copy into `/etc/singgate/install.sh` in pipe mode (`a7c1feb`).
- **Feature parity status:** All planned ClashGate features are implemented except explicitly deferred/disabled items: custom server mode activation remains disabled (restore-only, decision 24); Russian/Persian RTL, additional protocols beyond the current 9, and anonymous telemetry are indefinitely deferred (decision 26); extra client subscription formats (`clash.yaml` / `links.txt`) are skipped for now (decision 28).
- **Before cutting the next public release:** run a full frontend Vite build (`cd web && npm ci && npm run check-i18n && npm run build`), full uncached `go test -count=1 ./...`, and `bash scripts/package.sh` + `SHA256SUMS`; note that `v0.11`–`v0.16` were verified with minimal automated checks only (decision 27) and still need real-VPS verification (clean `install.sh` run, ACME issuance, multi-member cluster pairing/SSO/relay/config-sync/SSH deploy, Zashboard `/clash-api/` proxy, Backup & Restore, MCP API, and VMess HTTPUpgrade / Shadowsocks with real `sing-box 1.14`).



### 0.17 review and release

Owner decision: ordinary managed nodes retain their typed settings in add/edit even with full custom mode disabled. Edits preserve identity, credentials and the protocol, are staged for Apply, and can be discarded. Legacy WebSocket nodes retain their original transport and share/subscription format; new VMess nodes still use HTTPUpgrade. Existing single-peer cluster files are read without rewriting at startup. Migrated peers retain prior health and read-only inventory grants, but require a fresh pairing on both updated panels to enable newer management actions.

Use the matching installer from the release archive; the repository badge describes source, not which binary is available. No changes to the owner's live panels.


### 0.18 custom server mode and imported node refresh

Owner reopened custom mode for 0.18. Restored the validated, masked JSON editor: routing, log level/timestamps, and existing selector defaults are editable. Managed listeners, TLS, credentials, file paths, and panel-owned state are protected. On apply, verify the editor revision and reject pending managed work, validate with sing-box before reload, commit mode after successful reload, and restore the original bytes on exit. Cluster relay ownership stays in managed mode; plain pairing and subscriptions remain separate.

An authenticated, complete inventory refresh updates credentials and removes confirmed missing imports from that member only. Manual inventory refresh and the five-minute poll both use this path. Offline, denied, or malformed replies leave the subscription intact; older/incomplete entries with no outbound cannot replace imported credentials. Existing local tags stay stable. Identity for same-project imports is the member and node name; a rename is a deletion, not an implicit import of a new node.

### 0.19–0.21 review

The separate enrollment introduced in 0.19 and the directory approach in 0.20 misunderstood the feature. Neither created all the direct reciprocal exits requested. Version 0.21 restored the original add flow but left the separate handlers and stale documentation. Its tests demonstrated panel handler interactions and standalone Mihomo support. They did not send traffic between the two different cores. The 0.22 review removed the old endpoints and UI in both projects. Never load the old bridge state to grant access. Do not restore the old setup steps.

### 0.22 implementation and verification

1. The stable local identity is stored under `cluster-instance`. The member store is `cluster.json`. The form protocol uses hello, join, status, expect, introduce, connect, SSO, forget and leave. New links have one password per member on the shared local AnyTLS listener. A failed reciprocal commit requests cleanup with the new link key only. Duplicate adds preserve the live link. Ticket sponsorship, issued SSO tokens and peer sessions are cleared on removal.
2. Apply a membership change under the state and cluster locks. Validate and reload the corresponding configuration once. Roll back the previous store and configuration on error. Keep drafts distinct from live data. Reconcile group references when exits disappear. CLI updates, certificate changes and backup restore must compile with cluster options. Restore from custom mode using the current membership baseline.
3. Same-project config sync operates on the live snapshot. The destination validates the sender's scope and current destination password before applying changes. The source sends its stored password verifier over authenticated HTTPS. A successful sync invalidates previous destination sessions. Portable settings include language, automatic updates, the MCP enabled flag and supported custom edits. Management endpoints, certificate settings and local secrets other than the explicitly synchronized password and node credentials remain local. The response lists port changes.
4. Inventory sharing includes connection credentials for usable nodes. Import names a node, then reads a fresh snapshot from the authenticated peer. Stable IDs let applied renames and credential changes follow an import. A validated complete snapshot can prune confirmed deletions. Denied, ambiguous and offline responses leave imports alone. The mixed subset covers ordinary Hysteria2, TUIC, AnyTLS and AES-256-GCM Shadowsocks when their options match. Mark other rows incompatible and omit unusable credentials.
5. Run the targeted tests with `CLASHGATE_FIXTURE_REPO` set to the local ClashGate test checkout and `SINGGATE_TEST_CORE` plus `MIHOMO_TEST_CORE` set to the executable paths. Use `go test -count=1 -v ./internal/panel -run 'ExistingPanel|SyncPassword|ClusterSSO|ManagedInbound|Custom'`. The optional mixed fixture uses Python 3 and OpenSSL. Omitted variables skip the corresponding external checks. Always confirm the log explicitly reports TCP in both directions.
6. Verified on Linux amd64 with sing-box 1.14.10 and Mihomo 1.19.35. Local HTTPS handlers on both sides used an ephemeral trusted certificate, mapped origins and fixture OS hooks. Enrollment in either direction, direct four-panel membership, one-time quick-open, mixed sync exclusion and removal passed. The data test separately ran both real binaries with the rendered listeners, credentials, server exits and direct inbound routing, a local test CA, local addresses and a temporary CONNECT input. Random TCP payloads made round trips over both selected AnyTLS exits.
7. A separate headless Chromium smoke used two local SingGate panels, fixture reload operations and real sing-box checks. It exercised login, managed edit and Apply, enrollment, visible exits, import, quick-open, custom edits, removal and restoration. Targeted Go tests cover duplicate joins, retry after a failed reload, offline departure, password verification and replacement, port conflicts, credential changes and applied renames. These checks do not cover public ACME, cloud firewalls, full systemd deployment, live VPS upgrades, cross-core UDP or execution on arm64.

### 0.23 UI, subscription and outbound fixes

1. The client subscription template is compact and native to sing-box 1.14: policy groups and DNS/route ordering follow the Tower/ACL4SSR export supplied by the owner, but every large geo rule set is remote `.srs` data instead of inline entries. `http_clients` handles rule-set downloads through the fallback selector; deprecated `download_detour` fields are not emitted. Custom `ClientRouting` groups and `disable_regional` map onto the new built-in selector tags without changing their stored schema.
2. Browser QR import is an iOS sing-box deep link, not the raw subscription URL. `sub_import_url` is generated server-side, including an encoded URL query and a fragment profile name, and remains detached from draft state.
3. Zashboard launches from its official site with `secondaryPath=/clash-api`; the panel reverse proxy strips that prefix, passes authorization and WebSocket upgrades, and allows preflighted requests only from the configured Zashboard origin.
4. The management UI no longer exposes node conversion. Node rows keep edit and delete only; resetting credentials lives inside the edit dialog with confirmation. Server outbound imports retain a strict safety boundary while adding common native and share-link formats.
5. Custom server mode is disabled by default. `/api/settings` persists `custom_server_enabled`; both state copies expose it, the UI locks navigation until enabled, and `/api/custom` rejects reads or writes while neither the opt-in nor an existing active custom config is present.
6. Verification: `npm run check-i18n`, `npm run build`, `go vet ./...`, `go test -count=1 ./...` (except the pre-existing Windows POSIX-permission assertion in `TestPeerPairing`) and `go build ./...`; generated client configs and every referenced `.srs` file were checked with official sing-box 1.14.10. A live preview smoke covers the refactored pages and interactions.

### 0.24 official dashboard, fixed routing and direct credentials

1. sing-box 1.14 provides the runtime API as a top-level `services` entry. The compiler emits an `api` service on `127.0.0.1:<singbox_api_port>` with the existing secret and `dashboard: {enabled: true, path: ...}`. The core owns the downloaded dashboard assets under `<root>/acme/dashboard`. Existing state is repaired with a free loopback port at startup, upgrade, state read and Apply without overwriting a live config that has pending drafts.
2. The panel proxies `/dashboard/*` to the core dashboard assets and `/singbox-api/*` to the core API, including gRPC-Web and WebSocket streams. Authentication stays on the panel session; `/dashboard-launch` writes the external API URL and secret to the dashboard's localStorage server list and redirects to `/dashboard/`. Only the dashboard routes relax CSP for inline scripts, WebSockets and blob workers. The legacy `/clash-api` compatibility proxy remains available.
3. The loopback API port is included in expected core listeners after startup, reload and upgrade, so a failed dashboard service is detected and triggers the existing restart fallback.
4. `CompileRoutedClient` always applies the fixed ACL4SSR profile. Legacy `ClientRouting`, including copies inside cluster sync payloads and backups, is ignored and removed. The client-routing API rejects writes while server-side routing remains available.
5. Node edits accept an optional replacement credential: omitted keeps the existing value, empty regenerates it, and a non-empty value is validated against the protocol and stored. The separate reset-password button and callback are removed.
6. The UI re-aligns typography, variables, buttons, cards, sidebar, status rail, dark theme, protocol chips, Home, node dialogs, Exits, Cluster, Certificates, Custom server, Settings and About with ClashGate. The server-information card stays within one half-width column. READMEs, About credits and all visible dashboard labels now name the official sing-box-dashboard.
7. Verification for this source version: `npm run check-i18n`, `npm run build`, targeted `go test -count=1 ./internal/config ./internal/panel ./internal/cli` (skipping the known Windows-only `TestPeerPairing`), `go vet ./...`, `go build ./...`, and `git diff --check`. This is the lightweight source verification requested by the owner; no release archive, live VPS upgrade or full end-to-end traffic test was run.

### 0.25 local rule sets, share-link outbounds and UI cleanup

1. The certificate page now has one mode card. Changing the target domain/IP expands inside that card only when the user asks or when the selected mode is incompatible with the current host. A target change calls `/api/cert/domain`; a mode/token-only change keeps using `/api/cert/mode` or `/api/cert/token`. The old always-visible domain/IP card is removed.
2. Cluster settings expose **本机名称** through `POST /api/settings {node_name}`. Names are trimmed, limited to 15 runes and checked for control/format characters and reserved core names. The value is persisted in `state.json`, announced in mesh hello/status payloads and stored on peers so member lists prefer it over the origin.
3. `internal/rulesets/files` embeds 38 current binary `.srs` snapshots (all carry the SRS header), based on ACL4SSR conversions referenced from `pengchujin/tower` plus SagerNet sing-geosite/sing-geoip data. The public, unauthenticated `GET /rule-sets/{name}` handler serves only validated base names as `application/octet-stream` with a one-hour public cache. The server-routing catalog has 13 selectable presets, including domestic domain/IP, ads, ACL4SSR UnBan, common services and Steam China. The fixed client template references 28 local URLs and no longer contains `raw.githubusercontent.com`.
4. The bundled snapshots are intentionally static in 0.25: there is no scheduled server-side fetch from upstream. The generated sing-box configs may still ask the core to refresh a rule set from the local SingGate URL; that does not refresh the bundled snapshot.
5. `BuildExitShareURI` exports imported server outbounds as standard share links where available, with `naive+https://` documented as NaiveProxy's community convention and `snell://` as SingGate's canonical link carrying version/mode. `ParseExits` accepts those forms, plus VLESS, VMess, classic Shadowsocks, Trojan, Hysteria2, TUIC, AnyTLS, HTTP/HTTPS and SOCKS/SOCKS5. Importing and exporting preserve protocol identity for the tested cases.
6. The Server outbounds page now presents share links first and keeps sing-box JSON as compatible input. Each imported node exposes a copy-link action, and an expandable local-node list copies applied links that can round-trip through the generic importer. ShadowTLS v3 is omitted there because sing-box requires a Shadowsocks + ShadowTLS pair and the current source schema/compiler intentionally accepts only one validated outbound per imported node.
7. Verification: `npm run check-i18n` (446 UI keys + 91 API codes), `npm run build`, `go test ./internal/config ./internal/panel ./internal/cli ./internal/rulesets -count=1 -skip '^TestPeerPairing$'`, `go vet ./...`, `go build ./...`, and `git diff --check` all passed. Targeted tests cover local preset URLs, required embedded files/SRS headers, the public rule-set handler, cluster node-name validation/settings, source share-link export and share-link round trips. No release archive, live VPS, real ACME or full end-to-end traffic test was run.

### 0.26 rule-set boundary and protocol-specific node editing

1. Server routing presets now carry maintained GitHub upstream URLs. SagerNet sing-geosite/sing-geoip entries use the `rule-set` branch; ACL4SSR UnBan and Steam China use the pinned Tower conversion commit supplied by the owner. `RuleSetPresets` exposes those upstream URLs to the panel, and `Routing.compile` writes them into the server sing-box rule-set objects.
2. The fixed ACL4SSR client template is unchanged in source policy: its 28 `.srs` references are all relative to the authenticated panel host under `/rule-sets/`. The existing tests continue to assert that generated subscriptions contain local URLs and no `raw.githubusercontent.com` or GitHub host. Embedded snapshots therefore remain necessary only for client subscriptions.
3. Add and Edit now share a protocol-specific editor. Hysteria2 exposes password, Salamander on/off and its password; TUIC exposes UUID, password and congestion control; AnyTLS exposes password and client fingerprint; NaiveProxy and Mixed expose username/password; Snell exposes PSK; ShadowTLS exposes outer and inner password plus SNI/fingerprint; VMess exposes UUID, Host, Path and fingerprint; Shadowsocks exposes password with its fixed `aes-256-gcm` cipher shown read-only. Legacy `vmess-ws` still opens correctly for existing nodes but is not offered for new nodes.
4. The backend distinguishes omitted fields from requested blank values. Add accepts explicit values and generates only missing credentials. Edit preserves omitted fields, applies requested non-empty values exactly, and regenerates only a requested blank credential. Validation covers secret length/control characters, UUID, username, obfuscation mode and supported fingerprints. Inbound state now includes the current editable values for authenticated panel use.
5. Nodes expose **Copy config** for applied nodes and copy their sing-box outbound JSON. Pending nodes have an empty `outbound_json` server-side and the button stays disabled, so draft credentials and share links never become copyable before Apply.
6. Verification for this source version: `npm run check-i18n`, `npm run build`, targeted Go tests for explicit Add credentials, independent Edit preserve/update/regenerate, invalid field rejection, panel JSON round trips, pending-draft copy isolation, upstream server preset URLs and local-only client rule sets, then `go vet ./...`, `go build ./...` and `git diff --check`. This remains the owner's lightweight source verification; no release archive, live VPS or end-to-end traffic test was run.

### 0.27 Liquid Glass skin (historical, removed in 0.28)

1. The official `https://liquidglass.onemorethink.dev/llms.txt` and `llms-full.txt` documentation was read before installation. React 19 and Tailwind CSS v4 were already present; `@/` aliases were added to `tsconfig.json` and Vite, and `components.json` was created for the official shadcn registry.
2. `npx shadcn@4.24.1 add https://liquidglass.onemorethink.dev/r/liquid-glass.json --yes` installed the official component set under `web/src/components/liquid-glass`, together with `@ui-sdk/core`, `@ui-sdk/react` and `three`. Those registry files remain verbatim: the WebGL2 engine, shader constants and component internals were not rewritten, simplified or copied into project-specific substitutes.
3. `ThemeMode` now supports `default`, `dark` and persisted `liquid`. `ThemeModeProvider` selects an adaptive layer so existing pages keep their original controls in default/dark while Liquid mode maps buttons, links, inputs, selects, tabs, switches, dialogs, dropdown menus and toasts to the official components. The app chrome, login screen and dialogs share one theme context.
4. `LiquidBackdrop` builds a fixed stage from explicitly colored DOM circles and gradient bands. Page cards use restrained opaque translucent tokens only as spacing surfaces; they do not use CSS blur or `backdrop-filter` to pretend to be the official material. In Liquid mode the legacy top bar and modal overlay explicitly disable backdrop blur. The official component files retain their own registry CSS untouched.
5. Browser smoke checks covered login, the language dropdown, desktop Home, Settings tabs and switches, Nodes, the Add dialog, protocol selection and the `default → liquid` switch, with no browser console errors or warnings. The production build separates the official runtime into its own `liquid-glass` chunk.
6. Verification for this source version: `npm run check-i18n` (465 UI keys + 94 backend API codes), `npm run build`, and the project-authored `git diff --check` passed. The staged verbatim registry import reports one blank-line-at-EOF advisory in official `controls/glass/physics.ts`; it is intentionally left unchanged to preserve the official source. The Impeccable changed-file scan reports one advisory bounce-easing token inside the verbatim official `glass-search.tsx`; it is also intentionally not modified. `go test ./... -skip '^TestPeerPairing$'`, `go vet ./...` and `go build ./...` passed; the omitted case is the pre-existing Windows POSIX-permission assertion already recorded for earlier versions. No backend behavior, release archive, live VPS or end-to-end traffic test was changed or run for this skin.
