package config

import (
	"os"
	"path/filepath"
)

const (
	DefaultRootDir = "/etc/singgate"
	CoreService    = "singgate-core"
	PanelService   = "singgate"
	CoreUser       = "sing-box"
	CoreGroup      = "sing-box"
)

// Paths holds all runtime file and directory paths under Root.
type Paths struct {
	Root           string
	CoreBin        string
	SelfBin        string
	ConfigJSON     string
	StateJSON      string
	PanelJSON      string
	Sessions       string
	TrafficJSON    string
	CertFailedJSON string
	ACMEDir        string
	DashboardDir   string // sibling temp dir requires the core-writable ACME parent
	CertsDir       string
	CertsNewDir    string
	ClientDir      string
	InstallSh      string

	// Maintenance (v0.03, ClashGate cg_update.py)
	UpdateCheckJSON      string
	UpgradeStatusJSON    string
	UpgradeLog           string
	CoreUpdateFailed     string
	UpdateLock           string
	ClusterInventoryJSON string
	MasqueJSON           string
}

// DefaultPaths returns runtime paths rooted at SINGGATE_ROOT or /etc/singgate.
func DefaultPaths() Paths {
	root := os.Getenv("SINGGATE_ROOT")
	if root == "" {
		root = DefaultRootDir
	}
	return NewPaths(root)
}

// NewPaths builds a Paths struct rooted at root.
func NewPaths(root string) Paths {
	coreBin := os.Getenv("SINGBOX_BIN")
	if coreBin == "" {
		coreBin = filepath.Join(root, "sing-box")
	}
	return Paths{
		Root:           root,
		CoreBin:        coreBin,
		SelfBin:        filepath.Join(root, "bin", "singgate"),
		ConfigJSON:     filepath.Join(root, "config.json"),
		StateJSON:      filepath.Join(root, "state.json"),
		PanelJSON:      filepath.Join(root, "panel.json"),
		Sessions:       filepath.Join(root, "sessions.json"),
		TrafficJSON:    filepath.Join(root, "traffic.json"),
		CertFailedJSON: filepath.Join(root, "cert-failed.json"),
		ACMEDir:        filepath.Join(root, "acme"),
		DashboardDir:   filepath.Join(root, "acme", "dashboard"),
		CertsDir:       filepath.Join(root, "certs"),
		CertsNewDir:    filepath.Join(root, "certs.new"),
		ClientDir:      filepath.Join(root, "client"),
		InstallSh:      filepath.Join(root, "install.sh"),

		UpdateCheckJSON:      filepath.Join(root, "update-check.json"),
		UpgradeStatusJSON:    filepath.Join(root, "upgrade-status.json"),
		UpgradeLog:           filepath.Join(root, "upgrade.log"),
		CoreUpdateFailed:     filepath.Join(root, "core-update-failed"),
		UpdateLock:           filepath.Join(root, "update.lock"),
		ClusterInventoryJSON: filepath.Join(root, "cluster-inventory.json"),
		MasqueJSON:           filepath.Join(root, "masque.json"),
	}
}

func (p Paths) ManualCertPath() string {
	return filepath.Join(p.CertsDir, "fullchain.pem")
}

func (p Paths) ManualKeyPath() string {
	return filepath.Join(p.CertsDir, "privkey.pem")
}

// EffectiveManualPaths returns the configured external/custom cert & key paths,
// falling back to legacy /etc/singgate/certs/fullchain.pem & privkey.pem.
func (p Paths) EffectiveManualPaths(s Settings) (string, string) {
	if s.ManualSource.Cert != "" && s.ManualSource.Key != "" {
		return s.ManualSource.Cert, s.ManualSource.Key
	}
	return p.ManualCertPath(), p.ManualKeyPath()
}
