package main

import (
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"codeberg.org/miekg/dns"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

// fakeExchanger returns a canned response (or error) for every query.
type fakeExchanger struct {
	answers []dns.RR
	rtt     time.Duration
	err     error
}

func (f *fakeExchanger) Exchange(_ context.Context, m *dns.Msg, _, _ string) (*dns.Msg, time.Duration, error) {
	if f.err != nil {
		return nil, 0, f.err
	}
	return &dns.Msg{Answer: f.answers}, f.rtt, nil
}

func newTestProber(ex exchanger) (*prober, *prometheus.Registry) {
	reg := prometheus.NewRegistry()
	return &prober{client: ex, metrics: newMetrics(reg)}, reg
}

func aRecord() dns.RR {
	return &dns.A{}
}

func TestCountAnswers(t *testing.T) {
	numA, numCNAME := countAnswers([]dns.RR{aRecord(), &dns.CNAME{}, aRecord(), &dns.AAAA{}})
	if numA != 2 || numCNAME != 1 {
		t.Fatalf("Expected 2 A and 1 CNAME, Got %d A and %d CNAME", numA, numCNAME)
	}
}

func TestLookupSuccess(t *testing.T) {
	p, _ := newTestProber(&fakeExchanger{answers: []dns.RR{&dns.CNAME{}, aRecord()}, rtt: 250 * time.Millisecond})
	if err := p.lookupA(context.Background(), "1.2.3.4:53", "example.com"); err != nil {
		t.Fatal(err)
	}
	m := p.metrics
	checks := []struct {
		name string
		got  float64
		want float64
	}{
		{"resolver_responded", testutil.ToFloat64(m.resolverResponse.WithLabelValues("1.2.3.4:53")), 1},
		{"resolver_rtt", testutil.ToFloat64(m.resolverRTT.WithLabelValues("1.2.3.4:53")), 0.25},
		{"lookup_success", testutil.ToFloat64(m.lookupSuccess.WithLabelValues("1.2.3.4:53", "example.com")), 1},
		{"num_answers A", testutil.ToFloat64(m.lookupNumAnswers.WithLabelValues("1.2.3.4:53", "example.com", "A")), 1},
		{"num_answers CNAME", testutil.ToFloat64(m.lookupNumAnswers.WithLabelValues("1.2.3.4:53", "example.com", "CNAME")), 1},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s: Expected=%v, Got=%v", c.name, c.want, c.got)
		}
	}
}

func TestLookupNoARecords(t *testing.T) {
	p, _ := newTestProber(&fakeExchanger{answers: []dns.RR{&dns.CNAME{}}})
	if err := p.lookupA(context.Background(), "1.2.3.4:53", "example.com"); err != nil {
		t.Fatal(err)
	}
	if got := testutil.ToFloat64(p.metrics.lookupSuccess.WithLabelValues("1.2.3.4:53", "example.com")); got != 0 {
		t.Errorf("lookup_success: Expected=0, Got=%v", got)
	}
	if got := testutil.ToFloat64(p.metrics.resolverResponse.WithLabelValues("1.2.3.4:53")); got != 1 {
		t.Errorf("resolver_responded: Expected=1, Got=%v", got)
	}
}

func TestLookupResolverFailure(t *testing.T) {
	p, _ := newTestProber(&fakeExchanger{err: errors.New("timeout")})
	if err := p.lookupA(context.Background(), "1.2.3.4:53", "example.com"); err == nil {
		t.Fatal("Expected an error from a failed exchange")
	}
	if got := testutil.ToFloat64(p.metrics.resolverResponse.WithLabelValues("1.2.3.4:53")); got != 0 {
		t.Errorf("resolver_responded: Expected=0, Got=%v", got)
	}
	if got := testutil.ToFloat64(p.metrics.lookupSuccess.WithLabelValues("1.2.3.4:53", "example.com")); got != 0 {
		t.Errorf("lookup_success: Expected=0, Got=%v", got)
	}
}

func TestProbeAllAndServe(t *testing.T) {
	p, reg := newTestProber(&fakeExchanger{answers: []dns.RR{aRecord()}})
	p.targets = map[string][]string{
		"a.example": {"1.1.1.1:53", "2.2.2.2:53"},
		"b.example": {"1.1.1.1:53"},
	}
	p.probeAll(context.Background())
	if n := testutil.CollectAndCount(p.metrics.lookupSuccess); n != 3 {
		t.Errorf("lookup_success series: Expected=3, Got=%d", n)
	}

	srv := httptest.NewServer(newMux(reg))
	defer srv.Close()
	resp, err := srv.Client().Get(srv.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	want := `dns_lookup_success{domain="b.example",nameserver="1.1.1.1:53"} 1`
	if !strings.Contains(string(body), want) {
		t.Errorf("/metrics output missing %q", want)
	}
}
