import type { LangCode } from './types'

const STORAGE_KEY = 'singgate_lang'

export const EN_UI: Record<string, string> = {
  '请检查节点格式、标签是否重复或订阅地址是否可用': 'Check the input format, duplicate names or tags, and subscription availability.',
  '已更新出站草稿': 'Outbound draft updated',
  '请求失败，请刷新页面后重试': 'Request failed. Reload and try again.',
  '节点转换': 'Node converter',
  '服务端出站': 'Server outbounds',
  '转换结果可能包含凭证，请妥善保管。转换不会修改草稿。': 'Output may contain credentials. Keep it private. Conversion leaves drafts unchanged.',
  '应用后写入服务端配置，默认直连，可在分流页修改。订阅仅在添加和手动刷新时读取。': 'Apply saves outbounds to the server. Routing defaults to direct and can be changed under Routing. Subscriptions are fetched only on add or manual refresh.',
  '外部订阅': 'HTTPS subscription',
  '手动导入': 'Manual import',
  '来源名称': 'Source name',
  '支持 sing-box JSON（HTTP、SOCKS、Naive、Hysteria2、TUIC、AnyTLS）及后三种协议的基础分享链接，最大 512 KiB。': 'Accepts sing-box JSON for HTTP, SOCKS, Naive, Hysteria2, TUIC and AnyTLS, plus basic share links for the last three. Maximum 512 KiB.',
  '节点输入': 'Node input',
  '读取文件': 'Load file',
  '载入当前入站': 'Load current inbounds',
  '转换为 sing-box JSON': 'Convert to sing-box JSON',
  '添加到草稿': 'Add to draft',
  '复制结果': 'Copy result',
  '刷新订阅': 'Refresh subscription',
  '移除来源': 'Remove source',
  '分流': 'Routing',
  '客户端分流': 'Client routing',
  '默认使用 proxy': 'Use proxy by default',
  '仅影响订阅。私有地址始终直连，自定义规则优先于内置区域规则。应用后请更新订阅。': 'Subscriptions only. Private addresses stay direct. Custom rules run before regional rules. Refresh subscriptions after applying.',
  '使用内置中国大陆直连及 DNS 规则': 'Use built-in mainland China direct routing and DNS rules',
  '服务端分流': 'Server routing',
  '从上到下首次匹配生效。勾选出站，首选项为组默认值。保存草稿后再应用配置。': 'Groups are evaluated in order. The first match wins. Choose members and a preferred outbound, then save the draft and apply.',
  '每行一个域名后缀、精确域名或 IP 网段。例如 example.org、=app.example.org、192.0.2.0/24。': 'One domain suffix, exact domain or IP prefix per line. Examples include example.org, =app.example.org and 192.0.2.0/24.',
  '策略组名称': 'Group name',
  '上移策略组': 'Move group up',
  '下移策略组': 'Move group down',
  '删除策略组': 'Remove group',
  '匹配规则': 'Match rules',
  '首选出站': 'Preferred outbound',
  '添加策略组': 'Add group',
  '未匹配流量': 'Unmatched traffic',
  '默认直连': 'Direct by default',
  '保存分流草稿': 'Save routing draft',
  '恢复默认分流': 'Restore routing defaults',
  '保存失败，请检查组名、出站和匹配规则。': 'Could not save. Check names, members and match rules.',
  '自定义服务端': 'Custom server',
  '自定义模式': 'Custom mode',
  '默认模式': 'Default mode',
  '操作会重载内核并中断现有连接。确认继续？': 'Reloading the core interrupts existing connections. Continue?',
  '确认恢复默认配置': 'Confirm restore',
  '退出并恢复默认配置': 'Exit and restore defaults',
  '自定义模式已启用，默认配置已锁定。': 'Custom mode is active. Default settings are locked.',
  '管理自定义配置': 'Manage custom configuration',
  '自定义服务端已停用。现有配置保持运行，退出后无法重新启用。': 'Custom mode is disabled. Existing configurations keep running. Once you exit, you cannot re-enable it.',
  '施工中': 'Under construction',
  '备份与恢复': 'Backup and restore',
  '集群管理': 'Cluster administration',
  '已配对成员': 'Paired members',
  '尚未配对任何成员面板。': 'No member panels paired yet.',
  '手动配对多个已有的公网 HTTPS 面板。请核对地址。新配对默认共享本机节点名称、协议和监听状态，可随时按成员单独撤销。': 'Manually pair multiple existing public HTTPS panels. Verify each address. New pairings share local node names, protocols and listener status by default, and can be revoked per member anytime.',
  '对方面板地址': 'Other panel address',
  '创建一次性邀请': 'Create one-time invitation',
  '已有邀请？输入对方提供的邀请码': 'Already invited? Enter the code from the other administrator',
  '使用邀请配对': 'Pair with invitation',
  '邀请五分钟内有效，仅私下告知对方管理员。到期时间': 'Share privately with the other administrator. The invitation lasts five minutes and expires at',
  '一次性邀请码': 'One-time code',
  '刷新配对状态': 'Refresh pairing status',
  '取消邀请': 'Cancel invitation',
  '面板可达': 'Panel reachable',
  '面板不可达': 'Panel unreachable',
  '已配对，尚未检查': 'Paired, health unchecked',
  '对方版本': 'Peer version',
  '最近成功联系': 'Last successful contact',
  '移除仅撤销本机授权。退出会同时尝试通知对方。若对方离线，请在对方恢复后手动移除。': 'Remove revokes local access. Leave also tries to notify the peer. If offline, remove the link there when it returns.',
  '检查成员健康状态': 'Check member health',
  '本机移除': 'Remove locally',
  '退出配对': 'Leave pair',
  '确认信任此面板？': 'Trust this panel?',
  '确认立即撤销授权？': 'Revoke access now?',
  '操作失败，请检查 HTTPS 地址、邀请和配对状态。': 'Request failed. Check HTTPS addresses, invitation and pairing status.',
  '打开对方登录页': 'Open member login page',
  '免密打开面板': 'Quick-open panel (SSO)',
  '远程升级': 'Remote upgrade',
  '确认远程升级此成员的面板与内核？': 'Start a remote upgrade of this member’s panel and core?',
  '已向成员发送升级指令，稍后可刷新健康状态确认新版本。': 'Upgrade command sent to member; refresh health shortly to confirm the new version.',
  '已导入订阅的成员节点': 'Member nodes in local subscription',
  '加入订阅': 'Add to subscription',
  '移出订阅': 'Remove from subscription',
  '已复制分享链接': 'Share link copied',
  '成员节点清单': 'Member nodes',
  '每次手动刷新获取成员已应用节点快照，可复制链接或导入本机订阅。': 'Refresh manually to fetch live member nodes; copy share links or import them into your subscription.',
  '刷新对方节点': 'Refresh member nodes',
  '对方未授权读取节点清单': 'The member has not authorized inventory access.',
  '无法连接对方面板': 'Cannot reach the member panel.',
  '对方版本过旧或清单不兼容': 'Older version or incompatible inventory.',
  '对方暂无已应用节点': 'This member has no applied nodes.',
  '正在监听': 'Listening',
  '未在监听': 'Not listening',
  '监听状态未知': 'Listener status unknown',
  '对方可以读取本机节点清单。': 'This member can read your local inventory.',
  '本机节点清单未共享。': 'Your local inventory is private.',
  '撤销清单授权': 'Revoke inventory access',
  '共享本机节点清单': 'Share local inventory',
  '允许此面板读取本机节点名称、协议和监听状态？': 'Allow this panel to read local node names, protocols and listener status?',
  // Brand & Nav
  '简单安全的 sing-box 服务端': 'Simple, secure sing-box server',
  '采用 sing-box 核心，简单安全。': 'Powered by sing-box. Simple and secure.',
  '导航': 'Navigation',
  '首页': 'Home',
  '节点': 'Nodes',
  'HTTPS 证书': 'Certificates',
  '设置': 'Settings',
  '语言': 'Language',
  '退出': 'Sign out',

  // Login
  '管理员账号': 'Admin username',
  '面板密码': 'Panel password',
  '请输入面板密码': 'Enter panel password',
  '显示密码': 'Show password',
  '隐藏密码': 'Hide password',
  '登 录': 'Sign in',
  '登录中…': 'Signing in…',

  // Topbar & Drafts
  '应用配置': 'Apply config',
  '应用中…': 'Applying…',
  '丢弃草稿': 'Discard draft',
  '丢弃中…': 'Discarding…',
  '待生效变更明细': 'Pending changes',
  '确定丢弃所有待应用草稿？丢弃后未生效的变更将全部撤销，回到当前线上配置。':
    'Discard all pending draft changes? Unapplied changes will revert to the live config.',
  '确认丢弃': 'Discard',
  '当前没有待应用的修改。仍要重新生成服务端配置并重载内核吗？sing-box 重载会短暂中断现有连接。':
    'There are no pending changes. Rebuild config and reload sing-box anyway? Open connections will drop briefly.',
  '仍然应用': 'Apply anyway',
  '+ 添加节点「{name}」（端口 {port}）': '+ Add node “{name}” (port {port})',
  '- 删除节点「{name}」': '- Delete node “{name}”',
  '~ 重置凭证「{name}」': '~ Reset credentials “{name}”',
  '~ 更换订阅链接': '~ Rotate subscription link',

  // Status rail & Home
  '运行状态': 'Core status',
  '运行中': 'Running',
  '已停止': 'Stopped',
  '未运行': 'Not running',
  '启动中': 'Starting',
  '失败': 'Failed',
  '未知': 'Unknown',
  '节点 {up}/{total} 在线': '{up}/{total} nodes online',
  '还没有节点': 'No nodes yet',
  '已运行 {d} 天 {h} 小时': 'Up {d}d {h}h',
  '已运行 {h} 小时 {m} 分钟': 'Up {h}h {m}m',
  '已运行 {m} 分钟': 'Up {m} min',
  '流量': 'Traffic',
  '累计流量': 'Total traffic',
  '最近 15 秒的平均速度': 'Average speed over the last 15 seconds',
  '版本': 'Versions',
  '内核': 'Core',
  '面板': 'Panel',
  '没有找到有效的 HTTPS 证书，客户端可能无法连接或更新订阅':
    'No valid HTTPS certificate detected; clients may fail to connect or update subscriptions',
  '证书已过期，客户端无法连接或更新订阅':
    'Certificate has expired; clients cannot connect or update subscriptions',
  '证书将于 {n} 天后过期，请检查 sing-box 自动续期状态':
    'Certificate expires in {n} days; check sing-box automatic renewal status',
  '证书将于 {n} 天后过期，请及时更换手动证书':
    'Certificate expires in {n} days; replace the manual certificate soon',
  '查看详情': 'Inspect',

  // Subscription & Host Info
  '订阅链接': 'Subscription',
  'sing-box 1.14 原生配置': 'sing-box 1.14 native',
  '复制链接': 'Copy URL',
  '已复制': 'Copied',
  '二维码': 'QR code',
  '更换链接': 'Rotate URL',
  '更换中…': 'Rotating…',
  '查看配置': 'View JSON',
  '服务端配置': 'Server config',
  '导入 sing-box 客户端（SFA / SFI / SFM 等）即可使用':
    'Import into sing-box clients (SFA / SFI / SFM) to connect',
  '本地客户端备份：': 'Local client backup:',
  '点击显示或隐藏链接': 'Click to reveal or hide URL',
  '确定更换订阅链接？需点击顶部「应用配置」后新链接才会生效（应用后旧链接立即失效）。':
    'Rotate the subscription URL? The new link activates after clicking “Apply config” at the top (old link stops working then).',
  '确认更换': 'Rotate',
  '订阅二维码': 'Subscription QR code',
  '使用 sing-box 客户端扫码导入订阅': 'Scan with a sing-box client to import',
  '服务器信息': 'Server info',
  '双栈 IPv4 / IPv6': 'Dual-stack IPv4 / IPv6',
  '纯 IPv6': 'IPv6 only',
  '系统运行': 'System uptime',
  '{d} 天 {h} 小时': '{d}d {h}h',
  '{h} 小时 {m} 分钟': '{h}h {m}m',
  '{m} 分钟': '{m} min',

  // Nodes page
  '入站节点': 'Inbound nodes',
  '当前生效的节点数': 'Nodes active in running config',
  '待应用': 'Pending',
  '待删除': 'Pending delete',
  '复制全部配置': 'Copy all outbounds',
  '已复制全部': 'All copied',
  '添加节点': 'Add node',
  '暂无入站节点，点击右上角「添加节点」创建第一个代理入口。':
    'No inbound nodes yet. Click “Add node” to create your first proxy.',
  '端口': 'Port',
  '点顶部「应用配置」后删除': 'Removed after clicking Apply config',
  '复制配置': 'Copy JSON',
  '重置密码': 'Reset credentials',
  '重置中…': 'Resetting…',
  '删除': 'Delete',
  '删除中…': 'Deleting…',
  '节点还没有生效，请先点顶部「应用配置」再复制':
    'This node is not live yet. Click “Apply config” at the top first.',
  '有节点还没有生效，请先点顶部「应用配置」再复制':
    'Some nodes are not live yet. Click “Apply config” at the top first.',
  '节点二维码': 'Node QR code',
  '扫码导入 {name} ({proto})': 'Scan to import {name} ({proto})',
  '确定重置节点「{name}」的凭证？点顶部「应用配置」后生效，客户端需要重新更新订阅。':
    'Reset credentials for “{name}”? Takes effect after clicking “Apply config”; clients must refresh their subscription.',
  '确认重置': 'Reset',
  '删除节点': 'Delete node',
  '确定删除节点「{name}」？点顶部「应用配置」后生效。':
    'Delete node “{name}”? Takes effect after clicking “Apply config”.',
  '确认删除': 'Delete',

  // Add node modal
  '协议类型': 'Protocol',
  '节点名称': 'Node name',
  '监听端口': 'Listen port',
  '留空随机端口': 'Blank for random (20000–39999)',
  '默认 {name}': 'Default: {name}',
  '拥塞控制': 'Congestion control',
  'bbr（默认）': 'bbr (default)',
  '正在添加…': 'Adding…',
  '添加入站节点': 'Add inbound node',
  '高速 QUIC / UDP 协议，默认标准 HTTP/3 伪装，无需混淆':
    'High-speed QUIC/UDP protocol over standard HTTP/3 without obfs',
  '低延迟 QUIC / UDP 协议，原生 UDP 转发，关闭 0-RTT 重放风险':
    'Low-latency QUIC/UDP protocol with native UDP relay and 0-RTT disabled',
  '新一代 TCP TLS 协议，内置随机填充方案与客户端指纹伪装':
    'Modern TCP TLS protocol with randomized padding and uTLS fingerprint',
  '复用本机证书，同时支持 HTTP/2（TCP）与 HTTP/3（QUIC），高隐蔽流量特征':
    'Reuses the server certificate over HTTP/2 (TCP) and HTTP/3 (QUIC) with Chrome-like traffic',
  'sing-box 1.14 原生 Snell v6 协议，预共享密钥加密并启用默认流量整形':
    'Native sing-box 1.14 Snell v6 protocol with PSK encryption and default traffic shaping',
  '外层借用真实大站 TLS 握手伪装，内部自动配对本地 Shadowsocks（aes-256-gcm）':
    'Camouflages TLS handshake with a real public SNI and pairs an internal Shadowsocks (aes-256-gcm) detour automatically',
  '标准 TLS + WebSocket 传输，支持套 Cloudflare 等 CDN 中转':
    'Standard TLS + WebSocket transport compatible with Cloudflare and other CDNs',
  '基础 HTTP / SOCKS5 混合代理，带随机账号密码，不含 TLS 加密':
    'Plain HTTP / SOCKS5 mixed proxy with random credentials and no TLS',
  '握手伪装域名（SNI，可选）': 'Handshake SNI (optional)',
  '留空随机（如 www.microsoft.com）': 'Blank for random (e.g. www.microsoft.com)',
  'CDN / WS Host（可选）': 'CDN / WS Host (optional)',
  '留空默认使用面板域名': 'Blank to use panel domain',
  'WebSocket 路径（可选）': 'WebSocket path (optional)',
  '留空自动生成随机路径': 'Blank for random path',

  // Certificates page
  'HTTPS 证书状态': 'HTTPS certificate status',
  '有效': 'Valid',
  '即将过期': 'Expiring soon',
  '未检测到证书': 'Missing',
  'IP 地址': 'IP address',
  '域名': 'Domain',
  '当前模式': 'Mode',
  '颁发者': 'Issuer',
  '过期时间': 'Expires',
  '剩余天数': 'Remaining',
  '{n} 天': '{n} days',
  'IP 证书': 'IP cert',
  '端口模式': 'Port mode',
  'Cloudflare DNS': 'Cloudflare DNS',
  'IP 证书（HTTP-01）': 'IP certificate (HTTP-01)',
  '端口模式（HTTP-01）': 'Port mode (HTTP-01)',
  'Cloudflare DNS（DNS-01）': 'Cloudflare DNS (DNS-01)',
  '手动证书': 'Manual certificate',
  '当前': 'Active',
  '切换证书模式': 'Switch certificate mode',
  'Cloudflare API Token': 'Cloudflare API Token',
  '输入具有 Zone DNS Edit 权限的 API Token': 'Enter an API Token with Zone DNS Edit permission',
  '仅修改 Cloudflare API Token 不会重新签发证书，仅更新后续自动续期所用凭证。':
    'Updating only the Cloudflare API Token does not re-issue a certificate; it updates credentials for future renewals.',
  '当前绑定的是域名；如需改为 IP 证书，请使用下方「更换域名 / 切换 IP」。':
    'Currently bound to a domain. Use “Change domain / Switch IP” below to switch to an IP certificate.',
  '当前绑定的是 IP 地址；如需切换到域名证书模式，请使用下方「更换域名 / 切换 IP」。':
    'Currently bound to an IP address. Use “Change domain / Switch IP” below to switch to a domain certificate.',
  '正在签发并验证证书… 已耗时 {s} 秒': 'Issuing and verifying certificate… {s}s elapsed',
  '处理中…': 'Working…',
  '更新 Cloudflare API Token': 'Update Cloudflare API Token',
  '校验并启用手动证书': 'Verify & enable manual cert',
  '切换模式并签发证书': 'Switch mode & issue cert',
  '{mode}说明': '{mode} guide',
  '直接使用服务器公网 IP 向 Let’s Encrypt 申请 shortlived 短期证书（有效期约 6 天），无需购买域名。':
    'Requests a Let’s Encrypt shortlived IP certificate (~6-day validity) directly for this server’s public IP — no domain required.',
  '请确保云服务器安全组放行 TCP 80 端口且未被其他程序占用，sing-box 将全自动完成签发与续期。':
    'Ensure TCP port 80 is open in your cloud firewall and free; sing-box handles issuance and renewal automatically.',
  '通过 HTTP-01 验证单域名所有权（不支持 *.example.com 泛域名），证书有效期 90 天并自动续期。':
    'Validates a single domain via HTTP-01 (no *.example.com wildcards); 90-day validity with automatic renewal.',
  '切换前请先将域名的 A / AAAA 记录解析到本机公网 IP，关闭 CDN 代理小云朵，并保持 TCP 80 放行。':
    'Point the domain A/AAAA record to this server, turn off CDN proxying, and keep TCP port 80 open before switching.',
  '通过 Cloudflare DNS-01 接口自动验证域名，无需开放 80 端口，支持泛域名（*.example.com）及开启 CDN 代理的域名。':
    'Validates via Cloudflare DNS-01 without needing port 80; supports wildcards (*.example.com) and proxied CDN domains.',
  '登录 Cloudflare 控制台 → My Profile → API Tokens → Create Token':
    'Open Cloudflare Dashboard → My Profile → API Tokens → Create Token',
  '选择「Edit zone DNS」模板，Zone Resources 指定目标域名':
    'Pick the “Edit zone DNS” template and select your domain under Zone Resources',
  '复制生成的 Token 填入左侧输入框，保存前会自动校验权限':
    'Paste the token on the left; permissions are verified automatically before saving',
  '请确保证书包含完整证书链、未过期，且与当前域名或 IP 匹配；更换新域名时可将新文件先放到 /etc/singgate/certs.new/。':
    'Ensure the cert includes the full chain, is unexpired, and matches the host; when changing domains, stage new files in /etc/singgate/certs.new/.',
  '证书由 sing-box 内核内置 ACME（certificate_providers）自动签发与续期，管理面板每 30 秒自动热加载最新证书，无需重启面板。':
    'Certificates are issued and renewed automatically by sing-box ACME (certificate_providers). The panel hot-reloads renewed certificates every 30s without restarting.',
  '当前为手动证书模式，不会自动续期。替换 /etc/singgate/certs/ 下的 fullchain.pem 与 privkey.pem 后面板将自动加载。':
    'Manual certificate mode does not auto-renew. Replace fullchain.pem and privkey.pem in /etc/singgate/certs/ and the panel will pick them up automatically.',
  '上次证书签发失败（累计 {n} 次）': 'Last certificate issuance failed ({n} attempts)',
  '新证书已生效，请使用新地址访问面板': 'New certificate is active — open the panel at its new URL',
  '打开新面板地址': 'Open new panel URL',
  '更换域名 / 切换 IP 与域名': 'Change domain / Switch IP & domain',
  '目标证书模式': 'Target certificate mode',
  '目标公网 IP': 'Target public IP',
  '目标域名': 'Target domain',
  '输入服务器公网 IP': 'Enter server public IP',
  '例如 node.example.com 或 *.example.com': 'e.g. node.example.com or *.example.com',
  '例如 node.example.com': 'e.g. node.example.com',
  '留空复用已保存的 Token': 'Blank to reuse saved token',
  '输入 Cloudflare API Token': 'Enter Cloudflare API Token',
  '开始更换': 'Change now',
  '存在未应用的节点草稿，请先点击顶部「应用配置」或「丢弃草稿」后再更换域名。':
    'Unapplied node drafts exist. Apply or discard them at the top before changing the domain.',
  '正在为新目标签发证书（若失败将自动回滚）… 已耗时 {s} 秒':
    'Issuing certificate for the new target (auto-rollback on failure)… {s}s elapsed',
  '会先获取并校验新证书（失败则原配置零变动）；成功后节点将重置为 1 个默认 Hysteria2 并更换订阅链接，面板密码与端口保持不变。':
    'Obtains and verifies the new certificate first (nothing changes on failure). On success, nodes reset to 1 default Hysteria2 and the subscription URL rotates; panel password and port stay unchanged.',
  '请输入目标域名或公网 IP': 'Enter the target domain or public IP',
  '确认更换域名与证书': 'Confirm domain & certificate change',
  '将尝试为「{target}」获取新证书（{mode}）。若失败，现有配置保持不变；若成功，节点将重置为 1 个默认 Hysteria2 节点并更换订阅链接（保留面板密码与端口）。':
    'Issue a new certificate for “{target}” ({mode}). If it fails, nothing changes. On success, nodes reset to 1 default Hysteria2 node and the subscription URL rotates (panel password and port stay unchanged).',

  // Settings page
  '修改面板密码': 'Change panel password',
  '更新管理员账号 admin 的登录密码，修改后当前会话保持有效':
    'Update the admin password; your current browser session stays signed in',
  '修改': 'Change',
  '当前密码': 'Current password',
  '请输入当前密码': 'Enter current password',
  '新密码': 'New password',
  '请输入新密码（至少 8 位）': 'At least 8 characters',
  '确认新密码': 'Confirm new password',
  '请再次输入新密码': 'Re-enter new password',
  '保存中…': 'Saving…',
  '确认修改': 'Save password',
  '外观皮肤': 'Appearance',
  '仅改变面板外观，保存在当前浏览器': 'Stored locally in this browser',
  '默认': 'Light',
  '深色': 'Dark',
  '界面语言': 'Display language',
  '切换面板显示语言，保存在当前浏览器': 'Switch panel display language for this browser',

  // Settings & maintenance (v0.03)
  '面向新手的一键 sing-box 代理服务端': 'One-click sing-box proxy server for beginners',
  '返回设置': 'Back to Settings',
  '更新日志': 'Changelog',
  '最近的重要更新': 'Recent important changes',
  '当前版本': 'Current',
  '鸣谢': 'Credits',
  '建立在这些开源项目之上': 'Built on these open-source projects',
  'SingGate 的代理内核：入站、出站、分流与 HTTPS 证书都由它运行': 'The proxy core of SingGate: it runs the inbounds, outbounds, routing and HTTPS certificates',
  '自动更新': 'Auto update',
  '打开后每周自动更新面板，同时更新 sing-box 内核': 'Updates the panel and the sing-box core once a week',
  '内核版本': 'Core version',
  '有新版本 {v}': '{v} available',
  '更新时连接会短暂中断': 'Connections drop briefly during the update',
  '更新内核中…': 'Updating core…',
  '更新内核': 'Update core',
  '关于 SingGate': 'About SingGate',
  '关于': 'About',
  '面板正在重启，请稍候……': 'The panel is restarting, please wait…',
  '面板已升级到 v{v}，但 sing-box 内核这次没有更新成功，可以稍后在首页单独更新内核': 'The panel was upgraded to v{v}, but the sing-box core was not updated this time; you can update the core from the home page later',
  '升级成功！当前版本 v{v}，即将刷新页面': 'Upgrade complete! Now on v{v}; reloading the page',
  '升级失败': 'Upgrade failed',
  '升级超时，正在刷新页面……': 'The upgrade timed out; reloading the page…',
  '检查更新': 'Check for updates',
  '检测到新版本 v{latest}（当前版本 v{current}），是否立即升级？': 'Version v{latest} is available (current v{current}). Upgrade now?',
  '立即升级': 'Upgrade now',
  '更新内核等待超时，请刷新页面查看内核版本状态': 'The core update is taking too long; refresh the page to check the core version',
  '将下载最新的 sing-box 内核并重启。重启时所有连接会中断几秒钟，客户端会自动重连。': 'Downloads the latest sing-box core and restarts it. All connections drop for a few seconds; clients reconnect automatically.',
  '确认更新': 'Update',
  '升级中…': 'Upgrading…',
  '检查中…': 'Checking…',

  // Dialogs & generic
  '确认操作': 'Confirm',
  '取消': 'Cancel',
  '确认': 'Confirm',
  '关闭': 'Close',
  '详情': 'Details',
  '收起': 'Hide',
  '上一个操作还在进行，请稍候': 'Another operation is still running; please wait.',
  '网络请求失败，请检查面板连接状态': 'Network request failed; check panel connectivity.',
  '请求超时，请稍后刷新查看状态': 'Request timed out; refresh to check the latest status.',
  '操作成功': 'Done',
  '操作失败': 'Operation failed',
}

