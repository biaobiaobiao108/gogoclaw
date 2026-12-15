// GoGoClaw Web Console - Web-based chat and management interface
//
// Provides a web UI for chatting with GoGoClaw via the Pico Channel WebSocket,
// with configuration management and gateway process control.
//
// Usage:
//
//	go build -o gogoclaw-web ./web/backend/
//	./gogoclaw-web [config.json]
//	./gogoclaw-web -public config.json

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	"github.com/biaobiaobiao108/gogoclaw/pkg/fileutil"
	"github.com/biaobiaobiao108/gogoclaw/pkg/instance"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/web/backend/api"
	"github.com/biaobiaobiao108/gogoclaw/web/backend/dashboardauth"
	"github.com/biaobiaobiao108/gogoclaw/web/backend/launcherconfig"
	"github.com/biaobiaobiao108/gogoclaw/web/backend/middleware"
	"github.com/biaobiaobiao108/gogoclaw/web/backend/utils"
)

const (
	appName = "GoGoClaw"

	logPath   = "logs"
	panicFile = "launcher_panic.log"
)

var (
	appVersion = config.Version

	servers    []*http.Server
	serverAddr string
	// browserLaunchURL is opened by openBrowser() when local browser launch is enabled.
	browserLaunchURL string
	apiHandler       *api.Handler

	noBrowser *bool
)

