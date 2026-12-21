package middleware

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// IPResolver resolves the client IP for a request without trusting spoofable headers by default.
type IPResolver struct {
	trusted []netip.Prefix
}

// NewIPResolver parses trusted proxy IPs/CIDRs; a bare IP is treated as a single-host prefix.
func NewIPResolver(trustedProxies []string) (*IPResolver, error) {
	prefixes := make([]netip.Prefix, 0, len(trustedProxies))
	for _, raw := range trustedProxies {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			return nil, fmt.Errorf("trusted proxy entry must not be empty")
		}
		if prefix, err := netip.ParsePrefix(entry); err == nil {
			prefixes = append(prefixes, prefix.Masked())
			continue
		}
		addr, err := netip.ParseAddr(entry)
		if err != nil || addr.Zone() != "" {
			return nil, fmt.Errorf("trusted proxy %q must be a valid IP or CIDR", raw)
		}
		addr = addr.Unmap()
		prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return &IPResolver{trusted: prefixes}, nil
}

// IsTrustedPeer reports whether the direct peer IP matches a configured trusted proxy CIDR.
func (r *IPResolver) IsTrustedPeer(req *http.Request) bool {
	if r == nil || req == nil || len(r.trusted) == 0 {
		return false
	}
	peer, ok := parseIP(remoteIP(req.RemoteAddr))
	return ok && r.isTrusted(peer)
}

// ClientIP returns the direct peer IP by default. Only when the peer is a trusted proxy does it
// walk X-Forwarded-For right to left and return the first untrusted hop, falling back to
// X-Real-IP and finally to the direct peer address.
func (r *IPResolver) ClientIP(req *http.Request) string {
	if req == nil {
		return ""
	}
	remote := remoteIP(req.RemoteAddr)
	if r == nil || len(r.trusted) == 0 {
		return remote
	}
	peer, ok := parseIP(remote)
	if !ok || !r.isTrusted(peer) {
		return remote
	}
	if ip, ok, hadHops := r.clientFromForwardedFor(req.Header.Values("X-Forwarded-For")); ok {
		return ip
	} else if hadHops {
		// Fail closed to direct peer instead of falling back to spoofable X-Real-IP.
		return remote
	}
	if ip, ok := r.clientFromRealIP(req.Header.Get("X-Real-IP")); ok {
		return ip
	}
	return remote
}

func (r *IPResolver) clientFromForwardedFor(headers []string) (ip string, ok, hadHops bool) {
	hops := make([]string, 0, len(headers))
	for _, header := range headers {
		for _, part := range strings.Split(header, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				hops = append(hops, trimmed)
			}
		}
	}
	if len(hops) == 0 {
		return "", false, false
	}
	// Walk from the hop closest to us so client-supplied leftmost entries cannot spoof the result.
	for i := len(hops) - 1; i >= 0; i-- {
		addr, valid := parseIP(hops[i])
		if !valid {
			// Fail closed: a malformed forwarding chain must not be trusted to pick a client identity.
			return "", false, true
		}
		if !r.isTrusted(addr) {
			return addr.String(), true, true
		}
	}
	return "", false, true
}

func (r *IPResolver) clientFromRealIP(raw string) (string, bool) {
	addr, ok := parseIP(raw)
	if !ok || r.isTrusted(addr) {
		return "", false
	}
	return addr.String(), true
}

func (r *IPResolver) isTrusted(addr netip.Addr) bool {
	for _, prefix := range r.trusted {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func parseIP(raw string) (netip.Addr, bool) {
	trimmed := strings.TrimSpace(raw)
	if addr, err := netip.ParseAddr(trimmed); err == nil && addr.Zone() == "" {
		return addr.Unmap(), true
	}
	if host, _, err := net.SplitHostPort(trimmed); err == nil {
		if addr, err := netip.ParseAddr(host); err == nil && addr.Zone() == "" {
			return addr.Unmap(), true
		}
	}
	return netip.Addr{}, false
}

// remoteIP extracts the host portion of a RemoteAddr without interpreting forwarding headers.
func remoteIP(remoteAddr string) string {
	trimmed := strings.TrimSpace(remoteAddr)
	if host, _, err := net.SplitHostPort(trimmed); err == nil && host != "" {
		return host
	}
	return trimmed
}
