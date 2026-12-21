package auth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const (
	oauthHTTPTimeout  = 10 * time.Second
	oauthMaxRedirects = 5
)

var (
	errOAuthDisallowedHost = errors.New("oauth endpoint resolves to a disallowed IP address")
	cgnatPrefix            = netip.MustParsePrefix("100.64.0.0/10")
)

func isDisallowedOAuthAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() || addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return true
	}
	return cgnatPrefix.Contains(addr)
}

func validateOAuthURLHost(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return err
	}
	host := u.Hostname()
	if host == "" {
		return errOAuthDisallowedHost
	}
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
		return fmt.Errorf("%w: %s", errOAuthDisallowedHost, host)
	}
	if addr, parseErr := netip.ParseAddr(host); parseErr == nil && isDisallowedOAuthAddr(addr) {
		return fmt.Errorf("%w: %s", errOAuthDisallowedHost, addr)
	}
	return nil
}

// newSSRFSafeHTTPClient builds an HTTP client that resolves DNS and connects only
// to public IP addresses (blocking loopback, RFC1918, link-local, CGNAT, and metadata hosts).
func newSSRFSafeHTTPClient() *http.Client {
	baseDialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	var transport *http.Transport
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = base.Clone()
	} else {
		transport = &http.Transport{}
	}
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
			return nil, fmt.Errorf("%w: %s", errOAuthDisallowedHost, host)
		}
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, errOAuthDisallowedHost
		}
		for _, ip := range ips {
			if isDisallowedOAuthAddr(ip) {
				return nil, fmt.Errorf("%w: %s", errOAuthDisallowedHost, ip)
			}
		}
		var lastErr error
		for _, ip := range ips {
			conn, dialErr := baseDialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
	return &http.Client{
		Timeout:   oauthHTTPTimeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= oauthMaxRedirects {
				return errors.New("stopped after too many redirects")
			}
			if req.URL.Scheme != "https" {
				return errors.New("oauth redirect must use https")
			}
			return validateOAuthURLHost(req.URL.String())
		},
	}
}
