package panel

// Error and status codes returned in JSON API responses (`{ok, code, params, detail}`).
// Every code listed in AllMessageCodes MUST have both zh and en entries in web/src/lib/i18n.ts
// (verified by web/scripts/check-i18n.mjs and Go tests).
const (
	CodeMeshVersion        = "mesh_version"
	CodeMeshAlready        = "mesh_already"
	CodeOK                 = "ok"
	CodeBadRequest         = "bad_request"
	CodeBodyTooLarge       = "body_too_large"
	CodeUnauthorized       = "session_expired"
	CodeCSRFInvalid        = "csrf_invalid"
	CodeRateLimited        = "rate_limited"
	CodeInvalidCredentials = "invalid_credentials"
	CodeInvalidProtocol    = "invalid_protocol"
	CodeInvalidPort        = "invalid_port"
	CodePortInUse          = "port_in_use"
	CodeNoFreePort         = "no_free_port"
	CodeInvalidNodeName    = "invalid_node_name"
	CodeReservedNodeName   = "reserved_node_name"
	CodeDuplicateNodeName  = "duplicate_node_name"
	CodeInvalidSNI         = "invalid_sni"
	CodeInvalidWSHost      = "invalid_ws_host"
	CodeInvalidWSPath      = "invalid_ws_path"
	CodeInvalidCredential  = "invalid_credential"
	CodeInvalidUUID        = "invalid_uuid"
	CodeInvalidUsername    = "invalid_username"
	CodeInvalidObfs        = "invalid_obfs"
	CodeInvalidBBRProfile  = "invalid_bbr_profile"
	CodeInvalidMasquerade  = "invalid_masquerade"
	CodeInvalidFingerprint = "invalid_fingerprint"
	CodeInboundNotFound    = "inbound_not_found"
	CodeInboundAdded       = "inbound_added"
	CodeInboundEdited      = "inbound_edited"
	CodeInboundDeleted     = "inbound_deleted"
	CodeInboundReset       = "inbound_reset"
	CodeInventoryPartial   = "inventory_partial"
	CodeInboundsRefreshed  = "inbounds_refreshed"
	CodeSchemaFailed       = "schema_failed"
	CodeConfigApplied      = "config_applied"
	CodeConfigCheckFailed  = "config_check_failed"
	CodeCoreReloadFailed   = "core_reload_failed"
	CodeDraftDiscarded     = "draft_discarded"
	CodeSubResetPending    = "sub_reset_pending"
	CodeWrongCurrentPass   = "wrong_current_password"
	CodePasswordTooShort   = "password_too_short"
	CodePasswordMismatch   = "password_mismatch"
	CodePasswordChanged    = "password_changed"
	CodePeerFailed         = "peer_failed"
	CodeCustomStale        = "custom_stale"
	CodeCustomInvalid      = "custom_invalid"
	CodeCustomRestore      = "custom_restore_failed"
	CodeCustomLocked       = "custom_locked"
	CodeRoutingChanged     = "routing_changed"
	CodeRuleFetchFailed    = "rule_fetch_failed"
	CodeInvalidRouting     = "invalid_routing"
	CodeInvalidImport      = "invalid_import"
	CodeSourceFetchFailed  = "source_fetch_failed"
	CodeInternalError      = "internal_error"

	CodeImportClientInvalid     = "import_client_invalid"
	CodeBackupVersionMismatch   = "backup_version_mismatch"
	CodeBackupNodeConflict      = "backup_node_conflict"
	CodeOutboundRoutingConflict = "outbound_routing_conflict"
	CodeBackupInvalid           = "backup_invalid"
	CodeBackupPendingDrafts     = "backup_pending_drafts"

	// Certificate management codes (v0.02)
	CodeCertTaskRunning       = "cert_task_running"
	CodeRenewed               = "cert_renewed"
	CodeRenewError            = "cert_renew_error"
	CodeRenewTimeout          = "cert_renew_timeout"
	CodeRenewBusy             = "cert_renew_busy"
	CodeRenewNotDue           = "cert_renew_not_due"
	CodeRenewApply            = "cert_renew_apply"
	CodeRenewDNS              = "cert_renew_dns"
	CodeCertTaskStarted       = "cert_task_started"
	CodeCertModeInvalid       = "cert_mode_invalid"
	CodeCertModeUnchanged     = "cert_mode_unchanged"
	CodeCertUseDomainChange   = "cert_use_domain_change"
	CodeCertPortNeedsDomain   = "cert_port_needs_domain"
	CodeCertIPNoDNS           = "cert_ip_no_dns"
	CodeCertWildcardNeedsDNS  = "cert_wildcard_needs_dns"
	CodeCertCFTokenRequired   = "cert_cf_token_required"
	CodeCertCFTokenInvalid    = "cert_cf_token_invalid"
	CodeCertCFTokenBad        = "cert_cf_token_bad"
	CodeCertCFZoneMissing     = "cert_cf_zone_missing"
	CodeCertCFAPIUnreachable  = "cert_cf_api_unreachable"
	CodeCertCFTokenUnchanged  = "cert_cf_token_unchanged"
	CodeCertCFTokenUpdated    = "cert_cf_token_updated"
	CodeCertNotDNSMode        = "cert_not_dns_mode"
	CodeManualPath            = "manual_path"
	CodeManualRead            = "manual_read"
	CodeManualValidity        = "manual_validity"
	CodeManualPair            = "manual_pair"
	CodeManualTarget          = "manual_target"
	CodeManualChanged         = "manual_changed"
	CodeCertManualInvalid     = "cert_manual_invalid"
	CodeCertManualLoaded      = "cert_manual_loaded"
	CodeCertSwitched          = "cert_switched"
	CodeCertDomainInvalid     = "cert_domain_invalid"
	CodeCertDomainUnchanged   = "cert_domain_unchanged"
	CodeCertDNSMismatch       = "cert_dns_mismatch"
	CodeCertPort80Busy        = "cert_port80_busy"
	CodeCertPort80Unreachable = "cert_port80_unreachable"
	CodeCertRateLimited       = "cert_rate_limited"
	CodeCertDNSIssueFailed    = "cert_dns_issue_failed"
	CodeCertIssueFailed       = "cert_issue_failed"
	CodeCertPendingDrafts     = "cert_pending_drafts"
	CodeCertDomainChanged     = "cert_domain_changed"

	// Settings and maintenance codes (v0.03)
	CodeSettingsSaved          = "settings_saved"
	CodeClusterNodeNameInvalid = "cluster_node_name_invalid"
	CodeUpdateCheckFailed      = "update_check_failed"
	CodePanelUpToDate          = "panel_up_to_date"
	CodePanelUpdateAvailable   = "panel_update_available"
	CodePanelAssetMissing      = "panel_asset_missing"
	CodeUpgradeStarted         = "upgrade_started"
	CodeUpgradeRunning         = "upgrade_running"
	CodeUpgradeStartFailed     = "upgrade_start_failed"
	CodeCoreUpdateStarted      = "core_update_started"
	CodeCoreUpdateRunning      = "core_update_running"
	CodeCoreUpdateFailed       = "core_update_failed"
	CodeCoreUpToDate           = "core_up_to_date"
	CodeCoreUpdated            = "core_updated"
	CodeCoreAssetMissing       = "core_asset_missing"
	CodeCoreDownloadFailed     = "core_download_failed"
	CodeCoreBinaryBroken       = "core_binary_broken"
	CodeCoreTooOld             = "core_too_old"
	CodeCoreConfigCheckFailed  = "core_config_check_failed"
	CodeInvalidNetwork         = "invalid_network"
	CodeInvalidTunnelToken     = "invalid_tunnel_token"
	CodeInvalidTunnelProtocol  = "invalid_tunnel_protocol"
	CodeInvalidTailscale       = "invalid_tailscale"
	CodeTailscaleNotEnabled    = "tailscale_not_enabled"
	CodeTailscaleKeyMissing    = "tailscale_key_missing"
	CodeCoreRestartFailed      = "core_restart_failed"
)

