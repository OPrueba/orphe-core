// Command router-agent runs on an ASUSWRT router (e.g. RT-AC86U, linux/arm64)
// and publishes the router's management Web UI (asus-web) and Dropbear SSH
// daemon (asus-ssh) over an Orphe-Core P2P + Relay tunnel.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"oprueba.com/orphe-core/sdk/go/orphe"
)

const (
	defaultRelayAddr = "/dns4/orphecore.relay.oprueba.com/udp/4004/quic-v1/p2p/12D3KooWCZym6tA5nibhmLBJMTK5v8oigsXLoV8qoo5U7LE264qS"
	defaultIDAddr    = "/dns4/orphecore.relay.oprueba.com/udp/4014/quic-v1/p2p/12D3KooWNh2B9kW1P2eyKAGpMaGVvduATDGQAMeK8jkgqpE63Hgy"
	serviceWebID     = "asus-web"
	serviceSSHID     = "asus-ssh"
	serviceMetricsID = "asus-metrics"
)

type nodeInfo struct {
	PeerID      string `json:"peer_id"`
	PairingCode string `json:"pairing_code"`
	WebTarget   string `json:"web_target"`
	SSHTarget   string `json:"ssh_target"`
	UpdatedAt   string `json:"updated_at"`
}

func main() {
	binary := flag.String("binary", "./orphe-core", "Path to orphe-core executable")
	stateDir := flag.String("state", "./state", "Persistent Orphe-Core state directory")
	relayAddr := flag.String("relay", defaultRelayAddr, "Orphe-Core circuit-v2 Relay multiaddress")
	idAddr := flag.String("identification", defaultIDAddr, "Orphe-Core CRAT Identification multiaddress")
	webTarget := flag.String("web-target", "127.0.0.1:80", "Router Web UI target address (host:port)")
	sshTarget := flag.String("ssh-target", "192.168.50.1:2022", "Router SSH target address (host:port); auto-bridged to loopback if non-loopback")
	sshBridgeAddr := flag.String("ssh-bridge-listen", "127.0.0.1:22022", "Loopback bridge listen address for non-loopback SSH target")
	adminListen := flag.String("admin-listen", "127.0.0.1:19090", "Loopback-only local control API address for runtime pairing/info")
	pairCode := flag.String("pair-code", "", "Optional remote Console UI pairing code to pair and authorize on startup")
	enableMDNS := flag.Bool("mdns", false, "Enable LAN mDNS discovery")
	enableDHT := flag.Bool("dht", false, "Enable DHT discovery")
	lowMemory := flag.Bool("low-memory", runtime.GOARCH == "mipsle" || runtime.GOARCH == "mips", "Enable low-memory GC/QUIC tuning for constrained routers")
	memLimitMB := flag.Int("mem-limit-mb", 0, "Soft Go memory limit in MiB passed to orphe-core sidecar (0 = auto)")
	flag.Parse()

	if *lowMemory {
		_ = os.Setenv("ORPHE_LOW_MEMORY", "1")
		if os.Getenv("GOGC") == "" {
			debug.SetGCPercent(20)
		}
		if os.Getenv("GOMEMLIMIT") == "" {
			debug.SetMemoryLimit(5 << 20)
		}
	}

	if err := os.MkdirAll(*stateDir, 0o700); err != nil {
		log.Fatalf("create state dir: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Orphe-Core enforces loopback-only service targets.
	// If web-target or ssh-target binds a LAN IP (e.g. Dropbear on 192.168.50.1:2022),
	// start a lightweight local loopback TCP bridge automatically.
	effectiveWebTarget, stopWebBridge, err := ensureLoopbackTarget(ctx, *webTarget, "127.0.0.1:0", "web")
	if err != nil {
		log.Fatalf("prepare web target: %v", err)
	}
	defer stopWebBridge()

	effectiveSSHTarget, stopSSHBridge, err := ensureLoopbackTarget(ctx, *sshTarget, *sshBridgeAddr, "ssh")
	if err != nil {
		log.Fatalf("prepare ssh target: %v", err)
	}
	defer stopSSHBridge()

	log.Printf("[router-agent] Starting Orphe-Core sidecar (binary=%s state=%s)", *binary, *stateDir)
	startCtx, startCancel := context.WithTimeout(ctx, 45*time.Second)
	node, err := orphe.StartManaged(startCtx, orphe.LaunchOptions{
		BinaryPath:     *binary,
		StateDir:       *stateDir,
		ListenIP:       "0.0.0.0",
		Relay:          *relayAddr,
		Identification: *idAddr,
		MDNS:           *enableMDNS,
		DHT:            *enableDHT,
		LowMemory:      *lowMemory,
		MemLimitMB:     *memLimitMB,
		StartTimeout:   40 * time.Second,
	})
	startCancel()
	if err != nil {
		log.Fatalf("start orphe-core sidecar: %v", err)
	}
	defer node.Close()

	log.Printf("[router-agent] Sidecar ready: pid=%d peer_id=%s api=%s", node.Ready.PID, node.Ready.PeerID, node.Ready.APIAddress)

	// Start background telemetry collector for system & app (router-agent + orphe-core) resources.
	collector := newMetricsCollector(node.Ready.PID)
	go collector.start(ctx)

	// Wait briefly for relay reservation so pairing code includes relay multiaddress.
	waitForRelayReady(ctx, node.Client, 10*time.Second)

	// Gather any already-paired peers so we preserve authorization across restarts.
	allowedPeers := collectPairedPeerIDs(ctx, node.Client)

	if strings.TrimSpace(*pairCode) != "" {
		pid, err := node.Pair(ctx, strings.TrimSpace(*pairCode))
		if err != nil {
			log.Printf("[router-agent] startup pair failed: %v", err)
		} else {
			allowedPeers = appendUnique(allowedPeers, pid)
			_ = node.RefreshPeer(ctx, pid)
			log.Printf("[router-agent] Paired startup peer: %s", pid)
		}
	}

	// Orphe-Core requires 1-64 allowed peers when registering a service.
	// If no peers are paired yet, start normally and register services upon first /pair call.
	if len(allowedPeers) > 0 {
		if err := ensureService(ctx, node.Client, serviceWebID, effectiveWebTarget, allowedPeers); err != nil {
			log.Fatalf("register service %s: %v", serviceWebID, err)
		}
		if err := ensureService(ctx, node.Client, serviceSSHID, effectiveSSHTarget, allowedPeers); err != nil {
			log.Fatalf("register service %s: %v", serviceSSHID, err)
		}
		if err := ensureService(ctx, node.Client, serviceMetricsID, *adminListen, allowedPeers); err != nil {
			log.Fatalf("register service %s: %v", serviceMetricsID, err)
		}
	} else {
		log.Printf("[router-agent] No paired peers yet; services (%s, %s, %s) will be published automatically as soon as a peer is paired.", serviceWebID, serviceSSHID, serviceMetricsID)
	}

	code, err := node.PairingCode(ctx)
	if err != nil {
		log.Fatalf("get pairing code: %v", err)
	}

	writeNodeInfo(*stateDir, nodeInfo{
		PeerID:      node.Ready.PeerID,
		PairingCode: code,
		WebTarget:   fmt.Sprintf("%s (loopback %s)", *webTarget, effectiveWebTarget),
		SSHTarget:   fmt.Sprintf("%s (loopback %s)", *sshTarget, effectiveSSHTarget),
		UpdatedAt:   time.Now().UTC().Format(time.RFC3339),
	})

	fmt.Println("============================================================")
	fmt.Printf("ASUS Router Agent Ready\n")
	fmt.Printf("Peer ID      : %s\n", node.Ready.PeerID)
	fmt.Printf("Web Service  : %s -> %s (via %s)\n", serviceWebID, *webTarget, effectiveWebTarget)
	fmt.Printf("SSH Service  : %s -> %s (via %s)\n", serviceSSHID, *sshTarget, effectiveSSHTarget)
	fmt.Printf("Pairing Code :\n%s\n", code)
	fmt.Printf("Local Admin  : http://%s\n", *adminListen)
	fmt.Println("============================================================")

	// Subscribe to SSE events for operational visibility.
	go watchEvents(ctx, node.Client)

	// Start loopback-only admin & metrics HTTP server so operator can pair/inspect without restarting.
	srv := startAdminServer(*adminListen, node.Client, collector, *stateDir, *webTarget, *sshTarget, effectiveWebTarget, effectiveSSHTarget)
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	<-ctx.Done()
	log.Println("[router-agent] Shutting down...")
}

func waitForRelayReady(ctx context.Context, c *orphe.Client, maxWait time.Duration) {
	deadline := time.Now().Add(maxWait)
	for time.Now().Before(deadline) {
		st, err := c.Status(ctx)
		if err == nil && st.Relay.ReservationActive {
			log.Printf("[router-agent] Relay reservation active (CRAT running=%v)", st.CRAT.Running)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
	log.Printf("[router-agent] Proceeding before relay reservation confirmed (will continue negotiating in background)")
}

func collectPairedPeerIDs(ctx context.Context, c *orphe.Client) []string {
	peers, err := c.Peers(ctx)
	if err != nil {
		return nil
	}
	var ids []string
	for _, p := range peers {
		if p.PeerID != "" {
			ids = append(ids, p.PeerID)
		}
	}
	return ids
}

func ensureService(ctx context.Context, c *orphe.Client, id, target string, allowedPeers []string) error {
	existing, err := c.Services(ctx)
	if err == nil {
		for _, s := range existing {
			if s.ID == id {
				for _, p := range s.AllowedPeers {
					allowedPeers = appendUnique(allowedPeers, p)
				}
				_ = c.RemoveService(ctx, id)
				break
			}
		}
	}
	if allowedPeers == nil {
		allowedPeers = []string{}
	}
	_, err = c.AddService(ctx, orphe.Service{
		ID:           id,
		Protocol:     "tcp",
		Target:       target,
		AllowedPeers: allowedPeers,
	})
	return err
}

func pairAndAuthorize(ctx context.Context, c *orphe.Client, pairingCode, effectiveWebTarget, effectiveSSHTarget, adminListen string) (string, error) {
	peerID, err := c.Pair(ctx, pairingCode)
	if err != nil {
		return "", err
	}
	allowed := appendUnique(collectPairedPeerIDs(ctx, c), peerID)
	if err := ensureService(ctx, c, serviceWebID, effectiveWebTarget, allowed); err != nil {
		return peerID, fmt.Errorf("ensure %s: %w", serviceWebID, err)
	}
	if err := ensureService(ctx, c, serviceSSHID, effectiveSSHTarget, allowed); err != nil {
		return peerID, fmt.Errorf("ensure %s: %w", serviceSSHID, err)
	}
	if err := ensureService(ctx, c, serviceMetricsID, adminListen, allowed); err != nil {
		return peerID, fmt.Errorf("ensure %s: %w", serviceMetricsID, err)
	}
	_ = c.RefreshPeer(ctx, peerID)
	return peerID, nil
}

func appendUnique(list []string, item string) []string {
	for _, v := range list {
		if v == item {
			return list
		}
	}
	return append(list, item)
}

func writeNodeInfo(stateDir string, info nodeInfo) {
	_ = os.WriteFile(filepath.Join(stateDir, "pairing_code.txt"), []byte(info.PairingCode+"\n"), 0o600)
	if raw, err := json.MarshalIndent(info, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(stateDir, "node_info.json"), raw, 0o600)
	}
}

func watchEvents(ctx context.Context, c *orphe.Client) {
	events, errs, err := c.SubscribeEvents(ctx)
	if err != nil {
		log.Printf("[router-agent] SSE subscribe warning: %v", err)
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-events:
			if !ok {
				return
			}
			log.Printf("[orphe-event] %s (%s)", ev.Event, ev.Timestamp)
		case err, ok := <-errs:
			if ok && err != nil {
				log.Printf("[orphe-event] stream ended: %v", err)
			}
			return
		}
	}
}

func ensureLoopbackTarget(ctx context.Context, target, preferredListen, label string) (string, func(), error) {
	host, _, err := net.SplitHostPort(target)
	if err != nil {
		return "", func() {}, fmt.Errorf("invalid %s target %q: %w", label, target, err)
	}
	ip := net.ParseIP(host)
	if host == "localhost" || (ip != nil && ip.IsLoopback()) {
		return target, func() {}, nil
	}

	ln, err := net.Listen("tcp", preferredListen)
	if err != nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return "", func() {}, fmt.Errorf("listen loopback bridge for %s: %w", label, err)
		}
	}

	log.Printf("[router-agent] Loopback TCP bridge (%s): %s -> %s", label, ln.Addr().String(), target)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) || ctx.Err() != nil {
					return
				}
				continue
			}
			go proxyTCP(conn, target)
		}
	}()

	stop := func() {
		_ = ln.Close()
		wg.Wait()
	}
	return ln.Addr().String(), stop, nil
}

