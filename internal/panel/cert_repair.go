package panel

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
)

var ErrValidationPortsBusy = errors.New("TCP 80 and 443 are both in use")
var ErrExternalCertificate = errors.New("manual or custom certificates require manual repair")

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
	if c := config.InspectCert(p, settings); !st.CustomActive() && c.RenewalDue && c.Present {
		code := renewCertificate(p, ops, automatic, &sync.Mutex{})
		if code == CodeRenewed {
			return nil
		}
		if code == CodeRenewBusy {
			return ErrValidationPortsBusy
		}
		return errors.New(code)
	}
	if automatic {
		if port == 0 || st.CustomActive() {
			return nil
		}
		info := config.InspectCert(p, settings)
		if info.Present {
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
	raw, err := CompileLiveServerACME(p, st, settings)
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
		if config.ManagedACME(settings) {
			pinSt := st
			pinSt.Settings.ACMETLSALPN = settings.ACMETLSALPN
			if err := activateCertificate(p, ops, pinSt); err != nil {
				return rollback(err)
			}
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
		_ = os.Remove(recordFile(p))
		config.ClearCertFailure(p)
	}
	return nil
}
