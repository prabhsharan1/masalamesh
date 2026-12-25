package admission

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// ExtractClientIP extracts the client IP from the rightmost trusted proxy hop.
// Never trusts the client-supplied leftmost X-Forwarded-For entry.
//
// Example with trustedProxyHops=1 and XFF="spoofed.1.2.3, real.5.6.7":
//
//	hops = ["spoofed.1.2.3", "real.5.6.7"]
//	index = len(hops) - 1 = 1 -> "real.5.6.7"
func ExtractClientIP(r *http.Request, trustedProxyHops int) string {
	if r == nil {
		return "unknown"
	}
	if trustedProxyHops > 0 {
		if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
			joined := strings.Join(xff, ",")
			parts := strings.Split(joined, ",")
			valid := make([]string, 0, len(parts))
			for _, p := range parts {
				if addr, ok := normalizeIP(p); ok {
					valid = append(valid, addr)
				}
			}
			if len(valid) > 0 {
				idx := len(valid) - trustedProxyHops
				if idx < 0 {
					idx = 0
				}
				return valid[idx]
			}
		}
	}
	if addr, ok := normalizeIP(r.RemoteAddr); ok {
		return addr
	}
	return "unknown"
}

// HMACClientIP hashes an IP address with HMAC-SHA256 using the server pepper.
// Raw client IPs must never be sent to Redis or emitted in logs.
func HMACClientIP(pepper []byte, ip string) string {
	mac := hmac.New(sha256.New, pepper)
	mac.Write([]byte(ip))
	return hex.EncodeToString(mac.Sum(nil))
}

func normalizeIP(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	if host, _, err := net.SplitHostPort(s); err == nil {
		s = host
	}
	s = strings.TrimPrefix(strings.TrimSuffix(s, "]"), "[")
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return "", false
	}
	return addr.Unmap().String(), true
}
