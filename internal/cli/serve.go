package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/291-Group/LAN-Orangutan/internal/api"
	"github.com/291-Group/LAN-Orangutan/internal/auth"
	"github.com/291-Group/LAN-Orangutan/internal/config"
	"github.com/291-Group/LAN-Orangutan/internal/network"
	"github.com/291-Group/LAN-Orangutan/internal/notify"
	"github.com/291-Group/LAN-Orangutan/internal/update"
	"github.com/291-Group/LAN-Orangutan/internal/web"
)

var (
	servePort          int
	serveBind          string
	serveAllowInsecure bool
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start the web server",
	Long:  `Start the LAN Orangutan web server with REST API and dashboard.`,
	Args:  cobra.NoArgs,
	RunE:  runServe,
}

func init() {
	serveCmd.Flags().IntVarP(&servePort, "port", "p", 0, "Port to listen on (default from config)")
	serveCmd.Flags().StringVarP(&serveBind, "bind", "b", "", "Address to bind to (default from config)")
	serveCmd.Flags().BoolVar(&serveAllowInsecure, "allow-insecure", false,
		"Permit binding to the network without a password (not recommended)")
}

func runServe(cmd *cobra.Command, args []string) error {
	// Flags parsed cleanly, so anything that fails from here is a runtime
	// problem, not a usage error. Report it without the flag listing.
	cmd.SilenceUsage = true

	// Repair any out-of-range scan timings before they are used, so a config
	// typo cannot silently switch off the background scanner or rate limiting.
	for _, note := range cfg.Normalize() {
		fmt.Fprintf(os.Stderr, "config: %s\n", note)
	}

	// Use flags or config
	port := cfg.Server.Port
	if servePort > 0 {
		port = servePort
	}
	bind := cfg.Server.BindAddress
	if serveBind != "" {
		bind = serveBind
	}

	// Flags win over the config file and environment, and are written back so
	// everything that reads cfg later (/api/status, the loopback check) sees
	// the address actually in use.
	cfg.Server.Port = port
	cfg.Server.BindAddress = bind
	if serveAllowInsecure {
		cfg.Server.AllowInsecure = true
	}

	store, err := openStore()
	if err != nil {
		return err
	}
	// Apply the retention window and device cap, preferring a UI override over
	// the config default. This heals an existing install on startup and then
	// bounds the list on every scan.
	if err := store.SetLimits(
		store.RetentionDaysOrDefault(cfg.Storage.RetentionDays),
		store.MaxDevicesOrDefault(cfg.Storage.MaxDevices),
	); err != nil {
		return fmt.Errorf("failed to apply storage limits: %w", err)
	}

	password, ignoredPassword := authPassword(cfg)
	cfg.Server.Password = password

	authn, err := auth.New(password, cfg.SessionTTL())
	if err != nil {
		return fmt.Errorf("failed to set up authentication: %w", err)
	}
	authn.SetSetupRequired(cfg.RequiresSetup())
	authn.SetTrustedProxies(cfg.Server.TrustedProxies)

	// An API token, if one has been created, lets scripts and agents reach the
	// API without borrowing a browser session. Only its hash is on disk.
	authn.WatchAPITokenFile(cfg.APITokenFile())
	// enable_api = false means scripts may not use the API at all. The routes
	// stay up for the dashboard, which calls them from the browser session.
	authn.SetTokenAccess(cfg.Server.EnableAPI)
	if !cfg.Server.EnableAPI {
		fmt.Println("API tokens are not accepted (enable_api is off); the API is reachable from the dashboard only")
	}

	// Create HTTP handler
	mux := http.NewServeMux()

	webHandler := web.NewHandler(store, cfg, authn, Version)
	apiHandler := api.NewHandler(store, cfg, authn)
	apiHandler.SetVersion(Version)

	// Keep the device list current on its own: re-scan the detected networks
	// every scan_interval seconds. Without this the list only changes when
	// someone clicks Scan, so "auto-refresh" would only ever re-draw the same
	// stored results. Cancelling scanCtx at shutdown stops the scheduler and
	// cancels any scan already in flight. The ticker always runs so continuous
	// scanning can be switched on and off from the UI at runtime; the scanner
	// itself skips scans while the setting is off (default comes from config).
	scanCtx, scanCancel := context.WithCancel(context.Background())
	defer scanCancel()
	apiHandler.SetScanContext(scanCtx)
	apiHandler.StartBackgroundScanner(scanCtx)
	// Asks GitHub nothing unless the user has turned the update check on.
	go update.Run(scanCtx, update.Client{}, store)

	// Protected routes.
	mux.Handle("/api/", authn.Middleware(apiHandler))
	mux.Handle(auth.MetricsPath, authn.Middleware(http.HandlerFunc(apiHandler.Metrics)))
	mux.Handle("/", authn.Middleware(webHandler))

	// Public routes. Static assets stay open so the login and setup pages can
	// style themselves, and those forms must be reachable while signed out.
	mux.Handle("/static/", webHandler.StaticHandler())
	mux.HandleFunc(auth.LoginPath, webHandler.HandleLogin)
	mux.HandleFunc(auth.LogoutPath, webHandler.HandleLogout)
	mux.HandleFunc(auth.SetupPath, webHandler.HandleSetup(func(hash string) error {
		return auth.SaveHash(cfg.PasswordFile(), hash)
	}))

	// Create server. JoinHostPort rather than "host:port": an IPv6 address
	// contains colons of its own and has to be bracketed.
	addr := net.JoinHostPort(bind, strconv.Itoa(port))
	server := &http.Server{
		Addr: addr,
		// guardHost wraps the mux to reject DNS rebinding when bound to loopback.
		Handler:      securityHeaders(guardHost(cfg.IsLoopbackBind(), mux)),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Claim the port before announcing anything. Printing "Starting..." and the
	// whole status banner first means a failure to bind reads as though the
	// server came up and then died.
	listener, err := net.Listen(listenNetwork(bind), addr)
	if err != nil {
		if isAddrInUse(err) {
			return fmt.Errorf("port %d is already in use. Stop whatever is using it, or choose another with --port", port)
		}
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	// Handle shutdown gracefully
	done := make(chan bool, 1)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-quit
		fmt.Println("\nShutting down server...")
		scanCancel() // stop the background scanner promptly

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		server.SetKeepAlivesEnabled(false)
		if err := server.Shutdown(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "Error shutting down: %v\n", err)
		}

		// Let webhook deliveries already in flight finish, bounded so a
		// receiver that never answers cannot hold the exit.
		if !notify.Wait(15 * time.Second) {
			fmt.Fprintln(os.Stderr, "Some webhook notifications were still being sent and were abandoned.")
		}

		// scanCancel above cancels the context of any scan in flight, which
		// kills its nmap child and lets the job return. Wait for that goroutine
		// to unwind so we do not exit mid-write, bounded so a stuck scan cannot
		// block shutdown forever.
		scansDone := make(chan struct{})
		go func() {
			apiHandler.WaitForScans()
			close(scansDone)
		}()
		select {
		case <-scansDone:
		case <-time.After(5 * time.Second):
		}

		close(done)
	}()

	fmt.Printf("Starting LAN Orangutan server on http://%s\n", addr)

	// Be explicit about who can reach this and whether it is protected, so
	// nobody has to guess at their own exposure.
	if cfg.IsLoopbackBind() {
		fmt.Println("Reachable from: this machine only")
	} else {
		// Name the actual addresses. "0.0.0.0" tells the user nothing about
		// which networks they have just published this on.
		reachable := listenAddresses(bind, port)
		if len(reachable) == 0 {
			fmt.Printf("Reachable from: any machine that can reach %s\n", bind)
		} else {
			fmt.Println("Reachable at:")
			for _, a := range reachable {
				fmt.Printf("  http://%s\n", a)
			}
		}
	}

	switch {
	case cfg.Server.AllowInsecure:
		fmt.Println("Password:       OFF (allow_insecure is set: anyone who can reach this address has full access)")
		if ignoredPassword != "" {
			fmt.Printf("                %s is being ignored because allow_insecure is set\n", ignoredPassword)
		}
	case authn.NeedsSetup():
		fmt.Println("Password:       not set yet, open the page above to create one")
	case authn.Enabled():
		fmt.Println("Password:       required")
	case cfg.IsLoopbackBind():
		fmt.Println("Password:       not set (not needed while local only)")
	default:
		fmt.Println("Password:       NOT SET, and this server is exposed to the network")
	}

	// A container attached to Docker's own network cannot see the LAN, and the
	// virtual gateway answers probes for addresses that do not exist. Say so
	// before the user runs a scan and trusts the results.
	if detected, err := network.DetectNetworks(); err == nil {
		detected = network.WithConfigured(detected, networkFilter(store, cfg))
		if warning := network.IsolationWarning(detected); warning != "" {
			fmt.Println()
			fmt.Println("  ┌─────────────────────────────────────────────────────────────┐")
			fmt.Println("  │  WARNING: no access to your local network                   │")
			fmt.Println("  └─────────────────────────────────────────────────────────────┘")
			fmt.Println()
			fmt.Println("  This container can only see Docker's own network.")
			fmt.Println("  Scans will miss your real devices, and may report devices that")
			fmt.Println("  do not exist, because Docker's gateway answers on their behalf.")
			fmt.Println()
			fmt.Println("  Linux:           use host networking (see docker-compose.yml)")
			fmt.Println("  macOS / Windows: Docker cannot reach your LAN at all.")
			fmt.Println("                   Run LAN Orangutan directly instead.")
			fmt.Println()
		}
	}

	fmt.Println("Press Ctrl+C to stop")

	if err := server.Serve(listener); err != http.ErrServerClosed {
		return fmt.Errorf("server error: %w", err)
	}

	<-done
	fmt.Println("Server stopped")
	return nil
}