// AllMessageCodes enumerates every API message code for i18n parity verification.
var AllMessageCodes = []string{
	CodeOK,
	CodeBadRequest,
	CodeBodyTooLarge,
	CodeUnauthorized,
	CodeCSRFInvalid,
	CodeRateLimited,
	CodeInvalidCredentials,
	CodeInvalidProtocol,
	CodeInvalidPort,
	CodePortInUse,
	CodeNoFreePort,
	CodeInvalidNodeName,
	CodeReservedNodeName,
	CodeDuplicateNodeName,
	CodeInvalidSNI,
	CodeInvalidWSHost,
	CodeInvalidWSPath,
	CodeInvalidCredential,
	CodeInvalidUUID,
	CodeInvalidUsername,
	CodeInvalidObfs,
	CodeInvalidBBRProfile,
	CodeInvalidMasquerade,
	CodeInvalidFingerprint,
	CodeInvalidNetwork,
	CodeInvalidTunnelToken,
	CodeInvalidTunnelProtocol,
	CodeInvalidTailscale,
	CodeTailscaleNotEnabled,
	CodeTailscaleKeyMissing,
	CodeInboundNotFound,
	CodeInboundAdded,
	CodeInboundEdited,
	CodeInboundDeleted,
	CodeInboundReset,
	CodeInventoryPartial,
	CodeInboundsRefreshed,
	CodeSchemaFailed,
	CodeConfigApplied,
	CodeConfigCheckFailed,
	CodeCoreReloadFailed,
	CodeDraftDiscarded,
	CodeSubResetPending,
	CodeWrongCurrentPass,
	CodePasswordTooShort,
	CodePasswordMismatch,
	CodePasswordChanged,
	CodePeerFailed,
	CodeMeshAlready,
	CodeMeshVersion,
	CodeCustomInvalid, CodeCustomStale, CodeCustomRestore, CodeCustomLocked,
	CodeRoutingChanged,
	CodeRuleFetchFailed,
	CodeInvalidRouting,
	CodeInvalidImport,
	CodeImportClientInvalid, CodeBackupVersionMismatch, CodeBackupNodeConflict,
	CodeOutboundRoutingConflict,
	CodeBackupInvalid,
	CodeBackupPendingDrafts,
	CodeSourceFetchFailed,
	CodeInternalError,
	CodeCertTaskRunning,
	CodeRenewed,
	CodeRenewError,
	CodeRenewTimeout,
	CodeRenewBusy,
	CodeRenewNotDue,
	CodeRenewApply,
	CodeRenewDNS,
	CodeCertTaskStarted,
	CodeCertModeInvalid,
	CodeCertModeUnchanged,
	CodeCertUseDomainChange,
	CodeCertPortNeedsDomain,
	CodeCertIPNoDNS,
	CodeCertWildcardNeedsDNS,
	CodeCertCFTokenRequired,
	CodeCertCFTokenInvalid,
	CodeCertCFTokenBad,
	CodeCertCFZoneMissing,
	CodeCertCFAPIUnreachable,
	CodeCertCFTokenUnchanged,
	CodeCertCFTokenUpdated,
	CodeCertNotDNSMode,
	CodeManualPath,
	CodeManualRead,
	CodeManualValidity,
	CodeManualPair,
	CodeManualTarget,
	CodeManualChanged,
	CodeCertManualInvalid,
	CodeCertManualLoaded,
	CodeCertSwitched,
	CodeCertDomainInvalid,
	CodeCertDomainUnchanged,
	CodeCertDNSMismatch,
	CodeCertPort80Busy,
	CodeCertPort80Unreachable,
	CodeCertRateLimited,
	CodeCertDNSIssueFailed,
	CodeCertIssueFailed,
	CodeCertPendingDrafts,
	CodeCertDomainChanged,
	CodeSettingsSaved,
	CodeClusterNodeNameInvalid,
	CodeUpdateCheckFailed,
	CodePanelUpToDate,
	CodePanelUpdateAvailable,
	CodePanelAssetMissing,
	CodeUpgradeStarted,
	CodeUpgradeRunning,
	CodeUpgradeStartFailed,
	CodeCoreUpdateStarted,
	CodeCoreUpdateRunning,
	CodeCoreUpdateFailed,
	CodeCoreUpToDate,
	CodeCoreUpdated,
	CodeCoreAssetMissing,
	CodeCoreDownloadFailed,
	CodeCoreBinaryBroken,
	CodeCoreTooOld,
	CodeCoreConfigCheckFailed,
	CodeCoreRestartFailed,
}
