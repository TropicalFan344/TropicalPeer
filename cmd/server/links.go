package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"TropicalPeer/internal/portmap"
	"TropicalPeer/internal/rendezvous"
	"TropicalPeer/internal/server"
)

type linkFlags struct {
	domain   *string
	web      *string
	cert     *string
	key      *string
	plain    *bool
	webURL   *string
	publicIP *string
	turnPort *int
	turnHost *string
	relay    *string
	allowLAN *bool
	origins  *string
	acmeDir  *string
	duck     *string
	cf       *string

	cfTURNKey   *string
	cfTURNToken *string

	// set by start
	foundIP net.IP
	checks  []reachCheck
}

func (f *linkFlags) register() {
	f.domain = flag.String("domain", "", "public name of this server (enables share by link; gets a Let's Encrypt certificate unless -cert or -web-plain)")
	f.web = flag.String("web", ":443", "address for the HTTPS receiver page and signaling")
	f.cert = flag.String("cert", "", "TLS certificate file (instead of Let's Encrypt)")
	f.key = flag.String("key", "", "TLS key file, with -cert")
	f.plain = flag.Bool("web-plain", false, "serve plain HTTP on -web, for running behind a reverse proxy that does HTTPS")
	f.webURL = flag.String("web-url", "", "where links point (default https://<domain>/r/)")
	f.publicIP = flag.String("public-ip", "", "this server's public IPv4 address, for the TURN relay (default: from the router with -upnp, else from DNS)")
	f.turnPort = flag.Int("turn-port", 3478, "TURN/STUN port (UDP and TCP); 0 = no TURN relay here, only Cloudflare's (needs its key)")
	f.turnHost = flag.String("turn-host", "", "host name or IP browsers use for TURN/STUN (default -domain)")
	f.relay = flag.String("turn-relay", "40100-40119", "UDP port range for TURN relay allocations")
	f.allowLAN = flag.Bool("turn-allow-lan", false, "let the TURN relay reach any private address (without it, only the addresses a link's own sender and browser connect from)")
	f.origins = flag.String("web-origins", "", "comma-separated extra origins allowed to use signaling (a separately hosted receiver page)")
	f.duck = flag.String("duckdns-token", os.Getenv("DUCKDNS_TOKEN"), "DuckDNS token (default $DUCKDNS_TOKEN): with a .duckdns.org -domain, keeps its address current and gets the certificate through DNS, so port 443 needn't be reachable")
	f.cf = flag.String("cloudflare-token", os.Getenv("CLOUDFLARE_API_TOKEN"), "Cloudflare API token that may edit the zone's DNS (default $CLOUDFLARE_API_TOKEN): with a -domain on Cloudflare, keeps its A record on this network's address and gets the certificate through DNS, so port 443 needn't be reachable")
	f.cfTURNKey = flag.String("cloudflare-turn-key", os.Getenv("CLOUDFLARE_TURN_KEY_ID"), "Cloudflare Realtime TURN key ID (default $CLOUDFLARE_TURN_KEY_ID): with its API token, devices and browsers that can't connect directly also get Cloudflare's TURN relay")
	f.cfTURNToken = flag.String("cloudflare-turn-token", os.Getenv("CLOUDFLARE_TURN_API_TOKEN"), "API token of the Cloudflare TURN key (default $CLOUDFLARE_TURN_API_TOKEN)")
	dir, _ := os.UserConfigDir()
	f.acmeDir = flag.String("acme-dir", filepath.Join(dir, "TropicalPeer", "acme"), "where Let's Encrypt certificates are kept")
}

func (f *linkFlags) enabled() bool { return *f.domain != "" }

// applyConfig takes the keys the flags and environment left unset from the
// config file.
func (f *linkFlags) applyConfig(c serverConfig) {
	fill(f.cf, c.CloudflareAPIToken)
	fill(f.duck, c.DuckDNSToken)
	fill(f.cfTURNKey, c.CloudflareTURNKeyID)
	fill(f.cfTURNToken, c.CloudflareTURNAPIToken)
}

// cloudflareTURN is Cloudflare's TURN relay, when its key is set and works.
func (f *linkFlags) cloudflareTURN(ctx context.Context, logger *log.Logger) *server.CloudflareTURN {
	key, token := *f.cfTURNKey, *f.cfTURNToken
	if key == "" && token == "" {
		return nil
	}
	if key == "" || token == "" {
		logger.Printf("cloudflare turn: needs both the key ID and its API token; not using it")
		return nil
	}
	cf := &server.CloudflareTURN{KeyID: key, Token: token, TTL: cloudflareTURNLife}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := cf.Check(cctx); err != nil {
		logger.Printf("%v; not using it", err)
		return nil
	}
	logger.Printf("cloudflare turn: relay on for devices and links")
	return cf
}

