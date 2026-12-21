package config

import "os"

// CertFileBackup distinguishes an absent file from an empty or unreadable one.
type CertFileBackup struct {
	Data   []byte
	Exists bool
	Err    error
}

func BackupCertFile(path string) CertFileBackup {
	data, err := os.ReadFile(path)
	return CertFileBackup{Data: data, Exists: err == nil, Err: err}
}

func (backup CertFileBackup) Restore(path string) error {
	if backup.Exists {
		return AtomicWrite(path, backup.Data, 0o640)
	}
	if os.IsNotExist(backup.Err) {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return backup.Err
}
