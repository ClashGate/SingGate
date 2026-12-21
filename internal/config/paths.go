package config

import (
	"os"
	"path/filepath"
)

const (
	DefaultRootDir = "/etc/singboxgate"
	CoreService    = "singboxgate-core"
	PanelService   = "singboxgate"
	CoreUser       = "sing-box"
	CoreGroup      = "sing-box"
)

// Paths holds all runtime file and directory paths under Root.
type Paths struct {
	Root        string
	CoreBin     string
	SelfBin     string
	ConfigJSON  string
	StateJSON   string
	PanelJSON   string
	Sessions       string
	TrafficJSON    string
	CertFailedJSON string
	ACMEDir        string
	CertsDir       string
	CertsNewDir    string
	ClientDir      string
	InstallSh      string

	// Maintenance (v0.03, ClashGate cg_update.py)
	UpdateCheckJSON   string
	UpgradeStatusJSON string
	UpgradeLog        string
	CoreUpdateFailed  string
	UpdateLock        string
}

// DefaultPaths returns runtime paths rooted at SINGBOXGATE_ROOT or /etc/singboxgate.
func DefaultPaths() Paths {
	root := os.Getenv("SINGBOXGATE_ROOT")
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
		Root:        root,
		CoreBin:     coreBin,
		SelfBin:     filepath.Join(root, "bin", "singboxgate"),
		ConfigJSON:  filepath.Join(root, "config.json"),
		StateJSON:   filepath.Join(root, "state.json"),
		PanelJSON:   filepath.Join(root, "panel.json"),
		Sessions:       filepath.Join(root, "sessions.json"),
		TrafficJSON:    filepath.Join(root, "traffic.json"),
		CertFailedJSON: filepath.Join(root, "cert-failed.json"),
		ACMEDir:        filepath.Join(root, "acme"),
		CertsDir:       filepath.Join(root, "certs"),
		CertsNewDir:    filepath.Join(root, "certs.new"),
		ClientDir:      filepath.Join(root, "client"),
		InstallSh:      filepath.Join(root, "install.sh"),

		UpdateCheckJSON:   filepath.Join(root, "update-check.json"),
		UpgradeStatusJSON: filepath.Join(root, "upgrade-status.json"),
		UpgradeLog:        filepath.Join(root, "upgrade.log"),
		CoreUpdateFailed:  filepath.Join(root, "core-update-failed"),
		UpdateLock:        filepath.Join(root, "update.lock"),
	}
}

func (p Paths) ManualCertPath() string {
	return filepath.Join(p.CertsDir, "fullchain.pem")
}

func (p Paths) ManualKeyPath() string {
	return filepath.Join(p.CertsDir, "privkey.pem")
}