// cloudflareTURNLife is how long Cloudflare TURN credentials last; the
// server revokes them sooner, once their session ends.
const cloudflareTURNLife = 12 * time.Hour

// start serves the receiver page and signaling, and the TURN relay. It
// returns the extra ports to forward.
// relayRate caps each TURN allocation in bytes per second (0 = unlimited).
// cf is Cloudflare's TURN relay (nil = none), offered next to this server's.
func (f *linkFlags) start(ctx context.Context, logger *log.Logger, srv *server.Server, upnp bool, relayRate int64, cf *server.CloudflareTURN) ([]portmap.Spec, error) {
	webHost, webPortStr, err := net.SplitHostPort(*f.web)
	if err != nil {
		return nil, fmt.Errorf("bad -web %q: %v", *f.web, err)
	}
	webPort, _ := strconv.Atoi(webPortStr)
	localTURN := *f.turnPort != 0
	if !localTURN && cf == nil {
		return nil, errors.New("-turn-port 0 turns this server's TURN relay off, which needs a working Cloudflare TURN key instead")
	}
	var lo, hi int
	if _, err := fmt.Sscanf(*f.relay, "%d-%d", &lo, &hi); localTURN && (err != nil || lo <= 0 || hi < lo || hi > 65535) {
		return nil, fmt.Errorf("bad -turn-relay %q", *f.relay)
	}

	webURL := *f.webURL
	if webURL == "" {
		scheme, defPort := "https://", 443
		if *f.plain {
			scheme, defPort = "http://", 80
		}
		webURL = scheme + *f.domain
		if webPort != defPort {
			webURL += ":" + webPortStr
		}
		webURL += "/r/"
	}
	if !strings.HasSuffix(webURL, "/") {
		webURL += "/"
	}

	// With a DNS provider's API, point the name here first: finding the
	// public address may look the name up.
	var dc *dnsCert
	if p := f.dnsProvider(); p != nil {
		dc = &dnsCert{domain: *f.domain, dir: *f.acmeDir, dns: p, logger: logger}
		if err := p.updateIP(ctx); err != nil {
			logger.Printf("%s: %v", p.label(), err)
		}
	}

	ip, err := f.findPublicIP(ctx, upnp)
	if err != nil {
		return nil, err
	}
	turnHost := *f.turnHost
	if turnHost == "" {
		turnHost = *f.domain
	}
	var t *server.TURN
	if localTURN {
		t, err = server.StartTURN(server.TURNConfig{
			Port: *f.turnPort, Host: turnHost, PublicIP: ip,
			RelayMin: lo, RelayMax: hi, AllowLAN: *f.allowLAN, Rate: relayRate,
			Session: srv.TURNSession,
		})
		if err != nil {
			return nil, err
		}
		go func() { <-ctx.Done(); t.Close() }()
		if *f.publicIP == "" {
			go keepPublicIP(ctx, logger, t, upnp)
		}
	}

	// Browsers get both relays when there are both: this server's is close
	// by, Cloudflare's doesn't depend on this network.
	ice := func(session string) []rendezvous.ICEServer {
		var servers []rendezvous.ICEServer
		if t != nil {
			servers = append(servers, t.ICE(session)...)
		}
		if cf != nil {
			servers = append(servers, cf.ICE(session)...)
		}
		return servers
	}
	links := &server.Links{WebURL: webURL, ICE: ice}
	for _, o := range strings.Split(*f.origins, ",") {
		if o = strings.TrimSpace(o); o != "" {
			links.Origins = append(links.Origins, o)
		}
	}
	srv.Links = links

	if dc != nil {
		go dc.keepIP(ctx)
	}
	hs := &http.Server{Addr: *f.web, Handler: srv.WebHandler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { <-ctx.Done(); hs.Close() }()
	switch {
	case *f.plain:
		go func() { logErr(logger, hs.ListenAndServe()) }()
	case *f.cert != "":
		go func() { logErr(logger, hs.ListenAndServeTLS(*f.cert, *f.key)) }()
	case dc != nil:
		if err := dc.start(ctx); err != nil {
			return nil, fmt.Errorf("certificate: %w", err)
		}
		hs.TLSConfig = &tls.Config{GetCertificate: dc.getCertificate, MinVersion: tls.VersionTLS12}
		go func() { logErr(logger, hs.ListenAndServeTLS("", "")) }()
	default:
		m := &autocert.Manager{
			Prompt:     autocert.AcceptTOS,
			HostPolicy: autocert.HostWhitelist(*f.domain),
			Cache:      autocert.DirCache(*f.acmeDir),
		}
		hs.TLSConfig = m.TLSConfig()
		hs.TLSConfig.MinVersion = tls.VersionTLS12
		go func() { logErr(logger, hs.ListenAndServeTLS("", "")) }()
	}
	f.foundIP = ip
	var specs []portmap.Spec
	// On loopback the page is behind a local proxy such as cloudflared, so
	// its port isn't forwarded.
	if ip := net.ParseIP(webHost); webHost != "localhost" && (ip == nil || !ip.IsLoopback()) {
		f.checks = []reachCheck{{"TCP", webPort}}
		specs = []portmap.Spec{{Protocol: "TCP", Port: webPort}}
	}
	if !localTURN {
		logger.Printf("links: receiver page at %s, relay through Cloudflare only (public %s)", webURL, ip)
		return specs, nil
	}
	logger.Printf("links: receiver page at %s, TURN on %s:%d (relay %s, public %s)", webURL, turnHost, *f.turnPort, *f.relay, ip)
	f.checks = append(f.checks, reachCheck{"TCP", *f.turnPort}, reachCheck{"STUN", *f.turnPort})
	specs = append(specs, portmap.Spec{Protocol: "UDP", Port: *f.turnPort}, portmap.Spec{Protocol: "TCP", Port: *f.turnPort})
	for p := lo; p <= hi; p++ {
		specs = append(specs, portmap.Spec{Protocol: "UDP", Port: p})
	}
	return specs, nil
}

// dnsProvider is the DNS API to keep the name on this network's address
// with, and to get the certificate with unless -cert or -web-plain:
// DuckDNS for a .duckdns.org name with its token, else Cloudflare with a
// token. Nil without one.
func (f *linkFlags) dnsProvider() dnsProvider {
	switch {
	case isDuckDNS(*f.domain) && *f.duck != "":
		return &duckDNS{domain: *f.domain, token: *f.duck}
	case *f.cf != "":
		return &cloudflare{domain: *f.domain, token: *f.cf}
	}
	return nil
}

func (f *linkFlags) findPublicIP(ctx context.Context, upnp bool) (net.IP, error) {
	if *f.publicIP != "" {
		ip := net.ParseIP(*f.publicIP).To4()
		if ip == nil {
			return nil, fmt.Errorf("bad -public-ip %q", *f.publicIP)
		}
		return ip, nil
	}
	if upnp {
		dctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		r, err := portmap.Discover(dctx)
		cancel()
		if err == nil {
			return net.IP(r.ExternalIP.AsSlice()).To4(), nil
		}
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", *f.domain)
	if err == nil && len(ips) > 0 {
		return ips[0], nil
	}
	// A name just made may not resolve yet; ask from outside instead.
	if ip, err2 := publicIPv4(ctx); err2 == nil {
		return ip, nil
	}
	return nil, fmt.Errorf("can't find this server's public address: pass -public-ip (%v)", err)
}

// publicIPCheckEvery is how often the relay looks for a new public address.
// Until it notices, relayed links can't connect.
const publicIPCheckEvery = 2 * time.Minute

// keepPublicIP follows this network's public address: a home connection's
// changes now and then, and relay allocations must announce the current one.
func keepPublicIP(ctx context.Context, logger *log.Logger, t *server.TURN, upnp bool) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(publicIPCheckEvery):
		}
		ip, err := currentPublicIP(ctx, upnp)
		if err != nil {
			if ctx.Err() == nil {
				logger.Printf("relay: %v", err)
			}
			continue
		}
		if old := t.PublicIP(); !ip.Equal(old) {
			logger.Printf("relay: public address changed from %s to %s", old, ip)
			t.SetPublicIP(ip)
		}
	}
}

// currentPublicIP asks the router (with -upnp) or a service on the internet;
// not DNS, which lags behind a change.
func currentPublicIP(ctx context.Context, upnp bool) (net.IP, error) {
	if upnp {
		dctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		r, err := portmap.Discover(dctx)
		cancel()
		if err == nil {
			return net.IP(r.ExternalIP.AsSlice()).To4(), nil
		}
	}
	return publicIPv4(ctx)
}

func logErr(logger *log.Logger, err error) {
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Printf("links: web: %v", err)
	}
}
