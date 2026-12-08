// Command console-ui runs on the Ubuntu VM and provides a web management portal
// over an Orphe-Core P2P + Relay tunnel to the remote ASUSWRT router:
//   1. One-click jump to the ASUS router's native Web UI via a dedicated reverse proxy port.
//   2. Interactive browser-based SSH terminal (username/password login) to the router's shell.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"oprueba.com/orphe-core/sdk/go/orphe"
)

//go:embed web/*
var webFS embed.FS

const (
	defaultRelayAddr = "/dns4/orphecore.relay.oprueba.com/udp/4004/quic-v1/p2p/12D3KooWCZym6tA5nibhmLBJMTK5v8oigsXLoV8qoo5U7LE264qS"
	defaultIDAddr    = "/dns4/orphecore.relay.oprueba.com/udp/4014/quic-v1/p2p/12D3KooWNh2B9kW1P2eyKAGpMaGVvduATDGQAMeK8jkgqpE63Hgy"
	serviceWebID     = "asus-web"
	serviceSSHID     = "asus-ssh"
	serviceMetricsID = "asus-metrics"
	fwdWebID         = "fwd-asus-web"
	fwdSSHID         = "fwd-asus-ssh"
	fwdMetricsID     = "fwd-asus-metrics"
)

type consoleApp struct {
	client           *orphe.Client
	peerID           string
	stateDir         string
	routerHost       string
	portalPort       string
	routerWebPort    string
	routerSSHTarget  string
	sshUser          string
	webFwdListen     string
	sshFwdListen     string
	metricsFwdListen string
	httpClient       *http.Client
	store            *metricsStore

	mu             sync.RWMutex
	routerPeerID   string
	webFwdAddr     string
	sshFwdAddr     string
	metricsFwdAddr string
}

func defaultBinaryPath() string {
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	local := "./orphe-core" + ext
	if _, err := os.Stat(local); err == nil {
		return local
	}
	packaged := filepath.Join("..", "..", "binaries", runtime.GOOS+"-"+runtime.GOARCH, "orphe-core"+ext)
	if _, err := os.Stat(packaged); err == nil {
		return packaged
	}
	return "orphe-core" + ext
}

