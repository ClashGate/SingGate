package panel

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
)

const (
	MasqueDefaultName = "⛅️ Cloudflare-MASQUE"
	cfRegURL          = "https://api.cloudflareclient.com/v0a4471/reg"
	cfSNI             = "consumer-masque.cloudflareclient.com"
	cfHostHeader      = "cloudflareaccess.com"
	masquePendingTTL  = 2 * time.Minute
)

// MasqueState stores the persisted Cloudflare WARP MASQUE registration status and sing-box endpoint JSON.
type MasqueState struct {
	Status   string `json:"status"` // "idle" | "pending" | "ok" | "error"
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
	JSON     string `json:"json,omitempty"`
	Error    string `json:"error,omitempty"`
	Updated  int64  `json:"updated,omitempty"`
}

func (s *Server) loadMasqueState() MasqueState {
	raw, err := os.ReadFile(s.paths.MasqueJSON)
	if err != nil {
		return MasqueState{Status: "idle", Name: MasqueDefaultName}
	}
	var st MasqueState
	if err := json.Unmarshal(raw, &st); err != nil {
		return MasqueState{Status: "idle", Name: MasqueDefaultName}
	}
	if st.Name == "" {
		st.Name = MasqueDefaultName
	}
	if st.Status == "pending" && time.Since(time.Unix(st.Updated, 0)) > masquePendingTTL {
		return MasqueState{Status: "idle", Name: MasqueDefaultName}
	}
	switch st.Status {
	case "idle", "pending", "ok", "error":
		return st
	default:
		return MasqueState{Status: "idle", Name: MasqueDefaultName}
	}
}

func (s *Server) saveMasqueState(st MasqueState) error {
	if st.Name == "" {
		st.Name = MasqueDefaultName
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return config.AtomicWrite(s.paths.MasqueJSON, raw, 0600)
}

func splitPEMLines(pemBytes []byte) []string {
	lines := strings.Split(strings.TrimSpace(string(pemBytes)), "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func cfHostOnly(raw string) string {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(text); err == nil {
		return strings.Trim(host, "[]")
	}
	return strings.Trim(text, "[]")
}

func edgePublicKeyPinB64(raw string) (string, error) {
	val := strings.TrimSpace(raw)
	if val == "" {
		return "", errors.New("missing Cloudflare edge public key")
	}
	var der []byte
	if strings.Contains(val, "BEGIN ") {
		block, _ := pem.Decode([]byte(val))
		if block == nil {
			return "", errors.New("invalid PEM edge public key")
		}
		der = block.Bytes
	} else {
		var err error
		der, err = base64.StdEncoding.DecodeString(val)
		if err != nil || len(der) == 0 {
			return "", errors.New("invalid base64 edge public key")
		}
	}
	sum := sha256.Sum256(der)
	return base64.StdEncoding.EncodeToString(sum[:]), nil
}

func cfRegRequest(ctx context.Context, client *http.Client, method, url string, body any, token string) (map[string]any, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "WARP for Android")
	req.Header.Set("CF-Client-Version", "a-6.35-4471")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Cloudflare API unreachable: %w", err)
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(payload))
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return nil, fmt.Errorf("Cloudflare API returned HTTP %d: %s", resp.StatusCode, msg)
	}
	var parsed map[string]any
	if err := json.Unmarshal(payload, &parsed); err != nil || parsed == nil {
		return nil, errors.New("invalid JSON response from Cloudflare API")
	}
	return parsed, nil
}

func buildMasqueClientEndpoint(server string, port int, addrs []string, edgePinB64 string, certPEM, keyPEM []byte) (map[string]any, string, error) {
	ep := map[string]any{
		"type":        "masque-client",
		"tag":         MasqueDefaultName,
		"server":      server,
		"server_port": port,
		"protocol":    "cf-connect-ip",
		"path":        "/",
		"headers": map[string]string{
			"Host":             cfHostHeader,
			"cf-connect-proto": "cf-connect-ip",
		},
		"version":                    3,
		"http2_connect_mode":         "plain",
		"disable_capsule_context_id": true,
		"address":                    addrs,
		"mtu":                        1280,
		"tls": map[string]any{
			"enabled":                       true,
			"server_name":                   cfSNI,
			"certificate_public_key_sha256": []string{edgePinB64},
			"client_certificate":            splitPEMLines(certPEM),
			"client_key":                    splitPEMLines(keyPEM),
		},
	}
	raw, err := json.Marshal(ep)
	if err != nil {
		return nil, "", err
	}
	if _, err := config.ParseExits(string(raw)); err != nil {
		return nil, "", fmt.Errorf("generated MASQUE endpoint failed validation: %w", err)
	}
	return ep, string(raw), nil
}

func generateMasqueClientIdentity() (clientPubB64 string, certPEM, keyPEM []byte, err error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", nil, nil, err
	}
	spkiDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return "", nil, nil, err
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return "", nil, nil, err
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return "", nil, nil, err
	}
	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "singgate-masque"},
		NotBefore:    now.Add(-5 * time.Minute),
		NotAfter:     now.AddDate(10, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	certDER, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return "", nil, nil, err
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return base64.StdEncoding.EncodeToString(spkiDER), certPEM, keyPEM, nil
}

