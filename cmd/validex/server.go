package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"validex/internal/canbridge"
)

const (
	serverHealthPath   = "/__validex__/health"
	serverShutdownPath = "/__validex__/shutdown"
	headerValidexReq   = "X-Validex-Request"
	headerControlToken = "X-Validex-Control-Token"
)

type serverConfig struct {
	Enabled   bool
	Host      string
	Port      int
	OpenURL   bool
	NoOpen    bool
	StateFile string
}

type serverStateFile struct {
	PID       int    `json:"pid"`
	URL       string `json:"url"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	DataDir   string `json:"dataDir"`
	Portable  bool   `json:"portable"`
	Token     string `json:"token"`
	StartedAt string `json:"startedAt"`
}

func parseServerConfig(args []string) (serverConfig, error) {
	cfg := serverConfig{
		Host: "127.0.0.1",
		Port: 0,
	}
	for i := 0; i < len(args); i++ {
		arg := strings.TrimSpace(args[i])
		switch {
		case arg == "--server" || arg == "-server" || arg == "server":
			cfg.Enabled = true
		case arg == "--open" || arg == "-open":
			cfg.OpenURL = true
		case arg == "--no-open" || arg == "-no-open":
			cfg.NoOpen = true
		case arg == "--host" && i+1 < len(args):
			cfg.Host = strings.TrimSpace(args[i+1])
			i++
		case strings.HasPrefix(arg, "--host="):
			cfg.Host = strings.TrimSpace(strings.TrimPrefix(arg, "--host="))
		case arg == "--port" && i+1 < len(args):
			p, err := parsePort(args[i+1])
			if err != nil {
				return serverConfig{}, err
			}
			cfg.Port = p
			i++
		case strings.HasPrefix(arg, "--port="):
			p, err := parsePort(strings.TrimPrefix(arg, "--port="))
			if err != nil {
				return serverConfig{}, err
			}
			cfg.Port = p
		case arg == "--state-file" && i+1 < len(args):
			cfg.StateFile = strings.TrimSpace(args[i+1])
			i++
		case strings.HasPrefix(arg, "--state-file="):
			cfg.StateFile = strings.TrimSpace(strings.TrimPrefix(arg, "--state-file="))
		}
	}
	if cfg.Host == "" {
		cfg.Host = "127.0.0.1"
	}
	return cfg, nil
}

func parsePort(raw string) (int, error) {
	p, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || p < 0 || p > 65535 {
		return 0, fmt.Errorf("invalid port %q (expected 0-65535)", raw)
	}
	return p, nil
}

func generateControlToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func isLoopbackHost(host string) bool {
	h := strings.TrimSpace(strings.ToLower(host))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func wrapServerHandler(
	next http.Handler,
	boundHost string,
	boundPort int,
	controlToken string,
	portableCfg portableConfig,
	requestShutdown func(),
) http.Handler {
	loopbackOnly := isLoopbackHost(boundHost)
	portStr := strconv.Itoa(boundPort)
	allowedHosts := map[string]struct{}{
		net.JoinHostPort("127.0.0.1", portStr): {},
		net.JoinHostPort("localhost", portStr): {},
		net.JoinHostPort("::1", portStr):       {},
	}
	allowedOrigins := map[string]struct{}{
		"http://" + net.JoinHostPort("127.0.0.1", portStr): {},
		"http://" + net.JoinHostPort("localhost", portStr): {},
		"http://" + net.JoinHostPort("::1", portStr):       {},
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Prevent DNS rebinding when bound to loopback.
		if loopbackOnly {
			reqHost := strings.ToLower(strings.TrimSpace(r.Host))
			if _, ok := allowedHosts[reqHost]; !ok {
				http.Error(w, "forbidden host", http.StatusForbidden)
				return
			}
		}

		switch r.URL.Path {
		case serverHealthPath:
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":       true,
				"pid":      os.Getpid(),
				"portable": portableCfg.Portable,
				"dataDir":  portableCfg.DataDir,
			})
			return

		case serverShutdownPath:
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			if r.Method != http.MethodPost {
				w.WriteHeader(http.StatusMethodNotAllowed)
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "method not allowed"})
				return
			}
			supplied := strings.TrimSpace(r.Header.Get(headerControlToken))
			if controlToken == "" || subtle.ConstantTimeCompare([]byte(supplied), []byte(controlToken)) != 1 {
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "unauthorized"})
				return
			}
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
			if requestShutdown != nil {
				go requestShutdown()
			}
			return

		case bridgeInvokePath, bridgeClipboardPath:
			// Protect local RPC endpoints against cross-site CSRF from other browser tabs.
			if strings.TrimSpace(r.Header.Get(headerValidexReq)) != "1" {
				http.Error(w, "missing Validex request header", http.StatusForbidden)
				return
			}
			if secSite := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); secSite != "" && secSite != "same-origin" && secSite != "none" {
				http.Error(w, "cross-site request rejected", http.StatusForbidden)
				return
			}
			if loopbackOnly {
				if origin := strings.ToLower(strings.TrimSpace(r.Header.Get("Origin"))); origin != "" {
					if _, ok := allowedOrigins[origin]; !ok {
						http.Error(w, "forbidden origin", http.StatusForbidden)
						return
					}
				}
			}
		}

		next.ServeHTTP(w, r)
	})
}

func writeServerStateFile(path string, state serverStateFile) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	payload, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func runServerMode(cfg serverConfig, portableCfg portableConfig, out io.Writer) error {
	if out == nil {
		out = os.Stdout
	}
	distFS, err := frontendDistFS()
	if err != nil {
		return fmt.Errorf("load embedded frontend assets: %w", err)
	}

	controlToken, err := generateControlToken()
	if err != nil {
		return fmt.Errorf("generate control token: %w", err)
	}

	sigCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	ctx, cancel := context.WithCancel(sigCtx)
	defer cancel()

	bridge := canbridge.NewBridge()
	// Pass nil clipboard writer so browser mode uses standard navigator.clipboard.
	handler, err := newDesktopHandler(ctx, distFS, bridge, nil)
	if err != nil {
		return fmt.Errorf("initialize bridge handler: %w", err)
	}

	// Binding strictly to 127.0.0.1:0 avoids Windows Defender Firewall prompts
	// and requires zero administrator privileges on corporate PCs.
	listenAddr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		_ = handler.Close(context.Background())
		return fmt.Errorf("listen on %s: %w", listenAddr, err)
	}

	tcpAddr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		_ = listener.Close()
		_ = handler.Close(context.Background())
		return errors.New("unexpected listener address type")
	}

	displayHost := cfg.Host
	if displayHost == "0.0.0.0" || displayHost == "::" {
		displayHost = "127.0.0.1"
	}
	url := fmt.Sprintf("http://%s", net.JoinHostPort(displayHost, strconv.Itoa(tcpAddr.Port)))

	if cfg.StateFile != "" {
		state := serverStateFile{
			PID:       os.Getpid(),
			URL:       url,
			Host:      cfg.Host,
			Port:      tcpAddr.Port,
			DataDir:   portableCfg.DataDir,
			Portable:  portableCfg.Portable,
			Token:     controlToken,
			StartedAt: time.Now().UTC().Format(time.RFC3339),
		}
		if writeErr := writeServerStateFile(cfg.StateFile, state); writeErr != nil {
			log.Printf("validex server state file warning: %v", writeErr)
		} else {
			defer func() { _ = os.Remove(cfg.StateFile) }()
		}
	}

	securedHandler := wrapServerHandler(handler, cfg.Host, tcpAddr.Port, controlToken, portableCfg, cancel)
	// WriteTimeout is intentionally omitted because SSE streams and long-running
	// load tests may keep HTTP responses open for minutes; ReadHeaderTimeout and
	// IdleTimeout still guard against slowloris and stale keep-alive sockets.
	srv := &http.Server{
		Handler:           securedHandler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	modeLabel := "standard"
	if portableCfg.Portable {
		modeLabel = "portable"
	}
	_, _ = fmt.Fprintf(out, "VALIDEX_SERVER_URL=%s\n", url)
	_, _ = fmt.Fprintf(out, "============================================================\n")
	_, _ = fmt.Fprintf(out, "  Validex Server (%s mode)\n", modeLabel)
	_, _ = fmt.Fprintf(out, "============================================================\n")
	_, _ = fmt.Fprintf(out, "  URL  : %s\n", url)
	_, _ = fmt.Fprintf(out, "  Data : %s\n", portableCfg.DataDir)
	_, _ = fmt.Fprintf(out, "  Stop : Ctrl+C veya pencereyi kapatin / close this window\n")
	_, _ = fmt.Fprintf(out, "============================================================\n")

	errCh := make(chan error, 1)
	go func() {
		if serveErr := srv.Serve(listener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
			return
		}
		errCh <- nil
	}()

	if cfg.OpenURL && !cfg.NoOpen {
		_ = openPathInOS(url)
	}

	var serveErr error
	select {
	case <-ctx.Done():
	case serveErr = <-errCh:
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("validex server shutdown warning: %v", err)
	}
	if err := handler.Close(shutdownCtx); err != nil {
		log.Printf("validex bridge shutdown warning: %v", err)
	}
	return serveErr
}