func main() {
	binary := flag.String("binary", defaultBinaryPath(), "Path to orphe-core executable (auto-detects .exe on Windows)")
	stateDir := flag.String("state", "./state", "Persistent Orphe-Core state and metrics history directory")
	relayAddr := flag.String("relay", defaultRelayAddr, "Orphe-Core circuit-v2 Relay multiaddress")
	idAddr := flag.String("identification", defaultIDAddr, "Orphe-Core CRAT Identification multiaddress")
	listenAddr := flag.String("listen", ":8090", "Console Portal Web UI listen address")
	routerWebListen := flag.String("router-web-listen", ":18080", "Dedicated reverse-proxy listen address for ASUS Router Web UI")
	routerHost := flag.String("router-host", "192.168.50.1", "Router Host header used when proxying ASUSWRT Web UI")
	routerSSHTarget := flag.String("router-ssh-target", "", "Display label for router SSH target (default <router-host>:22)")
	sshUser := flag.String("ssh-user", "admin", "Default SSH username shown in Console UI")
	webFwdListen := flag.String("web-fwd-listen", "127.0.0.1:18081", "Local loopback address for Orphe-Core asus-web TCP forward")
	sshFwdListen := flag.String("ssh-fwd-listen", "127.0.0.1:18022", "Local loopback address for Orphe-Core asus-ssh TCP forward")
	metricsFwdListen := flag.String("metrics-fwd-listen", "127.0.0.1:18090", "Local loopback address for Orphe-Core asus-metrics TCP forward")
	recordInterval := flag.Duration("metrics-record-interval", 10*time.Second, "Background interval for persisting router metrics history")
	recordRetention := flag.Duration("metrics-retention", 7*24*time.Hour, "Retention window for persisted router metrics history (e.g. 168h for 7 days)")
	routerPairCode := flag.String("router-pair-code", "", "Optional ASUS router-agent pairing code to pair on startup")
	enableMDNS := flag.Bool("mdns", false, "Enable LAN mDNS discovery")
	enableDHT := flag.Bool("dht", false, "Enable DHT discovery")
	flag.Parse()

	if err := os.MkdirAll(*stateDir, 0o700); err != nil {
		log.Fatalf("create state dir: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.Printf("[console-ui] Starting Orphe-Core sidecar (binary=%s state=%s)", *binary, *stateDir)
	startCtx, startCancel := context.WithTimeout(ctx, 45*time.Second)
	node, err := orphe.StartManaged(startCtx, orphe.LaunchOptions{
		BinaryPath:     *binary,
		StateDir:       *stateDir,
		ListenIP:       "0.0.0.0",
		Relay:          *relayAddr,
		Identification: *idAddr,
		MDNS:           *enableMDNS,
		DHT:            *enableDHT,
		StartTimeout:   40 * time.Second,
	})
	startCancel()
	if err != nil {
		log.Fatalf("start orphe-core sidecar: %v", err)
	}
	defer node.Close()

	log.Printf("[console-ui] Sidecar ready: pid=%d peer_id=%s api=%s", node.Ready.PID, node.Ready.PeerID, node.Ready.APIAddress)
	waitForRelayReady(ctx, node.Client, 10*time.Second)

	_, portalPort, _ := net.SplitHostPort(*listenAddr)
	if portalPort == "" {
		portalPort = "8090"
	}
	_, routerWebPort, _ := net.SplitHostPort(*routerWebListen)
	if routerWebPort == "" {
		routerWebPort = "18080"
	}

	effSSHTarget := strings.TrimSpace(*routerSSHTarget)
	if effSSHTarget == "" {
		effSSHTarget = *routerHost + ":22"
	}
	app := &consoleApp{
		client:           node.Client,
		peerID:           node.Ready.PeerID,
		stateDir:         *stateDir,
		routerHost:       *routerHost,
		portalPort:       portalPort,
		routerWebPort:    routerWebPort,
		routerSSHTarget:  effSSHTarget,
		sshUser:          *sshUser,
		webFwdListen:     *webFwdListen,
		sshFwdListen:     *sshFwdListen,
		metricsFwdListen: *metricsFwdListen,
		httpClient:       &http.Client{Timeout: 8 * time.Second},
		store:            newMetricsStore(*stateDir, *recordRetention),
	}

	// Restore existing paired router peer or pair with startup flag.
	if strings.TrimSpace(*routerPairCode) != "" {
		if pid, err := app.pairRouter(ctx, strings.TrimSpace(*routerPairCode)); err != nil {
			log.Printf("[console-ui] startup pair failed: %v", err)
		} else {
			log.Printf("[console-ui] Paired router peer on startup: %s", pid)
		}
	} else if peers, err := node.Peers(ctx); err == nil && len(peers) > 0 {
		pid := peers[0].PeerID
		log.Printf("[console-ui] Restoring forwards for existing paired peer: %s", pid)
		if err := app.setupForwards(ctx, pid); err != nil {
			log.Printf("[console-ui] restore forwards warning: %v", err)
		}
	}

	code, err := node.PairingCode(ctx)
	if err != nil {
		log.Fatalf("get pairing code: %v", err)
	}
	_ = os.WriteFile(filepath.Join(*stateDir, "pairing_code.txt"), []byte(code+"\n"), 0o600)

	fmt.Println("============================================================")
	fmt.Printf("Ubuntu Console UI Ready\n")
	fmt.Printf("Peer ID          : %s\n", node.Ready.PeerID)
	fmt.Printf("Console Portal   : http://0.0.0.0:%s\n", portalPort)
	fmt.Printf("Router Web Proxy : http://0.0.0.0:%s\n", routerWebPort)
	fmt.Printf("Pairing Code     :\n%s\n", code)
	fmt.Println("============================================================")

	// Start background long-term metrics recorder (persisted to <state>/metrics_history.jsonl).
	go app.startMetricsRecorder(ctx, *recordInterval)

	// Start dedicated ASUSWRT Web UI reverse proxy server.
	proxySrv := &http.Server{
		Addr:    *routerWebListen,
		Handler: app.routerWebProxyHandler(),
	}
	go func() {
		log.Printf("[console-ui] ASUS Router Web Proxy listening on %s", *routerWebListen)
		if err := proxySrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("[console-ui] router web proxy error: %v", err)
		}
	}()

	// Start main Console Portal UI server.
	portalSrv := &http.Server{
		Addr:    *listenAddr,
		Handler: app.portalRoutes(),
	}
	go func() {
		log.Printf("[console-ui] Console Portal UI listening on %s", *listenAddr)
		if err := portalSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("[console-ui] portal server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("[console-ui] Shutting down...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = portalSrv.Shutdown(shutCtx)
	_ = proxySrv.Shutdown(shutCtx)
}

func (a *consoleApp) portalRoutes() http.Handler {
	mux := http.NewServeMux()
	webSub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("embed web fs: %v", err)
	}
	mux.Handle("/", http.FileServer(http.FS(webSub)))
	mux.HandleFunc("/api/status", a.handleStatus)
	mux.HandleFunc("/api/metrics", a.handleMetrics)
	mux.HandleFunc("/api/metrics/history", a.handleMetricsHistory)
	mux.HandleFunc("/api/metrics/export", a.handleMetricsExport)
	mux.HandleFunc("/api/pair", a.handlePair)
	mux.HandleFunc("/api/ping", a.handlePing)
	mux.HandleFunc("/api/ssh/ws", a.handleSSHWS)
	return mux
}

func (a *consoleApp) pairRouter(ctx context.Context, pairingCode string) (string, error) {
	pid, err := a.client.Pair(ctx, pairingCode)
	if err != nil {
		return "", err
	}
	_ = a.client.RefreshPeer(ctx, pid)
	if err := a.setupForwards(ctx, pid); err != nil {
		return pid, err
	}
	return pid, nil
}

func (a *consoleApp) setupForwards(ctx context.Context, peerID string) error {
	existing, err := a.client.Forwards(ctx)
	if err == nil {
		for _, f := range existing {
			if f.ID == fwdWebID || f.ID == fwdSSHID || f.ID == fwdMetricsID {
				_ = a.client.RemoveForward(ctx, f.ID)
			}
		}
	}

	webListen := pickOrFallbackAddr(a.webFwdListen)
	if _, err := a.client.AddForward(ctx, orphe.Forward{
		ID:        fwdWebID,
		Protocol:  "tcp",
		Listen:    webListen,
		PeerID:    peerID,
		ServiceID: serviceWebID,
	}); err != nil {
		return fmt.Errorf("add forward %s: %w", fwdWebID, err)
	}

	sshListen := pickOrFallbackAddr(a.sshFwdListen)
	if _, err := a.client.AddForward(ctx, orphe.Forward{
		ID:        fwdSSHID,
		Protocol:  "tcp",
		Listen:    sshListen,
		PeerID:    peerID,
		ServiceID: serviceSSHID,
	}); err != nil {
		return fmt.Errorf("add forward %s: %w", fwdSSHID, err)
	}

	metricsListen := pickOrFallbackAddr(a.metricsFwdListen)
	if _, err := a.client.AddForward(ctx, orphe.Forward{
		ID:        fwdMetricsID,
		Protocol:  "tcp",
		Listen:    metricsListen,
		PeerID:    peerID,
		ServiceID: serviceMetricsID,
	}); err != nil {
		log.Printf("[console-ui] add forward %s warning: %v", fwdMetricsID, err)
		metricsListen = ""
	}

	a.mu.Lock()
	a.routerPeerID = peerID
	a.webFwdAddr = webListen
	a.sshFwdAddr = sshListen
	a.metricsFwdAddr = metricsListen
	a.mu.Unlock()

	log.Printf("[console-ui] Forwards active for peer %s: web=%s ssh=%s metrics=%s", peerID, webListen, sshListen, metricsListen)
	return nil
}

func (a *consoleApp) getForwardState() (peerID, webAddr, sshAddr string) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.routerPeerID, a.webFwdAddr, a.sshFwdAddr
}

func (a *consoleApp) getMetricsFwdAddr() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.metricsFwdAddr
}

