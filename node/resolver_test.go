package node

import (
	"context"
	"errors"
	"net"
	"slices"
	"testing"
)

type fakeResolver struct {
	ips []net.IPAddr
	txt []string
	err error
}

func (f fakeResolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	return f.ips, f.err
}

func (f fakeResolver) LookupTXT(context.Context, string) ([]string, error) {
	return f.txt, f.err
}

func TestFallbackResolver(t *testing.T) {
	blocked := fakeResolver{err: errors.New("blocked")}
	empty := fakeResolver{}
	want := []string{"dnsaddr=/ip4/127.0.0.1/tcp/1"}
	r := fallbackResolver{blocked, empty, fakeResolver{txt: want}}

	got, err := r.LookupTXT(context.Background(), "_dnsaddr.example")
	if err != nil {
		t.Fatalf("LookupTXT() error = %v", err)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("LookupTXT() = %v, want %v", got, want)
	}
}
