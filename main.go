package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"codeberg.org/miekg/dns"
	"github.com/Masterminds/log-go"
	"github.com/crooks/dns_exporter/config"
	loglevel "github.com/crooks/log-go-level"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const probeInterval = 60 * time.Second

const homePage = `<html>
<head><title>DNS Exporter</title></head>
<body>
<h1>DNS Exporter</h1>
<p><a href='/metrics'>Metrics</a></p>
</body>
</html>`

// setupLogging sets the global log level from the config, or to debug if
// the -debug flag was given.
func setupLogging(levelStr string, debug bool) {
	level, err := loglevel.ParseLevel(levelStr)
	if err != nil {
		level = log.InfoLevel
		defer log.Warnf("Invalid log level %q, using info", levelStr)
	}
	if debug && level > log.DebugLevel {
		level = log.DebugLevel
	}
	log.Current = log.StdLogger{Level: level}
}

// newMux returns the HTTP handler that serves scrape requests and a homepage.
func newMux(gatherer prometheus.Gatherer) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(gatherer, promhttp.HandlerOpts{}))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write([]byte(homePage)); err != nil {
			log.Warnf("Error on returning homepage: %s", err)
		}
	})
	return mux
}

func main() {
	flags, err := config.ParseFlags(os.Args[1:])
	if err != nil {
		os.Exit(2)
	}
	cfg, err := config.ParseConfig(flags.Config)
	if err != nil {
		log.Fatalf("Unable to parse config file: %v", err)
	}
	setupLogging(cfg.Logging.LevelStr, flags.Debug)

	targets := make(map[string][]string, len(cfg.Resolve))
	for domain, item := range cfg.Resolve {
		targets[domain] = item.Nameservers
	}
	p := &prober{
		client:  new(dns.Client),
		metrics: newMetrics(prometheus.DefaultRegisterer),
		targets: targets,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go p.run(ctx, probeInterval)

	srv := &http.Server{
		Addr:              cfg.ListenAddress(),
		Handler:           newMux(prometheus.DefaultGatherer),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Warnf("HTTP server shutdown: %v", err)
		}
	}()

	log.Infof("Starting HTTP server on: %s", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("HTTP listener failed: %v", err)
	}
	log.Info("Shut down")
}