func main() {
	port := flag.String("port", "18800", "Port to listen on")
	host := flag.String("host", "", "Host to listen on (overrides -public when set)")
	public := flag.Bool("public", false, "Listen on all interfaces (dual-stack) instead of localhost only")
	noBrowser = flag.Bool("no-browser", false, "Do not auto-open browser on startup")

	var debug bool
	flag.BoolVar(&debug, "d", false, "Enable debug logging")
	flag.BoolVar(&debug, "debug", false, "Enable debug logging")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "%s Launcher - Web console and gateway manager\n\n", appName)
		fmt.Fprintf(os.Stderr, "Usage: %s [options] [config.json]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Arguments:\n")
		fmt.Fprintf(os.Stderr, "  config.json    Path to the configuration file (default: ~/.gogoclaw/config.json)\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nExamples:\n")
		fmt.Fprintf(os.Stderr, "  %s\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "      Use the default config path\n")
		fmt.Fprintf(os.Stderr, "  %s ./config.json\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "      Specify a config file\n")
		fmt.Fprintf(
			os.Stderr,
			"  %s -public ./config.json\n",
			os.Args[0],
		)
		fmt.Fprintf(os.Stderr, "      Allow access from other devices on the local network\n")
		fmt.Fprintf(os.Stderr, "  %s -host :: ./config.json\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "      Bind launcher host explicitly with exact host semantics\n")
		fmt.Fprintf(os.Stderr, "  %s -d ./config.json\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "      Run in the terminal with debug logs enabled\n")
	}
	flag.Parse()

	// Initialize logger
	picoHome := utils.GetGogoclawHome()

	f := filepath.Join(picoHome, logPath, panicFile)
	panicFunc, err := logger.InitPanic(f)
	if err != nil {
		panic(fmt.Sprintf("error initializing panic log: %v", err))
	}
	defer panicFunc()

	if debug {
		logger.SetLevel(logger.DEBUG)
	}

	// Resolve config path
	configPath := utils.GetDefaultConfigPath()
	if flag.NArg() > 0 {
		configPath = flag.Arg(0)
	}

	absPath, err := filepath.Abs(configPath)
	if err != nil {
		logger.Fatalf("Failed to resolve config path: %v", err)
	}
	if err := setLauncherConfigPath(absPath); err != nil {
		logger.Fatalf("Failed to set config path: %v", err)
	}
	launcherLock, err := instance.AcquireLauncherLock(picoHome)
	if errors.Is(err, fileutil.ErrFileLockHeld) {
		logger.Fatalf("Another %s launcher is already using %s", appName, picoHome)
	}
	if err != nil {
		logger.Fatalf("Failed to acquire launcher lock for %s: %v", picoHome, err)
	}
	defer func() {
		if err := launcherLock.Release(); err != nil {
			logger.WarnC("web", fmt.Sprintf("Failed to release launcher lock: %v", err))
		}
	}()
	err = utils.EnsureOnboarded(absPath)
	if err != nil {
		logger.Errorf("Warning: Failed to initialize %s config automatically: %v", appName, err)
	}
	if !debug {
		logger.SetLevelFromString(config.ResolveGatewayLogLevel(absPath))
	}

	logger.InfoC("web", fmt.Sprintf("%s launcher starting (version %s)...", appName, appVersion))
	logger.InfoC("web", fmt.Sprintf("%s Home: %s", appName, picoHome))
	if debug {
		logger.InfoC("web", "Debug mode enabled")
		logger.DebugC(
			"web",
			fmt.Sprintf(
				"Launcher flags: host=%q public=%t no_browser=%t config=%s",
				*host,
				*public,
				*noBrowser,
				absPath,
			),
		)
	}

	var explicitPort bool
	var explicitPublic bool
	var explicitHost bool
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "port":
			explicitPort = true
		case "host":
			explicitHost = true
		case "public":
			explicitPublic = true
		}
	})

	launcherPath := launcherconfig.PathForAppConfig(absPath)
	launcherCfg, err := launcherconfig.Load(launcherPath, launcherconfig.Default())
	if err != nil {
		logger.ErrorC("web", fmt.Sprintf("Warning: Failed to load %s: %v", launcherPath, err))
		launcherCfg = launcherconfig.Default()
	}
	externalAccessCfg, err := launcherconfig.LoadExternalAccessEnv()
	if err != nil {
		logger.Fatalf("Invalid launcher environment configuration: %v", err)
	}
	externalAccess, err := middleware.NewExternalAccess(
		externalAccessCfg.PublicURL,
		externalAccessCfg.TrustedProxyCIDRs,
	)
	if err != nil {
		logger.Fatalf("Invalid launcher reverse proxy configuration: %v", err)
	}

	effectivePort := *port
	effectivePublic := *public
	if !explicitPort {
		effectivePort = strconv.Itoa(launcherCfg.Port)
	}
	if !explicitPublic {
		effectivePublic = launcherCfg.Public
	}
	envHost := strings.TrimSpace(os.Getenv(launcherconfig.EnvLauncherHost))

	hostInput, hostOverrideActive, err := resolveLauncherHostInput(*host, explicitHost, envHost)
	if err != nil {
		logger.Fatalf("Invalid host %q: %v", firstNonEmpty(strings.TrimSpace(*host), envHost), err)
	}
	if hostOverrideActive {
		effectivePublic = false
	}

	if !explicitHost && hostOverrideActive {
		logger.InfoC("web", "Using launcher host from environment GOGOCLAW_LAUNCHER_HOST")
	}

	if hostOverrideActive && explicitPublic {
		logger.InfoC("web", "Ignoring -public because launcher host was explicitly set")
	}

	if decision := launcherAllowlistBypassLogPolicy(hostInput, effectivePublic, launcherCfg); decision.emit {
		switch decision.level {
		case logger.WARN:
			logger.WarnC("web", decision.message)
		default:
			logger.InfoC("web", decision.message)
		}
	}

	portNum, err := strconv.Atoi(effectivePort)
	if err != nil || portNum < 1 || portNum > 65535 {
		if err == nil {
			err = errors.New("must be in range 1-65535")
		}
		logger.Fatalf("Invalid port %q: %v", effectivePort, err)
	}

	openResult, err := openLauncherListeners(hostInput, effectivePublic, effectivePort)
	if err != nil {
		if plan, planErr := buildLauncherPlan(hostInput, effectivePublic); planErr == nil {
			if dashboardURL, ok := existingLauncherDashboardURL(plan.ProbeHost, effectivePort); ok {
				logger.InfoC("web", fmt.Sprintf("%s dashboard is already running at %s", appName, dashboardURL))
				browserLaunchURL = dashboardURL
				if !*noBrowser {
					if browserErr := openBrowser(); browserErr != nil {
						logger.Errorf("Warning: Failed to open the existing dashboard: %v", browserErr)
					}
				} else {
					fmt.Printf("  Dashboard already running: %s\n", dashboardURL)
				}
				return
			}
		}
		logger.Fatalf(
			"Failed to open launcher listener(s): %v. Port %s may already be in use; stop the other process or start with -port <port>.",
			err,
			effectivePort,
		)
	}
	listeners := openResult.Listeners

	dashboardSessions := middleware.NewLauncherDashboardSessions()

	// Open the bcrypt password store (creates the DB file on first run).
	authStore, authStoreErr := dashboardauth.New(picoHome)
	if authStoreErr != nil {
		logger.Fatalf("Dashboard auth store setup failed: %v", authStoreErr)
	}
	defer authStore.Close()
	passwordStore := api.PasswordStore(authStore)

	migrationResult, migrationErr := launcherconfig.MigrateLegacyLauncherToken(
		context.Background(),
		passwordStore,
		launcherPath,
		launcherCfg,
	)
	if migrationErr != nil {
		logger.Fatalf("Failed to migrate legacy launcher token to password login: %v", migrationErr)
	}
	if migrationResult.Migrated {
		logger.InfoC("web", "Migrated legacy launcher token to dashboard password login")
	}
	if migrationResult.CleanupErr != nil {
		logger.WarnC(
			"web",
			fmt.Sprintf(
				"Legacy launcher token password migration succeeded, but failed to remove launcher_token from %s: %v",
				launcherPath,
				migrationResult.CleanupErr,
			),
		)
	}

	var localAutoLogin *middleware.LauncherDashboardLocalAutoLogin
	needsInitialSetup := false
	setupToken := ""
	initialized, initErr := passwordStore.IsInitialized(context.Background())
	if initErr != nil {
		logger.ErrorC("web", fmt.Sprintf("Warning: could not check dashboard password state: %v", initErr))
	} else if !initialized {
		needsInitialSetup = true
		setupToken, err = middleware.NewLauncherDashboardSetupToken()
		if err != nil {
			logger.Fatalf("Failed to create dashboard setup token: %v", err)
		}
	} else if shouldEnableLocalAutoLogin(*noBrowser, openResult.ProbeHost) {
		localAutoLogin, err = middleware.NewLauncherDashboardLocalAutoLogin(5 * time.Minute)
		if err != nil {
			logger.Fatalf("Failed to create local auto-login grant: %v", err)
		}
	}

	// Initialize Server components
	mux := http.NewServeMux()

	api.RegisterLauncherAuthRoutes(mux, api.LauncherAuthRouteOpts{
		Sessions:       dashboardSessions,
		SetupToken:     setupToken,
		PasswordStore:  passwordStore,
		ExternalAccess: externalAccess,
	})

	// API Routes (e.g. /api/status)
	apiHandler = api.NewHandler(absPath)
	apiHandler.SetDebug(debug)
	exposureInput := api.PublicExposureInput{
		LauncherExposed: launcherBindMayExposeBeyondLoopback(hostInput, effectivePublic),
		PublicURL:       externalAccessCfg.PublicURL,
	}
	apiHandler.SetPublicExposureInput(exposureInput)
	if startupCfg, loadErr := config.LoadConfig(absPath); loadErr == nil {
		exposure := api.EvaluatePublicExposure(startupCfg, exposureInput)
		if exposure.Public {
			logger.WarnCF("security", "Launcher is publicly reachable", map[string]any{
				"launcher":                   exposure.Launcher,
				"public_url":                 exposure.PublicURL,
				"public_channels":            exposure.PublicChannels,
				"unapproved_high_risk_tools": exposure.UnapprovedHighRiskTools,
				"exec_guard_disabled":        exposure.ExecGuardDisabled,
				"yolo_enabled":               exposure.YoloEnabled,
			})
		}
	} else {
		logger.WarnCF("security", "Could not evaluate public exposure policy", map[string]any{
			"error": loadErr.Error(),
		})
	}
	if _, err = apiHandler.EnsurePicoChannel(); err != nil {
		logger.ErrorC("web", fmt.Sprintf("Warning: failed to ensure pico channel on startup: %v", err))
	}
	if err = apiHandler.InitializeSessionStore(); err != nil {
		logger.Warnf("could not initialize the Launcher session database: %v", err)
	}
	apiHandler.SetServerOptions(portNum, effectivePublic, explicitPublic, launcherCfg.AllowedCIDRs)
	apiHandler.SetServerAccessOptions(
		launcherCfg.AllowLocalhostBypass,
		externalAccess,
	)
	apiHandler.SetServerBindHost(hostInput, hostOverrideActive)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	apiHandler.RegisterRoutes(mux)

	// Frontend Embedded Assets
	registerEmbedRoutes(mux)

	accessControlledMux, err := middleware.IPAllowlist(middleware.IPAllowlistConfig{
		AllowedCIDRs:         launcherCfg.AllowedCIDRs,
		AllowLocalhostBypass: launcherCfg.AllowLocalhostBypass,
		TrustedProxyCIDRs:    externalAccessCfg.TrustedProxyCIDRs,
	}, mux)
	if err != nil {
		logger.Fatalf("Invalid allowed CIDR configuration: %v", err)
	}

	dashAuth := middleware.LauncherDashboardAuth(middleware.LauncherDashboardAuthConfig{
		Sessions:       dashboardSessions,
		LocalAutoLogin: localAutoLogin,
		ExternalAccess: externalAccess,
	}, accessControlledMux)

	// Apply middleware stack
	handler := middleware.Recoverer(
		middleware.Logger(
			middleware.SecurityHeaders(
				externalAccess,
				middleware.ReferrerPolicyNoReferrer(
					middleware.JSONContentType(dashAuth),
				),
			),
		),
	)

	consoleHosts := launcherConsoleHosts(hostInput, effectivePublic)

	fmt.Print(utils.Banner)
	fmt.Println()
	if needsInitialSetup {
		setupURL := middleware.LauncherDashboardSetupPath + "#setup_token=" + setupToken
		if *noBrowser {
			fmt.Printf("  First-time setup: open %s to create the dashboard password.\n", setupURL)
		} else {
			fmt.Println("  Launcher will open /launcher-setup automatically.")
		}
		fmt.Println()
	}
	fmt.Println("  Dashboard address:")
	fmt.Println()
	for _, host := range consoleHosts {
		fmt.Printf("    >> http://%s <<\n", net.JoinHostPort(host, effectivePort))
	}
	fmt.Println()

	// Log startup info to file
	for _, ln := range listeners {
		logger.InfoC("web", fmt.Sprintf("Server will listen on http://%s", ln.Addr().String()))
	}
	if hasWildcardBindHosts(openResult.BindHosts) {
		if ip := advertiseIPForWildcardBindHosts(openResult.BindHosts); ip != "" {
			logger.InfoC("web", fmt.Sprintf("Public access enabled at http://%s", net.JoinHostPort(ip, effectivePort)))
		}
	}

	// Share the local URL with the launcher runtime.
	serverAddr = fmt.Sprintf("http://%s", net.JoinHostPort(openResult.ProbeHost, effectivePort))
	browserLaunchURL = serverAddr + launcherBrowserLaunchSuffix(needsInitialSetup, setupToken, localAutoLogin)

	// Auto-open browser will be handled by the launcher runtime.

	// Auto-start gateway after backend starts listening.
	go func() {
		time.Sleep(1 * time.Second)
		apiHandler.TryAutoStartGateway()
	}()

	// Start the server(s) in goroutines.
	servers = make([]*http.Server, 0, len(listeners))
	for _, ln := range listeners {
		srv := &http.Server{
			Handler:           handler,
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       60 * time.Second,
			WriteTimeout:      10 * time.Minute,
			IdleTimeout:       2 * time.Minute,
			MaxHeaderBytes:    1 << 20,
		}
		servers = append(servers, srv)

		go func(s *http.Server, l net.Listener) {
			logger.InfoC("web", fmt.Sprintf("Server listening on %s", l.Addr().String()))
			if serveErr := s.Serve(l); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
				logger.Fatalf("Server failed to start on %s: %v", l.Addr().String(), serveErr)
			}
		}(srv, ln)
	}

	defer shutdownApp()

	if !*noBrowser {
		if err := openBrowser(); err != nil {
			logger.Errorf("Warning: Failed to auto-open browser: %v", err)
		}
	}

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// Main event loop - wait for termination signals.
	for {
		select {
		case <-sigChan:
			logger.Info("Shutting down...")

			return
		}
	}
}
