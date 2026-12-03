package main

import (
	"context"
	"time"

	"codeberg.org/miekg/dns"
	"github.com/Masterminds/log-go"
)

// exchanger sends a DNS query and returns the response.  It is satisfied by
// *dns.Client and allows tests to substitute a fake resolver.
type exchanger interface {
	Exchange(ctx context.Context, m *dns.Msg, network, address string) (*dns.Msg, time.Duration, error)
}

// prober periodically looks up a set of domains at their configured
// nameservers and records the results as metrics.
type prober struct {
	client  exchanger
	metrics *metrics
	// targets maps each domain to the nameservers it should be queried at.
	targets map[string][]string
}

func boolToFloat(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// countAnswers returns the number of A and CNAME records in an answer section.
func countAnswers(answers []dns.RR) (numA, numCNAME int) {
	for _, rr := range answers {
		switch rr.(type) {
		case *dns.A:
			numA++
		case *dns.CNAME:
			numCNAME++
		}
	}
	return numA, numCNAME
}

// lookupA performs an A record lookup for domain at nameServer and records
// the outcome.
func (p *prober) lookupA(ctx context.Context, nameServer, domain string) error {
	m := dns.NewMsg(domain, dns.TypeA)
	r, rtt, err := p.client.Exchange(ctx, m, "udp", nameServer)
	if err != nil {
		// If the nameserver doesn't respond, both the resolver and the lookup need to be marked as unsuccessful
		p.metrics.resolverResponse.WithLabelValues(nameServer).Set(0)
		p.metrics.lookupSuccess.WithLabelValues(nameServer, domain).Set(0)
		return err
	}
	log.Debugf("Nameserver %s responded with RTT: %fs", nameServer, rtt.Seconds())
	p.metrics.resolverResponse.WithLabelValues(nameServer).Set(1)
	p.metrics.resolverRTT.WithLabelValues(nameServer).Set(rtt.Seconds())

	numA, numCNAME := countAnswers(r.Answer)
	p.metrics.lookupNumAnswers.WithLabelValues(nameServer, domain, "A").Set(float64(numA))
	p.metrics.lookupNumAnswers.WithLabelValues(nameServer, domain, "CNAME").Set(float64(numCNAME))

	// Only an A record is considered a success
	success := numA > 0
	if success {
		log.Debugf("Lookup of %s at %s successful", domain, nameServer)
	} else {
		log.Infof("Lookup of %s returned no A records", domain)
	}
	p.metrics.lookupSuccess.WithLabelValues(nameServer, domain).Set(boolToFloat(success))
	return nil
}

// probeAll looks up every configured domain at each of its nameservers.
func (p *prober) probeAll(ctx context.Context) {
	for domain, nameServers := range p.targets {
		for _, ns := range nameServers {
			if err := p.lookupA(ctx, ns, domain); err != nil {
				log.Warnf("Lookup Error for %s at %s: %v", domain, ns, err)
			}
		}
	}
}

// run probes all targets immediately and then at every interval until ctx is
// cancelled.
func (p *prober) run(ctx context.Context, interval time.Duration) {
	log.Infof("Beginning iteration over %d domain lookups", len(p.targets))
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		p.probeAll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
