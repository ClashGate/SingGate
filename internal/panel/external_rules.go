package panel

import (
	"bytes"
	"compress/zlib"
	"context"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
)

const maxSRS = 16 << 20

// Check the binary envelope before publishing. The installed core performs
// semantic validation during apply, as it does for the bundled rule sets.
func validSRS(data []byte) bool {
	if len(data) < 6 || len(data) > maxSRS || string(data[:3]) != "SRS" || data[3] == 0 {
		return false
	}
	z, err := zlib.NewReader(bytes.NewReader(data[4:]))
	if err != nil {
		return false
	}
	defer z.Close()
	const limit = 64 << 20
	n, err := io.Copy(io.Discard, io.LimitReader(z, limit+1))
	return err == nil && n > 0 && n <= limit
}

func downloadSRS(ctx context.Context, client *http.Client, raw string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil || !sourceURL(req.URL) {
		return nil, config.ErrImport
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, config.ErrImport
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > maxSRS {
		return nil, config.ErrImport
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSRS+1))
	if err != nil || !validSRS(data) {
		return nil, config.ErrImport
	}
	return data, nil
}

// Immutable per URL so saving a draft cannot replace an active file.
// The subscription transport pins public DNS answers and rechecks redirects.
func (s *Server) prepareExternalRules(ctx context.Context, policy config.Routing) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	client := s.sourceHTTP
	seen := make(map[string]bool)
	for _, group := range policy.Groups {
		for _, raw := range group.RuleSets {
			path, ok := config.ExternalRulePath(s.paths.Root, raw)
			if !ok || seen[path] {
				continue
			}
			seen[path] = true
			if client == nil || len(seen) > 32 || ctx.Err() != nil {
				return config.ErrImport
			}
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Size() <= maxSRS {
				if data, err := os.ReadFile(path); err == nil && validSRS(data) {
					continue
				}
			}
			data, err := downloadSRS(ctx, client, raw)
			if err != nil {
				return err
			}
			if err := config.AtomicWrite(path, data, 0640); err != nil {
				return err
			}
		}
	}
	return nil
}
