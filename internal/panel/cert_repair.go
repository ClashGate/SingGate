package panel

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
)

var ErrValidationPortsBusy = errors.New("TCP 80 and 443 are both in use")
var ErrExternalCertificate = errors.New("manual or custom certificates require manual repair")

func (s *Server) watchCertificate(ctx context.Context) {
	ticker := time.NewTicker(12 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.checkCertificate()
		}
	}
}

func (s *Server) checkCertificate() {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.isCertTaskRunning() {
		return
	}
	if err := RepairCertificate(s.paths, s.ops, true); err != nil {
		log.Printf("certificate recovery: %v", err)
	}
}

// RepairCertificate never changes the host, credentials, live nodes or drafts.
// Background checks leave normal ACME retries to the core.
func RepairCertificate(p config.Paths, ops CoreOps, automatic bool) error {
	unlock, err := update.AcquireLock(p)
	if err != nil {
		return err
	}
	defer unlock()
	st, err := config.LoadState(p)
	if err != nil {
		return err
	}
	settings := st.Settings
	port := settings.ValidationPort()
	if automatic {
		if port == 0 || st.CustomActive() {
			return nil
		}
		info := config.InspectCert(p, settings)
		if info.NotAfter > time.Now().Add(24*time.Hour).Unix() {
			return nil
		}
	}
	if settings.CertMode == config.CertModeManual || st.CustomActive() {
		return ErrExternalCertificate
	}
	if port != 0 {
		free := func(n int) bool { return ops.PortIsAvailable(n, []string{"tcp"}) }
		if !free(port) {
			if ops.QueryCoreStatus(p).ListeningPorts[port] {
				if automatic {
					return nil
				}
				_, _, err := ops.WaitForCert(p, settings, 120*time.Second)
				return err
			}
			other := 443
			if port == 443 {
				other = 80
			}
			if !free(other) {
				return ErrValidationPortsBusy
			}
			settings.ACMETLSALPN = other == 443
			port = other
		} else if automatic {
			return nil
		}
	}
	old, err := os.ReadFile(p.ConfigJSON)
	if err != nil {
		return err
	}
	raw, err := CompileLiveServer(p, st, settings)
	if err != nil {
		return err
	}
	tmp := p.ConfigJSON + ".repair"
	defer os.Remove(tmp)
	if err := config.AtomicWrite(tmp, raw, 0o640); err != nil {
		return err
	}
	if _, err := ops.ValidateConfig(p, tmp); err != nil {
		return fmt.Errorf("sing-box check: %w", err)
	}
	if err := os.Rename(tmp, p.ConfigJSON); err != nil {
		return err
	}
	expected := config.ExpectedCorePorts(st, ClusterInboundPort(p))
	rollback := func(cause error) error {
		if err := config.AtomicWrite(p.ConfigJSON, old, 0o640); err != nil {
			return errors.Join(cause, err)
		}
		_, err := ops.ReloadCore(p, expected)
		return errors.Join(cause, err)
	}
	if port != 0 {
		ops.OpenFirewall([]string{fmt.Sprintf("%d/tcp", port)})
	}
	if _, err := ops.ReloadCore(p, expected); err != nil {
		return rollback(err)
	}
	if !automatic {
		if _, _, err := ops.WaitForCert(p, settings, 120*time.Second); err != nil {
			return rollback(err)
		}
	}
	if settings.ACMETLSALPN != st.Settings.ACMETLSALPN {
		current, err := config.LoadState(p)
		if err != nil {
			return rollback(err)
		}
		if current.Settings.Domain != settings.Domain || current.Settings.CertMode != settings.CertMode {
			return rollback(errors.New("certificate settings changed during repair"))
		}
		current.Settings.ACMETLSALPN = settings.ACMETLSALPN
		if err := config.SaveState(p, current); err != nil {
			return rollback(err)
		}
	}
	if !automatic {
		config.ClearCertFailure(p)
	}
	return nil
}