func proxyTCP(src net.Conn, target string) {
	defer src.Close()
	dst, err := net.DialTimeout("tcp", target, 10*time.Second)
	if err != nil {
		return
	}
	defer dst.Close()

	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(dst, src)
		if tc, ok := dst.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(src, dst)
		if tc, ok := src.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
		done <- struct{}{}
	}()
	<-done
}

func startAdminServer(listenAddr string, c *orphe.Client, collector *metricsCollector, stateDir, webTarget, sshTarget, effectiveWebTarget, effectiveSSHTarget string) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(collector.snapshot())
	})
	mux.HandleFunc("/info", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		code, err := c.PairingCode(ctx)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		nodeRec, _ := c.Node(ctx)
		peers, _ := c.Peers(ctx)
		svcs, _ := c.Services(ctx)
		status, _ := c.Status(ctx)
		writeNodeInfo(stateDir, nodeInfo{
			PeerID:      nodeRec.PeerID,
			PairingCode: code,
			WebTarget:   webTarget,
			SSHTarget:   sshTarget,
			UpdatedAt:   time.Now().UTC().Format(time.RFC3339),
		})
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"peer_id":      nodeRec.PeerID,
			"pairing_code": code,
			"status":       status,
			"peers":        peers,
			"services":     svcs,
		})
	})

	mux.HandleFunc("/pair", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			PairingCode string `json:"pairing_code"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.PairingCode) == "" {
			http.Error(w, "pairing_code required", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		peerID, err := pairAndAuthorize(ctx, c, strings.TrimSpace(req.PairingCode), effectiveWebTarget, effectiveSSHTarget, listenAddr)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		log.Printf("[router-agent] Paired & authorized peer via admin API: %s", peerID)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":  "paired",
			"peer_id": peerID,
		})
	})

	srv := &http.Server{Addr: listenAddr, Handler: mux}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("[router-agent] admin server error: %v", err)
		}
	}()
	return srv
}