func registerCloudflareMASQUE(ctx context.Context, client *http.Client, preferIPv6 bool) (MasqueState, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	wgPriv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return MasqueState{}, err
	}
	wgPubB64 := base64.StdEncoding.EncodeToString(wgPriv.PublicKey().Bytes())

	clientPubB64, certPEM, keyPEM, err := generateMasqueClientIdentity()
	if err != nil {
		return MasqueState{}, err
	}

	created, err := cfRegRequest(ctx, client, http.MethodPost, cfRegURL, map[string]any{
		"key":           wgPubB64,
		"install_id":    "",
		"fcm_token":     "",
		"tos":           time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		"model":         "PC",
		"serial_number": config.TokenHex(8),
		"key_type":      "curve25519",
		"tunnel_type":   "wireguard",
		"locale":        "en_US",
		"warp_enabled":  true,
	}, "")
	if err != nil {
		return MasqueState{}, err
	}
	regID, _ := created["id"].(string)
	regToken, _ := created["token"].(string)
	if regID == "" || regToken == "" {
		return MasqueState{}, errors.New("Cloudflare registration response missing id or token")
	}

	enrolled, err := cfRegRequest(ctx, client, http.MethodPatch, cfRegURL+"/"+regID, map[string]any{
		"key":         clientPubB64,
		"key_type":    "secp256r1",
		"tunnel_type": "masque",
	}, regToken)
	if err != nil {
		return MasqueState{}, err
	}

	cfgMap, _ := enrolled["config"].(map[string]any)
	peers, _ := cfgMap["peers"].([]any)
	if len(peers) == 0 {
		return MasqueState{}, errors.New("Cloudflare registration response missing peers")
	}
	peer, _ := peers[0].(map[string]any)
	epMap, _ := peer["endpoint"].(map[string]any)

	serverRaw := ""
	if preferIPv6 {
		serverRaw, _ = epMap["v6"].(string)
	}
	if strings.TrimSpace(serverRaw) == "" {
		serverRaw, _ = epMap["v4"].(string)
	}
	if strings.TrimSpace(serverRaw) == "" {
		serverRaw, _ = epMap["v6"].(string)
	}
	if strings.TrimSpace(serverRaw) == "" {
		serverRaw, _ = epMap["host"].(string)
	}
	server := cfHostOnly(serverRaw)
	if server == "" {
		return MasqueState{}, errors.New("Cloudflare registration response missing MASQUE endpoint")
	}

	port := 443
	if ports, ok := epMap["ports"].([]any); ok {
		for _, p := range ports {
			var cand int
			switch v := p.(type) {
			case float64:
				cand = int(v)
			case string:
				cand, _ = strconv.Atoi(strings.TrimSpace(v))
			}
			if cand == 443 {
				port = 443
				break
			}
			if cand > 0 && cand <= 65535 {
				port = cand
			}
		}
	}

	iface, _ := cfgMap["interface"].(map[string]any)
	addrMap, _ := iface["addresses"].(map[string]any)
	ipv4, _ := addrMap["v4"].(string)
	ipv6, _ := addrMap["v6"].(string)
	ipv4 = strings.TrimSpace(ipv4)
	ipv6 = strings.TrimSpace(ipv6)
	if ipv4 == "" {
		return MasqueState{}, errors.New("Cloudflare registration response missing IPv4 address")
	}
	if !strings.Contains(ipv4, "/") {
		ipv4 += "/32"
	}
	addrs := []string{ipv4}
	if ipv6 != "" {
		if !strings.Contains(ipv6, "/") {
			ipv6 += "/128"
		}
		addrs = append(addrs, ipv6)
	}

	edgePub, _ := peer["public_key"].(string)
	edgePinB64, err := edgePublicKeyPinB64(edgePub)
	if err != nil {
		return MasqueState{}, err
	}

	_, jsonStr, err := buildMasqueClientEndpoint(server, port, addrs, edgePinB64, certPEM, keyPEM)
	if err != nil {
		return MasqueState{}, err
	}

	return MasqueState{
		Status:   "ok",
		Name:     MasqueDefaultName,
		Endpoint: net.JoinHostPort(server, strconv.Itoa(port)),
		JSON:     jsonStr,
		Updated:  time.Now().Unix(),
	}, nil
}

// POST /api/masque/register starts a manual Cloudflare WARP MASQUE device registration in the background.
func (s *Server) handleMasqueRegister(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	s.masqueMu.Lock()
	if s.masqueRunning {
		s.masqueMu.Unlock()
		s.respondMutation(w, r, true, CodeOK, nil, "", sess.CSRF)
		return
	}
	s.masqueRunning = true
	pending := MasqueState{
		Status:  "pending",
		Name:    MasqueDefaultName,
		Updated: time.Now().Unix(),
	}
	_ = s.saveMasqueState(pending)
	s.masqueMu.Unlock()

	preferIPv6 := false
	if st, err := config.LoadState(s.paths); err == nil {
		preferIPv6 = strings.Contains(st.Settings.ServerIP, ":")
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()
		ready, err := registerCloudflareMASQUE(ctx, nil, preferIPv6)
		s.masqueMu.Lock()
		defer s.masqueMu.Unlock()
		defer func() { s.masqueRunning = false }()
		if err != nil {
			msg := err.Error()
			if len(msg) > 500 {
				msg = msg[:500]
			}
			_ = s.saveMasqueState(MasqueState{
				Status:  "error",
				Name:    MasqueDefaultName,
				Error:   msg,
				Updated: time.Now().Unix(),
			})
			return
		}
		_ = s.saveMasqueState(ready)
	}()

	s.respondMutation(w, r, true, CodeOK, nil, "", sess.CSRF)
}
