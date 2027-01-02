package config

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"strings"
)

const visionFlow = "xtls-rprx-vision"

// Keep TLS 1.3 handshake targets separate from the ShadowTLS defaults.
var realityTargets = []string{
	"www.microsoft.com",
	"www.apple.com",
	"www.cloudflare.com",
	"addons.mozilla.org",
	"www.nvidia.com",
	"www.samsung.com",
}

func randomRealityTarget(local string) string {
	candidates := make([]string, 0, len(realityTargets))
	for _, host := range realityTargets {
		if !strings.EqualFold(host, local) {
			candidates = append(candidates, host)
		}
	}
	if len(candidates) == 0 {
		return ""
	}
	return candidates[cryptoRandInt(0, len(candidates)-1)]
}

func rotateReality(n *Inbound) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	n.PrivateKey = base64.RawURLEncoding.EncodeToString(key.Bytes())
	n.PublicKey = base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())
	n.ShortID = TokenHex(8)
}

func realityInbound(n Inbound, listen string) map[string]any {
	return map[string]any{
		"type": "vless", "tag": n.Name, "listen": listen, "listen_port": n.Port,
		"users": []map[string]any{{"name": "user", "uuid": n.UUID, "flow": visionFlow}},
		"tls": map[string]any{"enabled": true, "server_name": n.SNI, "reality": map[string]any{
			"enabled": true, "handshake": map[string]any{"server": n.SNI, "server_port": 443},
			"private_key": n.PrivateKey, "short_id": []string{n.ShortID},
		}},
	}
}

func realityOutbound(n Inbound, host string) map[string]any {
	return map[string]any{
		"type": "vless", "tag": n.Name, "server": host, "server_port": n.Port,
		"uuid": n.UUID, "flow": visionFlow, "packet_encoding": "xudp",
		"tls": map[string]any{"enabled": true, "server_name": n.SNI,
			"utls":    map[string]any{"enabled": true, "fingerprint": n.ClientFingerprint},
			"reality": map[string]any{"enabled": true, "public_key": n.PublicKey, "short_id": n.ShortID},
		},
	}
}