// Structured backend API codes (`internal/panel/errors.go`) translated cleanly in both zh and en.
export const API_MESSAGES: Record<string, { zh: string; en: string }> = {
  ok: { zh: '操作成功', en: 'Done' },
  bad_request: { zh: '请求格式无效', en: 'Invalid request payload' },
  body_too_large: { zh: '请求体过大', en: 'Request body is too large' },
  session_expired: { zh: '登录会话已过期，请重新登录', en: 'Session expired. Please sign in again.' },
  csrf_invalid: { zh: '会话校验失败，请刷新页面重试', en: 'CSRF check failed. Refresh the page and retry.' },
  rate_limited: { zh: '尝试次数过多，请 10 分钟后再试', en: 'Too many failed attempts. Try again in 10 minutes.' },
  invalid_credentials: { zh: '用户名或密码错误', en: 'Incorrect username or password.' },
  invalid_protocol: { zh: '不支持的协议类型', en: 'Unsupported protocol type' },
  invalid_port: { zh: '端口无效（需在 1–65535 之间）', en: 'Invalid port (must be between 1 and 65535)' },
  port_in_use: { zh: '端口 {port} 已被占用，请更换端口', en: 'Port {port} is already in use; choose another port' },
  no_free_port: { zh: '没有可用的随机端口，请手动指定', en: 'No free random port available; specify one manually' },
  invalid_node_name: { zh: '节点名称仅限 1–48 位字母、数字及 . _ -', en: 'Node name must be 1–48 letters, digits, or . _ -' },
  reserved_node_name: { zh: '「{name}」是内核保留名称，请换一个', en: '“{name}” is a reserved name; choose another one' },
  duplicate_node_name: { zh: '节点名称「{name}」已存在', en: 'Node name “{name}” already exists' },
  invalid_sni: { zh: '握手伪装域名（SNI）格式无效', en: 'Invalid handshake SNI domain' },
  invalid_ws_host: { zh: 'CDN / WS Host 格式无效', en: 'Invalid CDN / WS Host' },
  invalid_ws_path: { zh: 'WebSocket 路径格式无效（请以 / 开头且不含空格）', en: 'Invalid WebSocket path (start with / and no spaces)' },
  inbound_not_found: { zh: '入站节点不存在', en: 'Inbound node not found' },
  inbound_added: {
    zh: '已添加 {kind} 节点「{name}」（端口 {port}），请点顶部「应用配置」生效',
    en: 'Added {kind} node “{name}” (port {port}). Click “Apply config” at the top to activate.',
  },
  inbound_deleted: {
    zh: '已标记删除节点「{name}」，请点顶部「应用配置」生效',
    en: 'Marked node “{name}” for deletion. Click “Apply config” at the top to activate.',
  },
  inbound_reset: {
    zh: '已重置节点「{name}」凭证，请点顶部「应用配置」生效',
    en: 'Credentials reset for “{name}”. Click “Apply config” at the top to activate.',
  },
  config_applied: {
    zh: '配置已生效，sing-box 与客户端订阅已同步更新',
    en: 'Config applied; sing-box and client subscription are now updated.',
  },
  config_check_failed: {
    zh: '配置未通过 sing-box 校验，已保留原配置',
    en: 'Config failed sing-box validation; previous config kept.',
  },
  core_reload_failed: {
    zh: 'sing-box 重载失败，已自动回滚到原配置',
    en: 'Failed to reload sing-box; rolled back to previous config.',
  },
  draft_discarded: { zh: '已丢弃所有待应用草稿', en: 'Discarded all pending drafts.' },
  sub_reset_pending: {
    zh: '已生成新订阅链接草稿，请点顶部「应用配置」生效（应用后旧链接失效）',
    en: 'New subscription URL staged. Click “Apply config” to activate (old link will stop working).',
  },
  wrong_current_password: { zh: '当前密码错误', en: 'Current password is incorrect' },
  password_too_short: { zh: '新密码长度至少 8 位', en: 'New password must be at least 8 characters' },
  password_mismatch: { zh: '两次输入的新密码不一致', en: 'The two new passwords do not match' },
  password_changed: { zh: '面板密码已修改，其他登录会话已退出', en: 'Password updated; other sessions have been signed out.' },
  custom_invalid: { zh: '无法确认配置。请检查 JSON、受保护字段、草稿及后台任务，必要时重新载入线上配置。', en: 'Could not confirm configuration. Check JSON, protected fields, drafts and running tasks. Reload the live configuration if needed.' },
  custom_restore_failed: { zh: '自动回滚失败，请立即检查服务和配置文件。', en: 'Automatic rollback failed. Inspect the service and configuration immediately.' },
  peer_failed: { zh: '集群操作失败', en: 'Cluster operation failed' },
  custom_locked: { zh: '请先退出自定义服务端模式', en: 'Exit custom server mode first.' },
  invalid_routing: { zh: '分流配置无效', en: 'Invalid routing policy' },
  invalid_import: { zh: '导入失败', en: 'Import failed' },
  internal_error: { zh: '服务器内部错误，请查看服务日志', en: 'Internal server error; check service logs.' },
  cert_task_running: { zh: '已有证书任务正在进行，请稍候', en: 'Another certificate task is already running; please wait.' },
  cert_task_started: { zh: '已开始签发并验证证书，请稍候…', en: 'Certificate issuance started; please wait…' },
  cert_mode_invalid: { zh: '不支持的证书模式', en: 'Unsupported certificate mode' },
  cert_mode_unchanged: { zh: '当前已是该证书模式，无需切换', en: 'Already using this certificate mode.' },
  cert_use_domain_change: { zh: '当前绑定的是域名，请使用「更换域名 / 切换 IP」改为 IP 证书', en: 'Currently bound to a domain; use “Change domain / Switch IP” to switch to an IP cert.' },
  cert_port_needs_domain: { zh: '端口模式仅支持域名，请使用下方更换域名功能', en: 'Port mode requires a domain; use the domain change form below.' },
  cert_ip_no_dns: { zh: 'IP 地址不支持 DNS-01 证书模式', en: 'IP addresses cannot use DNS-01 mode.' },
  cert_wildcard_needs_dns: { zh: '泛域名 *.xxx 仅支持 Cloudflare DNS 或手动证书模式', en: 'Wildcard domains (*.xxx) require Cloudflare DNS or Manual mode.' },
  cert_cf_token_required: { zh: '请输入 Cloudflare API Token', en: 'Cloudflare API Token is required' },
  cert_cf_token_invalid: { zh: 'Cloudflare API Token 格式无效', en: 'Invalid Cloudflare API Token format' },
  cert_cf_token_bad: { zh: 'Cloudflare API Token 校验未通过，请确认未过期且具有 Zone DNS Edit 权限', en: 'Cloudflare API Token was rejected; check expiry and Zone DNS Edit permission.' },
  cert_cf_zone_missing: { zh: '该 Token 无法访问目标域名的 Cloudflare Zone，请检查 Zone 权限范围', en: 'This Token cannot access the Cloudflare Zone for the target domain.' },
  cert_cf_api_unreachable: { zh: '无法连接 Cloudflare API，请检查服务器外网连通性', en: 'Could not reach the Cloudflare API; check server network connectivity.' },
  cert_cf_token_unchanged: { zh: 'Cloudflare API Token 未发生变化', en: 'Cloudflare API Token is unchanged.' },
  cert_cf_token_updated: { zh: 'Cloudflare API Token 已更新（未重新签发证书，将用于后续自动续期）', en: 'Cloudflare API Token updated (no re-issue; will be used for future renewals).' },
  cert_not_dns_mode: { zh: '当前不是 Cloudflare DNS 模式，无法单独更新 Token', en: 'Not in Cloudflare DNS mode; cannot update token.' },
  cert_manual_invalid: { zh: '手动证书无效、已过期或与当前域名不匹配', en: 'Manual certificate is missing, expired, or does not match the target host.' },
  cert_manual_loaded: { zh: '已校验并启用手动证书', en: 'Manual certificate verified and enabled.' },
  cert_switched: { zh: '证书模式切换完成，新证书已生效', en: 'Certificate mode switched; new certificate is active.' },
  cert_domain_invalid: { zh: '目标域名或公网 IP 格式无效', en: 'Invalid target domain or public IP.' },
  cert_domain_unchanged: { zh: '目标域名与证书模式未变化', en: 'Target domain and certificate mode are unchanged.' },
  cert_dns_mismatch: { zh: '域名 {domain} 未解析到本机公网 IP，请先修改 DNS 记录并关闭 CDN 代理', en: 'Domain {domain} does not resolve to this server’s IP; update DNS and disable CDN proxy first.' },
  cert_port80_busy: { zh: 'TCP 80 端口已被其他程序占用，无法执行 HTTP-01 验证', en: 'TCP port 80 is in use by another process; cannot run HTTP-01 validation.' },
  cert_port80_unreachable: { zh: 'ACME 验证无法访问本机 TCP 80 端口，请检查云防火墙放行规则', en: 'ACME validation could not reach TCP port 80; check your cloud firewall.' },
  cert_rate_limited: { zh: 'Let’s Encrypt 签发频率受限，请稍后再试', en: 'Let’s Encrypt rate limit reached; please try again later.' },
  cert_dns_issue_failed: { zh: 'Cloudflare DNS-01 签发失败，已自动回滚到原配置', en: 'Cloudflare DNS-01 issuance failed; rolled back to previous config.' },
  cert_issue_failed: { zh: '证书签发失败，已自动回滚到原配置', en: 'Certificate issuance failed; rolled back to previous config.' },
  cert_pending_drafts: { zh: '存在未应用的草稿，请先应用或丢弃后再更换域名', en: 'Unapplied drafts exist; apply or discard them before changing domain.' },
  cert_domain_changed: { zh: '已切换到「{domain}」，节点与订阅链接已更新，请访问新面板地址', en: 'Switched to “{domain}”. Nodes and subscription link regenerated — open the new panel URL.' },
  settings_saved: { zh: '设置已保存', en: 'Settings saved.' },
  update_check_failed: { zh: '检查更新失败：无法连接 GitHub 获取最新版本', en: 'Update check failed: cannot reach GitHub for the latest version.' },
  panel_up_to_date: { zh: '已是最新版本 v{current}', en: 'Already the latest version (v{current}).' },
  panel_update_available: { zh: '检测到新版本 v{latest}（当前 v{current}）', en: 'Version v{latest} is available (current v{current}).' },
  panel_asset_missing: { zh: 'GitHub 版本 {version} 中没有适合 {arch} 的 SingGate 文件', en: 'Release {version} has no SingGate build for {arch}.' },
  upgrade_started: { zh: '已开始升级，面板会自动重启，请稍候…', en: 'Upgrade started; the panel restarts by itself, please wait…' },
  upgrade_running: { zh: '已有升级任务正在进行，请稍候', en: 'An upgrade is already running; please wait.' },
  upgrade_start_failed: { zh: '无法启动升级任务', en: 'Could not start the upgrade.' },
  core_update_started: { zh: '正在后台检查并更新 sing-box 内核，请稍候…', en: 'Checking and updating the sing-box core in the background…' },
  core_update_running: { zh: 'sing-box 内核更新正在进行中，请稍候', en: 'A sing-box core update is already running; please wait.' },
  core_update_failed: { zh: '更新内核失败', en: 'Core update failed.' },
  core_up_to_date: { zh: '已是最新版本 {version}，无需更新', en: 'Already the latest version ({version}); nothing to update.' },
  core_updated: { zh: 'sing-box 内核已从 {from} 更新至 {to} 并重启生效', en: 'sing-box core updated from {from} to {to} and restarted.' },
  core_asset_missing: { zh: 'GitHub 版本 {version} 中没有适合 {arch} 的 sing-box 内核文件', en: 'Release {version} has no sing-box build for {arch}.' },
  core_download_failed: { zh: '下载内核文件失败，请稍后重试', en: 'Downloading the core failed; try again later.' },
  core_binary_broken: { zh: '下载的 sing-box 内核无法在本机运行，已保留原内核', en: 'The downloaded sing-box core does not run on this server; kept the current core.' },
  core_too_old: { zh: '最新 sing-box 版本 {version} 低于所需的 {min}', en: 'The latest sing-box ({version}) is below the required {min}.' },
  core_config_check_failed: { zh: '配置校验失败（sing-box check），已保留原内核', en: 'Config check failed (sing-box check); kept the current core.' },
  core_restart_failed: { zh: '重启 sing-box 失败，已恢复原内核', en: 'Restarting sing-box failed; restored the previous core.' },
}

export function loadSavedLang(fallback: LangCode = 'zh'): LangCode {
  try {
    const v = localStorage.getItem(STORAGE_KEY)
    if (v === 'zh' || v === 'en') return v
  } catch {}
  return fallback
}

export function saveLang(lang: LangCode): void {
  try {
    localStorage.setItem(STORAGE_KEY, lang)
  } catch {}
  document.documentElement.lang = lang === 'en' ? 'en' : 'zh-CN'
}

function interpolate(tpl: string, params?: Record<string, string | number>): string {
  if (!params) return tpl
  return tpl.replace(/\{(\w+)\}/g, (_, k) => (params[k] !== undefined ? String(params[k]) : `{${k}}`))
}

export function translate(lang: LangCode, zhKey: string, params?: Record<string, string | number>): string {
  const base = lang === 'en' ? (EN_UI[zhKey] ?? zhKey) : zhKey
  return interpolate(base, params)
}

export function translateCode(lang: LangCode, code: string, params?: Record<string, string | number>): string {
  const entry = API_MESSAGES[code]
  if (!entry) return translate(lang, code, params)
  return interpolate(lang === 'en' ? entry.en : entry.zh, params)
}
