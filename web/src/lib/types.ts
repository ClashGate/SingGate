export type CertMode = 'ip' | 'port' | 'dns' | 'cf-origin' | 'manual'
export type ProtocolKind =
  | 'hysteria2'
  | 'tuic'
  | 'anytls'
  | 'vless-reality'
  | 'naive'
  | 'snell'
  | 'shadowtls'
  | 'vmess-httpupgrade'
  | 'vmess-ws'
  | 'shadowsocks'
  | 'mixed'
  | 'masque'
  | 'http'
  | 'ikev2'
  | 'sstp'
  | 'wireguard'
  | 'openvpn'
  | 'cloudflared'
  | 'tailscale'
export type TabKey = 'home' | 'cluster' | 'advanced' | 'routing' | 'outbounds' | 'nodes' | 'certs' | 'settings' | 'about'
export type ThemeMode = 'default' | 'dark' | 'liquid'
export type LangCode = 'zh' | 'en'

export interface PublicTailscaleSettings {
  enabled: boolean
  has_auth_key: boolean
  auth_key?: string
  control_url?: string
  hostname?: string
  advertise_exit_node: boolean
  advertise_routes?: string[]
  ssh_server: boolean
  derp_enabled: boolean
  derp_port?: number
  derp_stun_port?: number
}

export interface PublicSettings {
  cert_mode: CertMode
  manual_source?: { cert: string; key: string }
  domain: string
  server_ip: string
  tls_env: 'production' | 'staging'
  panel_port: number
  has_cf_token?: boolean
  auto_update?: boolean
  mcp_enabled?: boolean
  remote_control_enabled?: boolean
  node_name?: string
  node_name_set?: boolean
  custom_server_enabled?: boolean
  tailscale?: PublicTailscaleSettings
}

export interface DownloadSample {
  at: number
  rate: number
  seconds: number
}

export interface StatusView {
  download_history?: DownloadSample[]
  active: string
  live_total: number
  live_up: number
  inbound_total: number
  inbound_listening: number
  uptime_s: number | null
  traffic_up_bytes: number
  traffic_down_bytes: number
  traffic_total_bytes: number
  traffic_display: string
}

export interface CertInfo {
  present: boolean
  valid: boolean
  cert_path?: string
  key_path?: string
  issuer: string
  subject: string
  not_after: number
  expires: string
  days_left: number | null
  hours_left: number | null
  is_ip: boolean
  acme_port?: number
  renewal_due?: boolean
  renew_at?: number
  warn_days: number
  error?: string
}

export interface CertFailure {
  at: number
  mode: CertMode
  fails: number
  code: string
  detail?: string
}

export interface CertTaskStatus {
  ok: boolean
  running: boolean
  done: boolean
  elapsed: number
  action: string
  code: string
  params?: Record<string, string | number>
  detail?: string
  state?: ClientState
}

export interface HostInfo {
  ipv4?: string
  ipv6?: string
  ip_stack?: 'dual' | 'ipv4' | 'ipv6' | ''
  os_name?: string
  hostname?: string
  sys_uptime_s: number
}

export interface InboundView {
  id: string
  key: string
  name: string
  kind: ProtocolKind
  kind_label: string
  port: number
  congestion_control?: string
  bbr_profile?: string
  masquerade?: string
  username?: string
  password?: string
  uuid?: string
  psk?: string
  sni?: string
  inner_password?: string
  ws_host?: string
  ws_path?: string
  obfs?: string
  obfs_password?: string
  client_fingerprint?: string
  network?: string
  tunnel_token?: string
  tunnel_protocol?: string
  post_quantum?: boolean
  ts_auth_mode?: 'reuse' | 'custom' | 'login'
  ts_auth_key?: string
  public_key?: string
  clash_compatible: boolean
  listening: boolean
  pending_reload: boolean
  pending_delete: boolean
  can_reset_password: boolean
  share_uri: string
  outbound_json: string
  traffic_up_bytes: number
  traffic_down_bytes: number
  traffic_total_bytes: number
  traffic_display: string
}

export interface PendingItem {
  op: 'add' | 'delete' | 'reset-password' | 'reset-sub' | string
  kind: string
  name: string
  port?: number
}

