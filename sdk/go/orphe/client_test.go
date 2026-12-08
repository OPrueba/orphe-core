package orphe

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// TestHelperSidecarProcess acts as a fake sidecar executable to verify
// StartManaged process launch, env token propagation, stdout ready JSON,
// authenticated REST calls, SSE events, and stdin-EOF shutdown without external binaries.
func TestHelperSidecarProcess(t *testing.T) {
	if os.Getenv("ORPHE_SDK_TEST_HELPER") != "1" {
		return
	}
	token := os.Getenv("ORPHE_CORE_API_TOKEN")
	if token == "" {
		token = "generated-helper-token"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"status":false,"error":"unauthorized"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":true,"data":{"state":"running"}}`))
	})
	mux.HandleFunc("GET /api/v1/node/pairing-code", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":true,"data":{"pairing_code":"code-123"}}`))
	})
	mux.HandleFunc("GET /api/v1/events", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		flusher := w.(http.Flusher)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, "event: ready\ndata: {\"state\":\"connected\"}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"event\":\"relay reserved\",\"timestamp\":\"2026-11-19T00:00:00Z\"}\n\n")
		flusher.Flush()
		<-r.Context().Done()
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	ready := ReadyInfo{
		Event:      "ready",
		PID:        os.Getpid(),
		APIAddress: strings.TrimPrefix(srv.URL, "http://"),
		APIToken:   token,
		PeerID:     "12D3KooWHelperPeer",
	}
	raw, _ := json.Marshal(ready)
	fmt.Println(string(raw))

	// Exit cleanly when stdin closes (--watch-stdin contract).
	_, _ = io.Copy(io.Discard, os.Stdin)
	os.Exit(0)
}

func TestConnectLoopbackValidation(t *testing.T) {
	if _, err := Connect("0.0.0.0:18700", "tok"); err == nil {
		t.Fatal("expected non-loopback address to be rejected")
	}
	if _, err := Connect("192.168.1.10:18700", "tok"); err == nil {
		t.Fatal("expected LAN IP to be rejected")
	}
	if _, err := Connect("127.0.0.1:18700", "tok"); err != nil {
		t.Fatalf("expected loopback IP to succeed: %v", err)
	}
}

func TestManagedSidecarLifecycleAndSSE(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORPHE_SDK_TEST_HELPER", "1")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Wrap os.Executable via a tiny shell/test invocation? Wait: StartManaged passes
	// "start --embedded --watch-stdin ..." which go test binary would reject unless
	// we pass -test.run via a wrapper script or invoke TestHelperSidecarProcess directly.
	// Let's write a small temp wrapper script invoking the test binary with -test.run=^TestHelperSidecarProcess$.
	wrapper := t.TempDir() + "/orphe-core-helper.sh"
	script := fmt.Sprintf("#!/bin/sh\nexec %q -test.run=^TestHelperSidecarProcess$\n", exe)
	if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := StartManaged(ctx, LaunchOptions{BinaryPath: wrapper}); err == nil {
		t.Fatal("expected error when Relay is missing")
	}
	if _, err := StartManaged(ctx, LaunchOptions{
		BinaryPath: wrapper,
		Relay:      "/ip4/127.0.0.1/udp/4004/quic-v1/p2p/12D3KooWTestRelay",
	}); err == nil {
		t.Fatal("expected error when Identification is missing")
	}

	node, err := StartManaged(ctx, LaunchOptions{
		BinaryPath:     wrapper,
		Relay:          "/ip4/127.0.0.1/udp/4004/quic-v1/p2p/12D3KooWTestRelay",
		Identification: "/ip4/127.0.0.1/udp/4014/quic-v1/p2p/12D3KooWTestIdent",
		APIToken:       "sdk-secret-123",
	})
	if err != nil {
		t.Fatalf("StartManaged: %v", err)
	}
	defer func() {
		if err := node.Close(); err != nil {
			t.Errorf("node.Close: %v", err)
		}
	}()

	if node.Ready.PeerID != "12D3KooWHelperPeer" {
		t.Fatalf("PeerID = %q", node.Ready.PeerID)
	}
	state, err := node.Health(ctx)
	if err != nil || state != "running" {
		t.Fatalf("Health = %q, %v", state, err)
	}
	code, err := node.PairingCode(ctx)
	if err != nil || code != "code-123" {
		t.Fatalf("PairingCode = %q, %v", code, err)
	}

	evCtx, evCancel := context.WithCancel(ctx)
	defer evCancel()
	events, errs, err := node.SubscribeEvents(evCtx)
	if err != nil {
		t.Fatalf("SubscribeEvents: %v", err)
	}
	select {
	case ev := <-events:
		if ev.Event != "relay reserved" {
			t.Fatalf("unexpected event: %+v", ev)
		}
	case err := <-errs:
		t.Fatalf("SSE error: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for SSE event")
	}
}

func TestClientErrorFormatting(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = bufio.NewWriter(w).WriteString(`{"status":false,"error":"peer not paired"}`)
	}))
	// Flush manually using regular Write so body isn't buffered.
	srv.Close()

	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"status":false,"error":"peer not paired"}`))
	}))
	defer srv.Close()

	c, err := Connect(strings.TrimPrefix(srv.URL, "http://"), "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Peers(context.Background())
	if err == nil || !strings.Contains(err.Error(), "peer not paired") {
		t.Fatalf("expected error message, got %v", err)
	}
}

func TestClientDiagnosticsAndSinglePeer(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":true,"data":{"relay":{"address":"r1","connected":true,"reservation_active":true},"crat":{"running":true},"dht":{"running":false,"bootstrap_total":0,"bootstrap_connected":0,"connected_peers":[]},"mdns":{"enabled":false,"running":false}}}`))
	})
	mux.HandleFunc("GET /api/v1/relay", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":true,"data":{"address":"r1","source":"custom","connected":true,"reservation_active":true,"identification_source":"custom","crat":{"running":true}}}`))
	})
	mux.HandleFunc("GET /api/v1/dht", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":true,"data":{"enabled":true,"running":true,"bootstrap_addresses":["b1"],"bootstrap_source":"default","bootstrap_total":1,"bootstrap_connected":1,"connected_peers":["p1"]}}`))
	})
	mux.HandleFunc("GET /api/v1/peers/peer-1", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":true,"data":{"peer_id":"peer-1","addresses":["/ip4/127.0.0.1/udp/4001/quic-v1/p2p/peer-1"],"connected":true,"transport":"direct QUIC","remote":"/ip4/127.0.0.1/udp/4001/quic-v1"}}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c, err := Connect(strings.TrimPrefix(srv.URL, "http://"), "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	st, err := c.Status(ctx)
	if err != nil || !st.Relay.ReservationActive || !st.CRAT.Running {
		t.Fatalf("Status = %+v, %v", st, err)
	}
	rel, err := c.Relay(ctx)
	if err != nil || rel.Source != "custom" || rel.IdentificationSource != "custom" || !rel.ReservationActive {
		t.Fatalf("Relay = %+v, %v", rel, err)
	}
	dht, err := c.DHT(ctx)
	if err != nil || !dht.Enabled || dht.BootstrapConnected != 1 {
		t.Fatalf("DHT = %+v, %v", dht, err)
	}
	peer, err := c.Peer(ctx, "peer-1")
	if err != nil || peer.PeerID != "peer-1" || !peer.Connected {
		t.Fatalf("Peer = %+v, %v", peer, err)
	}
}
