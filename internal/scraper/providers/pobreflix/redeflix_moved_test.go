package pobreflix

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The catalog names the player on a host that no longer resolves; the player
// answers on another. ResolveRedeflix must follow it.
func TestResolveRedeflixFollowsThePlayerToItsNewHost(t *testing.T) {
	old := redeflixFallbackHosts
	redeflixFallbackHosts = []string{"also-gone.test", "live.test"}
	t.Cleanup(func() { redeflixFallbackHosts = old })

	f := newFakeRedeflix(t)
	f.resolveHost = "http://live.test"
	srv, _ := url.Parse(f.srv.URL)
	var asked []string
	c := f.client(t)
	c.playerTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		asked = append(asked, r.URL.Hostname())
		if r.URL.Hostname() != "live.test" {
			return nil, &net.DNSError{Err: "no such host", Name: r.URL.Hostname(), IsNotFound: true}
		}
		fwd := r.Clone(r.Context())
		fwd.URL.Host = srv.Host
		resp, err := http.DefaultTransport.RoundTrip(fwd)
		if resp != nil {
			resp.Request = r // the page's own URL, as a real host would show it
		}
		return resp, err
	})
	got, err := c.ResolveRedeflix(t.Context(), "http://gone.test/filme/310", AudioDubbed)
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != f.media {
		t.Fatalf("stream = %+v", got)
	}
	if want := []string{"gone.test", "also-gone.test", "live.test"}; !slices.Equal(asked[:3], want) {
		t.Fatalf("hosts tried = %v; want %v first", asked, want)
	}
}

func TestResolveRedeflixKeepsTheOriginalErrorWhenEveryHostIsGone(t *testing.T) {
	old := redeflixFallbackHosts
	redeflixFallbackHosts = []string{"also-gone.test"}
	t.Cleanup(func() { redeflixFallbackHosts = old })
	f := newFakeRedeflix(t)
	c := f.client(t)
	c.playerTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, &net.DNSError{Err: "no such host", Name: r.URL.Hostname(), IsNotFound: true}
	})
	if _, err := c.ResolveRedeflix(t.Context(), "http://gone.test/filme/310", AudioDubbed); err == nil || !hostGone(err) {
		t.Fatalf("err = %v; want the DNS failure", err)
	}
}

func TestResolveRedeflixDoesNotRetryOtherFailures(t *testing.T) {
	old := redeflixFallbackHosts
	redeflixFallbackHosts = []string{"live.test"}
	t.Cleanup(func() { redeflixFallbackHosts = old })
	f := newFakeRedeflix(t)
	calls := 0
	c := f.client(t)
	c.playerTransport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, errors.New("connection reset")
	})
	if _, err := c.ResolveRedeflix(t.Context(), "http://down.test/filme/310", AudioDubbed); err == nil {
		t.Fatal("want an error")
	}
	if calls != 1 {
		t.Fatalf("%d requests; a failure that is not a missing host is not retried elsewhere", calls)
	}
}

type movedFns struct {
	gone func(error) bool
	alts func(string) []string
}

func movedViolations(fn movedFns) []string {
	var out []string
	dns := &net.DNSError{Err: "no such host", IsNotFound: true}
	if !fn.gone(dns) || !fn.gone(errors.New("dial tcp: lookup x: no such host")) {
		out = append(out, "a missing host is not recognized")
	}
	if fn.gone(nil) || fn.gone(errors.New("connection reset")) {
		out = append(out, "another failure taken for a missing host")
	}
	old := redeflixFallbackHosts
	redeflixFallbackHosts = []string{"a.test", "b.test"}
	defer func() { redeflixFallbackHosts = old }()
	got := fn.alts("https://gone.test/serie/1405/1/2?x=1")
	want := []string{"https://a.test/serie/1405/1/2?x=1", "https://b.test/serie/1405/1/2?x=1"}
	if !slices.Equal(got, want) {
		out = append(out, "alternatives keep the path and the order")
	}
	if got := fn.alts("https://a.test/filme/1"); !slices.Equal(got, []string{"https://b.test/filme/1"}) {
		out = append(out, "the page's own host is not asked again")
	}
	if fn.alts("::bad") != nil || fn.alts("") != nil {
		out = append(out, "an unusable URL has no alternatives")
	}
	return out
}

func TestMovedPlayerHelpers(t *testing.T) {
	if v := movedViolations(movedFns{hostGone, redeflixAlternatives}); len(v) > 0 {
		t.Fatal(v)
	}
}

func TestMovedPlayerHelpersMeta(t *testing.T) {
	mutants := map[string]movedFns{
		"never-gone":  {func(error) bool { return false }, redeflixAlternatives},
		"always-gone": {func(err error) bool { return true }, redeflixAlternatives},
		"dns-only":    {func(err error) bool { var d *net.DNSError; return errors.As(err, &d) }, redeflixAlternatives},
		"no-alts":     {hostGone, func(string) []string { return nil }},
		"asks-self": {hostGone, func(s string) []string {
			u, err := url.Parse(s)
			if err != nil || u.Hostname() == "" {
				return nil
			}
			var o []string
			for _, h := range redeflixFallbackHosts {
				a := *u
				a.Host = h
				o = append(o, a.String())
			}
			return o
		}},
		"reversed": {hostGone, func(s string) []string {
			o := redeflixAlternatives(s)
			slices.Reverse(o)
			return o
		}},
	}
	for name, fn := range mutants {
		if len(movedViolations(fn)) == 0 {
			t.Errorf("mutant %s not caught", name)
		}
	}
}