export interface RuleSetPreset { category?: string; id: string; name: string; name_en: string; url: string }
export interface RouteGroup { name: string; all_exits?: boolean; members: string[]; matches: string[]; rule_sets?: string[] }
export interface Routing { groups?: RouteGroup[]; final?: string }
export interface ClientState {
  custom_active: boolean
  custom_revision?: string
  custom_server_enabled?: boolean
  manual_config?: boolean
  routing: Routing
  routing_revision: string
  routing_defaults: Routing
  client_routing: Routing & { disable_regional?: boolean }
  route_targets: string[]
  rule_set_presets?: RuleSetPreset[]
  sources: Array<{
    id: string
    name: string
    remote: boolean
    tags: string[]
    nodes: Array<{ tag: string; type: string; endpoint: string; share_uri?: string }>
  }>
  version: string
  core_version: string
  csrf: string
  default_lang: LangCode
  panel_url: string
  sub_url: string
  sub_import_url?: string
  clash_sub_url?: string
  clash_import_url?: string
  settings: PublicSettings
  status: StatusView
  cert: CertInfo
  renewal_failure?: { at: number; code: string; attempts: number; manual: boolean }
  cert_failure?: CertFailure | null
  host_info: HostInfo
  inbounds: InboundView[]
  all_nodes?: { endpoints?: unknown[]; outbounds?: unknown[] }
  imported_nodes?: ClusterImportedNode[]
  cluster_member_count?: number
  cluster_inventory?: ClusterMemberView[]
  masque?: MasqueState
  backup_failures?: string[]
  pending_count: number
  pending_items: PendingItem[]
  updates: UpdatesView
  repo_url: string
  zb_url?: string
  clash_api_secret?: string
}

export interface UpdateSlot {
  checked_at: number
  current: string
  latest: string
  has_update: boolean
}

export interface UpdatesView {
  channel: 'stable' | 'test'
  core: UpdateSlot
  panel: UpdateSlot
  upgrading: boolean
}

export interface UpgradeStatus {
  state: string
  rc: number
  started_at: number
  finished_at?: number
  from?: string
  version: string
  core_failed?: boolean
  stale?: boolean
  tail?: string
}

export interface SessionResponse {
  authenticated: boolean
  csrf?: string
  version: string
  core_version: string
  default_lang: LangCode
}

export interface MasqueState {
  status: 'idle' | 'pending' | 'ok' | 'error'
  name: string
  endpoint: string
  json?: string
  error?: string
}

export interface ClusterNodeSummary {
  kind_label?: string
  incompatible?: boolean
  clash_compatible?: boolean
  name: string
  protocol: string
  status: 'listening' | 'not-listening' | 'unknown'
  share_uri?: string
  outbounds?: Record<string, unknown>[]
}

export interface ClusterImportedNode {
  origin: string
  node_name: string
  tag: string
  protocol: string
  clash_compatible?: boolean
  share_uri?: string
}

export interface ClusterMemberView {
  product?: "clashgate" | "singgate"
  node_name?: string
  origin: string
  version?: string
  last?: number
  status: 'paired' | 'online' | 'unreachable'
  sharing: boolean
  relay_tag?: string
  inventory?: 'ok' | 'denied' | 'unreachable' | 'incompatible'
  nodes?: ClusterNodeSummary[]
}

export interface ClusterPendingView {
  origin: string
  status: 'redeem' | 'confirm' | 'pairing'
  expires: number
}

export interface ClusterView {
  pending_mesh?: number
  members: ClusterMemberView[]
  pending?: ClusterPendingView
  imported?: ClusterImportedNode[]
}

export interface ManualChoices {
  host: string
  hosts: string[] | null
  wildcards: string[] | null
}

export interface ManualCandidate {
  source: { cert: string; key: string }
  labels: string[]
}

export interface ApiResult {
  choices?: ManualChoices
  fingerprint?: string
  need_pick?: boolean
  candidates?: ManualCandidate[]
  source?: { cert: string; key: string }
  same_source?: boolean
  mcp_token?: string
  remote_control_token?: string
  cluster?: ClusterView
  port_changes?: string[]
  invitation?: string
  url?: string
  custom?: { active: boolean; revision: string; document: string }
  nodes?: unknown[]
  ok: boolean
  running?: boolean
  code: string
  params?: Record<string, string | number>
  detail?: string
  csrf?: string
  state?: ClientState
  update_available?: boolean
}
