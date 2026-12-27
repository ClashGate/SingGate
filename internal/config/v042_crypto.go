package config

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"strings"
	"time"
)

// GenerateWireGuardKeypair generates a standard WireGuard X25519 private/public keypair (base64, 32 bytes each).
func GenerateWireGuardKeypair() (string, string, error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(priv.Bytes()),
		base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes()), nil
}

// WireGuardPublicFromPrivate derives the base64 WireGuard public key from a base64 32-byte X25519 private key.
func WireGuardPublicFromPrivate(privB64 string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(privB64))
	if err != nil || len(raw) != 32 {
		return "", errors.New("invalid wireguard private key")
	}
	priv, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes()), nil
}

// GenerateWireGuardPSK returns a random 32-byte base64 pre-shared key for WireGuard peers.
func GenerateWireGuardPSK() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}

// GenerateOpenVPNSelfSignedTLS creates a dedicated 20-year ECDSA P-256 certificate/key pair for an OpenVPN server endpoint.
// The client config pins this exact certificate so OpenVPN TLS works across every SingGate cert mode with zero MITM risk.
func GenerateOpenVPNSelfSignedTLS(host string) (string, string, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", err
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return "", "", err
	}
	cn := strings.TrimSpace(host)
	if cn == "" {
		cn = "singgate-openvpn"
	}
	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.AddDate(20, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	if ip := net.ParseIP(cn); ip != nil {
		tmpl.IPAddresses = []net.IP{ip}
	} else {
		tmpl.DNSNames = []string{cn}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return "", "", err
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return "", "", err
	}
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
	return certPEM, keyPEM, nil
}

// RefreshOpenVPNCertsForHost regenerates pinned OpenVPN self-signed certs when the server host changes,
// keeping Live and Inbounds paired with identical cert/key material for matching node IDs.
func RefreshOpenVPNCertsForHost(st *State, oldHost, newHost string) error {
	oldHost = NormalizeHost(oldHost)
	newHost = NormalizeHost(newHost)
	if newHost == "" || strings.EqualFold(oldHost, newHost) {
		return nil
	}
	byID := map[string][2]string{}
	refreshSlice := func(items []Inbound) error {
		for i := range items {
			if items[i].Kind != ProtoOpenVPN {
				continue
			}
			pair, ok := byID[items[i].ID]
			if !ok {
				crt, key, err := GenerateOpenVPNSelfSignedTLS(newHost)
				if err != nil {
					return err
				}
				pair = [2]string{crt, key}
				byID[items[i].ID] = pair
			}
			items[i].TLSCertPEM = pair[0]
			items[i].TLSKeyPEM = pair[1]
		}
		return nil
	}
	if err := refreshSlice(st.Live); err != nil {
		return err
	}
	return refreshSlice(st.Inbounds)
}

// IsClientEndpointType reports whether a sing-box client config object belongs in top-level "endpoints" instead of "outbounds".
func IsClientEndpointType(t string) bool {
	switch t {
	case "wireguard", "masque-client", "ikev2-client", "sstp-client", "openvpn-client", "tailscale":
		return true
	default:
		return false
	}
}

// AllocateVPNSubnetIdx picks the smallest unused subnet octet index in [1, 240] for a VPN endpoint protocol.
func AllocateVPNSubnetIdx(st State, kind ProtocolKind, excludeID string) int {
	used := map[int]bool{}
	for _, n := range st.Inbounds {
		if n.Kind == kind && n.ID != excludeID && n.SubnetIdx > 0 {
			used[n.SubnetIdx] = true
		}
	}
	for _, n := range st.Live {
		if n.Kind == kind && n.ID != excludeID && n.SubnetIdx > 0 {
			used[n.SubnetIdx] = true
		}
	}
	for i := 1; i <= 240; i++ {
		if !used[i] {
			return i
		}
	}
	return 1
}

func vpnSubnetIdx(inb Inbound) int {
	if inb.SubnetIdx > 0 && inb.SubnetIdx <= 240 {
		return inb.SubnetIdx
	}
	return 1
}