// isAddrInUse reports whether err is the operating system refusing a port
// because something else already holds it.
func isAddrInUse(err error) bool {
	return errors.Is(err, syscall.EADDRINUSE)
}

// securityHeaders stops the browser sending this instance's address to any
// site the user follows a link to (GitHub, a contributor's profile on the
// Thanks page). The address is usually a private LAN IP or hostname; nobody
// outside the network needs it, and the app never reports anything about
// itself. It also sets the headers that stop other sites framing the pages.
//
// The referrer policy is same-origin, not no-referrer. Both keep the address
// from leaving the site, but no-referrer also makes browsers serialize the
// Origin header as "null" on same-origin form posts and fetch calls. Browsers
// omit Sec-Fetch-Site on plain HTTP to anything but localhost, so there the
// CSRF check has only Origin to go on, and "null" read as a cross-site
// request: signing in over http from another machine got "forbidden:
// cross-site form submission" (GitHub #72).
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Referrer-Policy", "same-origin")
		// No other site may show these pages inside a frame of its own, where
		// it could lay a decoy over the dashboard and steer a click onto
		// Delete or Restore.
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		// Files are only ever what their Content-Type says.
		h.Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

// guardHost rejects requests whose Host header is not a loopback identifier,
// but only when the server is bound to loopback.
//
// This closes a DNS rebinding vector. A malicious website can point its own
// hostname at 127.0.0.1 and, from the victim's browser, reach a dashboard bound
// to loopback that requires no password because it believed it was private.
// Such a request arrives with the attacker's hostname in the Host header, never
// a loopback address, so checking the Host turns it away.
//
// It applies to loopback binds only. On a network bind the Host is legitimately
// the server's LAN address or hostname, which cannot be enumerated here; that
// mode is protected instead by the password and the SameSite=Lax cookie, which
// a rebound cross-site request does not carry.
func guardHost(loopbackBind bool, next http.Handler) http.Handler {
	if !loopbackBind {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hostIsLoopback(r.Host) {
			http.Error(w, "forbidden: unexpected Host header", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// hostIsLoopback reports whether an HTTP Host header names the local machine.
// The Host may carry a port and an IPv6 literal may be bracketed, both of which
// are stripped before the address is examined.
func hostIsLoopback(host string) bool {
	hostname := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		hostname = h
	}
	hostname = strings.TrimPrefix(strings.TrimSuffix(hostname, "]"), "[")

	if strings.EqualFold(hostname, "localhost") {
		return true
	}
	ip := net.ParseIP(hostname)
	return ip != nil && ip.IsLoopback()
}

// listenNetwork picks the address family to listen on.
//
// Go treats "0.0.0.0" as a wildcard and answers it with a dual-stack IPv6
// socket, so a user who asked for an IPv4 address would also be listening on
// every IPv6 address the machine holds. On a home network IPv4 sits behind NAT
// while IPv6 frequently does not, so that quietly turns a LAN service into one
// that may be reachable from the internet.
//
// Bind the family that was actually requested. "::" still gives both, for
// anyone who wants that.
func listenNetwork(bind string) string {
	ip := net.ParseIP(strings.Trim(bind, "[]"))
	switch {
	case ip == nil:
		return "tcp" // a hostname; let the resolver decide
	case ip.To4() != nil:
		return "tcp4"
	default:
		return "tcp6"
	}
}

// listenAddresses returns the addresses this machine can actually be reached on
// for a wildcard bind, so the startup banner can name them instead of printing
// "0.0.0.0" and leaving the user to guess.
func listenAddresses(bind string, port int) []string {
	ip := net.ParseIP(strings.Trim(bind, "[]"))
	if ip != nil && !ip.IsUnspecified() {
		return []string{net.JoinHostPort(bind, fmt.Sprint(port))}
	}

	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}

	wantV4 := ip == nil || ip.To4() != nil
	var out []string
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.IsLoopback() || n.IP.IsLinkLocalUnicast() {
			continue
		}
		isV4 := n.IP.To4() != nil
		if isV4 != wantV4 {
			continue
		}
		out = append(out, net.JoinHostPort(n.IP.String(), fmt.Sprint(port)))
	}
	return out
}

// authPassword decides which password, if any, protects this instance, and
// names anything it deliberately ignored so the startup banner can say so.
//
// A password from the config file or environment wins over one created through
// the setup page, which lives in the data dir. allow_insecure means what the
// docs say, no password protection at all, so it wins over both. It has to: the
// setup-page password is easy to forget you ever created, and a user who set one
// on first visit and later opted out (a container behind a reverse proxy, say)
// otherwise found the flag did nothing. Setup was skipped, but the old hash still
// gated every page and sent them to the login screen. That was GitHub #45.
func authPassword(cfg *config.Config) (password, ignored string) {
	stored := auth.LoadHash(cfg.PasswordFile())
	if cfg.Server.AllowInsecure {
		switch {
		case cfg.Server.Password != "":
			return "", "The configured password"
		case stored != "":
			return "", "The password created through the setup page"
		}
		return "", ""
	}
	if cfg.Server.Password != "" {
		return cfg.Server.Password, ""
	}
	return stored, ""
}
