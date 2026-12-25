package limit

import (
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

// Proxies are the addresses whose X-Forwarded-For header is believed.
type Proxies []netip.Prefix

// ParseProxies reads a list of addresses and networks separated by commas.
func ParseProxies(list string) (Proxies, error) {
	var proxies Proxies
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(item)
		if err != nil {
			addr, addrErr := netip.ParseAddr(item)
			if addrErr != nil {
				return nil, fmt.Errorf("%q is neither an address nor a network like 10.0.0.0/8", item)
			}
			prefix = netip.PrefixFrom(addr, addr.BitLen())
		}
		proxies = append(proxies, prefix.Masked())
	}
	return proxies, nil
}

func (p Proxies) contain(addr netip.Addr) bool {
	for _, prefix := range p {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// Client returns the address that a request is counted under.
//
// Anybody can send an X-Forwarded-For header, so it only counts when the connection
// comes from one of the proxies. Each proxy adds the address it saw at the end; the
// list is read from there, and the first address that is not a proxy is the client.
// Whatever stands before it was written by the client.
func (p Proxies) Client(r *http.Request) string {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	client := peer.Addr().Unmap()
	// The header may be sent in several lines, which form one list.
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0 && p.contain(client); i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		client = hop.Unmap()
	}
	if client.Is6() {
		// One IPv6 customer gets a whole /64 and could use a new address every time.
		return netip.PrefixFrom(client.WithZone(""), 64).Masked().String()
	}
	return client.String()
}
