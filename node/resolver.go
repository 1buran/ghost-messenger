package node

import (
	"context"
	"fmt"
	"net"
	"time"

	doh "github.com/libp2p/go-doh-resolver"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/p2p/net/swarm"
	madns "github.com/multiformats/go-multiaddr-dns"
)

// dohEndpoints are addressed by IP, so resolving the resolver itself does not
// need a working system DNS.
var dohEndpoints = []string{
	"https://1.1.1.1/dns-query",
	"https://8.8.8.8/dns-query",
	"https://9.9.9.9/dns-query",
}

const dohLookupTimeout = 3 * time.Second

// newMultiaddrResolver returns a resolver that tries the IP-based DoH
// endpoints first and the system resolver last. It returns nil when no DoH
// resolver can be built, leaving the libp2p default in place.
func newMultiaddrResolver() network.MultiaddrDNSResolver {
	resolvers := make([]madns.BasicResolver, 0, len(dohEndpoints)+1)
	for _, endpoint := range dohEndpoints {
		r, err := doh.NewResolver(endpoint)
		if err != nil {
			logger.Fail("failed to create DoH resolver", "endpoint", endpoint, "error", err)
			continue
		}
		resolvers = append(resolvers, r)
	}
	if len(resolvers) == 0 {
		return nil
	}

	resolvers = append(resolvers, net.DefaultResolver)
	r, err := madns.NewResolver(madns.WithDefaultResolver(fallbackResolver(resolvers)))
	if err != nil {
		logger.Fail("failed to create multiaddr resolver", "error", err)
		return nil
	}
	return swarm.ResolverFromMaDNS{Resolver: r}
}

// fallbackResolver tries each resolver in order and returns the first
// non-empty answer. Each attempt is bounded so a blackholed DoH endpoint
// cannot stall the dial.
type fallbackResolver []madns.BasicResolver

func (r fallbackResolver) LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error) {
	var err error
	for _, res := range r {
		lookupCtx, cancel := context.WithTimeout(ctx, dohLookupTimeout)
		ips, e := res.LookupIPAddr(lookupCtx, host)
		cancel()
		if e == nil && len(ips) > 0 {
			return ips, nil
		}
		if e != nil {
			err = e
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	if err == nil {
		err = fmt.Errorf("failed to resolve %s: no addresses", host)
	}
	return nil, err
}

func (r fallbackResolver) LookupTXT(ctx context.Context, host string) ([]string, error) {
	var err error
	for _, res := range r {
		lookupCtx, cancel := context.WithTimeout(ctx, dohLookupTimeout)
		txt, e := res.LookupTXT(lookupCtx, host)
		cancel()
		if e == nil && len(txt) > 0 {
			return txt, nil
		}
		if e != nil {
			err = e
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	if err == nil {
		err = fmt.Errorf("failed to resolve TXT records for %s", host)
	}
	return nil, err
}
