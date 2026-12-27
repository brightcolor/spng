package notify

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"

	"github.com/brightcolor/spng/internal/apperr"
	"github.com/brightcolor/spng/internal/probe"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

const deniedSetting = "notify.denied_networks"

// NetworkGuard builds the guard of the setting notify.denied_networks. An empty list denies nothing.
func NetworkGuard(denied []string) (probe.Guard, error) {
	if len(denied) == 0 {
		return nil, nil
	}
	networks := make([]netip.Prefix, 0, len(denied))
	for _, n := range denied {
		p, err := netip.ParsePrefix(n)
		if err != nil {
			return nil, apperr.New("invalid_setting", fmt.Sprintf("%s contains %q, which is not a network in CIDR notation.", deniedSetting, n),
				"Correct the setting, for example 169.254.0.0/16.")
		}
		networks = append(networks, p)
	}
	return func(ip netip.Addr) error {
		plain := ip.WithZone("").Unmap()
		for _, p := range networks {
			if p.Contains(plain) {
				return apperr.New("network_denied", fmt.Sprintf("The address %s of the service lies in %s, a network Smokeping-ng sends no messages into.", plain, p),
					"Use another address, or remove the network from the setting "+deniedSetting+" when the service may run there.")
			}
		}
		return nil
	}, nil
}

// guardedClient returns the HTTP client and the dial function for one message to rawURL. Both ask the guard about
// the address each connection really uses. An HTTP proxy from the environment keeps working wherever it runs; the
// guard then looks at the host the proxy is asked for.
func guardedClient(rawURL string, guard probe.Guard) (*http.Client, types.DialContextFunc) {
	plain := &net.Dialer{}
	guarded, _ := probe.GuardedDialer(guard, 0, "", 0) // only a source address could make it fail
	var proxies sync.Map
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = func(r *http.Request) (*url.URL, error) {
		proxy, err := http.ProxyFromEnvironment(r)
		if err != nil || proxy == nil {
			return proxy, err
		}
		if err := probe.CheckAddress(r.Context(), r.URL.Hostname(), guard); err != nil {
			return nil, err
		}
		proxies.Store(proxy.Hostname(), true)
		return proxy, nil
	}
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if host, _, err := net.SplitHostPort(addr); err == nil {
			if _, ok := proxies.Load(host); ok {
				return plain.DialContext(ctx, network, addr)
			}
		}
		return guarded.DialContext(ctx, network, addr)
	}
	if skipsCertificate(rawURL) {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // the address of the channel asks for it
	}
	client := &http.Client{Transport: transport}
	if SchemeOf(rawURL) == "smtp" {
		// The token request of a mail service carries its credentials, so it follows no redirect, as in the library.
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	return client, guarded.DialContext
}

// skipsCertificate reports whether the address of a Gotify server says that its certificate is not checked. The
// library reads the same options for the client of its own.
func skipsCertificate(rawURL string) bool {
	if SchemeOf(rawURL) != "gotify" {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	for key, vals := range u.Query() {
		if k := strings.ToLower(key); (k == "skiptlsverify" || k == "insecureskipverify") && len(vals) > 0 {
			switch strings.ToLower(vals[0]) {
			case "yes", "true", "1", "on":
				return true
			}
		}
	}
	return false
}