func (a *consoleApp) handleMetrics(w http.ResponseWriter, r *http.Request) {
	addr := a.getMetricsFwdAddr()
	if addr == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "metrics tunnel not ready"})
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, "http://"+addr+"/metrics", nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	resp, err := a.httpClient.Do(req)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(body)
}

func (a *consoleApp) handleStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	code, _ := a.client.PairingCode(ctx)
	status, _ := a.client.Status(ctx)
	peers, _ := a.client.Peers(ctx)
	forwards, _ := a.client.Forwards(ctx)
	sessions, _ := a.client.Sessions(ctx)

	routerPeerID, webAddr, sshAddr := a.getForwardState()
	var routerPeer *orphe.Peer
	for i := range peers {
		if peers[i].PeerID == routerPeerID || (routerPeerID == "" && i == 0) {
			p := peers[i]
			routerPeer = &p
			break
		}
	}

	resp := map[string]any{
		"peer_id":          a.peerID,
		"pairing_code":     code,
		"relay_active":     status.Relay.ReservationActive,
		"crat_running":     status.CRAT.Running,
		"router_peer_id":   routerPeerID,
		"router_peer":      routerPeer,
		"router_web_port":    a.routerWebPort,
		"router_host":        a.routerHost,
		"router_ssh_target":  a.routerSSHTarget,
		"ssh_user":           a.sshUser,
		"web_fwd_addr":     webAddr,
		"ssh_fwd_addr":     sshAddr,
		"web_ready":        webAddr != "",
		"ssh_ready":        sshAddr != "",
		"peers":            peers,
		"forwards":         forwards,
		"sessions":         sessions,
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *consoleApp) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	var req struct {
		PairingCode string `json:"pairing_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.PairingCode) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "pairing_code is required"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	pid, err := a.pairRouter(ctx, strings.TrimSpace(req.PairingCode))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "paired",
		"peer_id": pid,
	})
}

func (a *consoleApp) handlePing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	routerPeerID, _, _ := a.getForwardState()
	if routerPeerID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "router peer not paired yet"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	start := time.Now()
	reply, err := a.client.Ping(ctx, routerPeerID)
	rtt := time.Since(start)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"reply":  reply,
		"rtt_ms": rtt.Milliseconds(),
	})
}

func waitForRelayReady(ctx context.Context, c *orphe.Client, maxWait time.Duration) {
	deadline := time.Now().Add(maxWait)
	for time.Now().Before(deadline) {
		st, err := c.Status(ctx)
		if err == nil && st.Relay.ReservationActive {
			log.Printf("[console-ui] Relay reservation active (CRAT running=%v)", st.CRAT.Running)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func pickOrFallbackAddr(preferred string) string {
	ln, err := net.Listen("tcp", preferred)
	if err == nil {
		addr := ln.Addr().String()
		_ = ln.Close()
		return addr
	}
	ln, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return preferred
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
