package main

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

const namespace = "dns"

type metrics struct {
	resolverResponse *prometheus.GaugeVec
	resolverRTT      *prometheus.GaugeVec
	lookupSuccess    *prometheus.GaugeVec
	lookupNumAnswers *prometheus.GaugeVec
}

// newMetrics creates all the metrics that will be exposed for scraping and
// registers them with reg.
func newMetrics(reg prometheus.Registerer) *metrics {
	f := promauto.With(reg)
	gauge := func(name, help string, labels ...string) *prometheus.GaugeVec {
		return f.NewGaugeVec(prometheus.GaugeOpts{Namespace: namespace, Name: name, Help: help}, labels)
	}
	return &metrics{
		lookupNumAnswers: gauge("lookup_num_answers",
			"The number of DNS Answers received for a given lookup.",
			"nameserver", "domain", "rrtype"),
		lookupSuccess: gauge("lookup_success",
			"Returns 1 (True) if the lookup returned at least 1 answer.",
			"nameserver", "domain"),
		resolverResponse: gauge("resolver_responded",
			"Returns 1 (True) if the DNS Resolver responded with an answer.",
			"nameserver"),
		resolverRTT: gauge("resolver_rtt",
			"The Round Trip Time in seconds for the DNS Resolver to respond.",
			"nameserver"),
	}
}
