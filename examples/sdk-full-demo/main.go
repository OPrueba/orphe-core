// Command sdk-full-demo demonstrates the complete lifecycle of the Orphe-Core
// Go Sidecar SDK (sdk/go/orphe), covering:
//   - Managed sidecar startup (--embedded, ephemeral loopback API port, Bearer token)
//   - Health, Node identity, read-only Runtime Config & Status diagnostics
//   - Real-time SSE event subscription (/api/v1/events)
//   - Bidirectional manual pairing, Peers inspection, RefreshPeer
//   - Application-layer Ping and SendMessage
//   - TCP Service + ACL (AddService, DenyServicePeer, AllowServicePeer) + Forward + HTTP transfer
//   - UDP Service + Forward + UDP echo transfer
//   - Active Session inspection, revocation, and graceful shutdown
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"oprueba.com/orphe-core/sdk/go/orphe"
)

func defaultBinaryPath() string {
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	packaged := filepath.Join("binaries", runtime.GOOS+"-"+runtime.GOARCH, "orphe-core"+ext)
	if _, err := os.Stat(packaged); err == nil {
		return packaged
	}
	return filepath.Join("bin", "orphe-core"+ext)
}

func main() {
	binary := flag.String("binary", defaultBinaryPath(), "Path to orphe-core executable (auto-detects ./binaries/<os>-<arch>/orphe-core)")
	relayAddr := flag.String("relay", "", "Required circuit-v2 Relay multiaddress")
	idAddr := flag.String("identification", "", "Required CRAT Identification multiaddress")
	enableMDNS := flag.Bool("mdns", false, "Enable opt-in LAN mDNS discovery")
	enableDHT := flag.Bool("dht", false, "Enable opt-in DHT discovery")
	flag.Parse()

	if *relayAddr == "" || *idAddr == "" {
		log.Fatalf("--relay and --identification are required (obtain them from https://orphecore.relay.oprueba.com/ or your own Relay/Identification servers)")
	}
	if _, err := os.Stat(*binary); err != nil {
		log.Fatalf("orphe-core binary not found at %q (specify --binary ./binaries/<os>-<arch>/orphe-core): %v", *binary, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	workDir, err := os.MkdirTemp("", "orphe-sdk-demo-*")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(workDir)

	// 1. Start local demo backend services on Node A's side (loopback-only):
	//    - HTTP server for TCP forwarding demo
	//    - UDP echo server for UDP forwarding demo
	httpAddr, stopHTTP := startDemoHTTPServer()
	defer stopHTTP()
	udpAddr, stopUDP := startDemoUDPEchoServer()
	defer stopUDP()
	fmt.Printf("[demo] Local HTTP backend: %s, UDP echo backend: %s\n", httpAddr, udpAddr)

	// 2. Launch two managed sidecar nodes (Node A and Node B).
	//    Each node binds an ephemeral loopback API port and generates a unique Bearer token.
	nodeA, err := orphe.StartManaged(ctx, orphe.LaunchOptions{
		BinaryPath:     *binary,
		StateDir:       filepath.Join(workDir, "node-a"),
		ListenIP:       "127.0.0.1",
		Relay:          *relayAddr,
		Identification: *idAddr,
		MDNS:           *enableMDNS,
		DHT:            *enableDHT,
	})
	if err != nil {
		log.Fatalf("start Node A: %v", err)
	}
	defer nodeA.Close()

	nodeB, err := orphe.StartManaged(ctx, orphe.LaunchOptions{
		BinaryPath:     *binary,
		StateDir:       filepath.Join(workDir, "node-b"),
		ListenIP:       "127.0.0.1",
		Relay:          *relayAddr,
		Identification: *idAddr,
		MDNS:           *enableMDNS,
		DHT:            *enableDHT,
	})
	if err != nil {
		log.Fatalf("start Node B: %v", err)
	}
	defer nodeB.Close()

	nodeC, err := orphe.StartManaged(ctx, orphe.LaunchOptions{
		BinaryPath:     *binary,
		StateDir:       filepath.Join(workDir, "node-c"),
		ListenIP:       "127.0.0.1",
		Relay:          *relayAddr,
		Identification: *idAddr,
		MDNS:           *enableMDNS,
		DHT:            *enableDHT,
	})
	if err != nil {
		log.Fatalf("start Node C: %v", err)
	}
	defer nodeC.Close()

	fmt.Printf("[node-a] Ready: pid=%d api=%s peer_id=%s\n", nodeA.Ready.PID, nodeA.Ready.APIAddress, nodeA.Ready.PeerID)
	fmt.Printf("[node-b] Ready: pid=%d api=%s peer_id=%s\n", nodeB.Ready.PID, nodeB.Ready.APIAddress, nodeB.Ready.PeerID)
	fmt.Printf("[node-c] Ready: pid=%d api=%s peer_id=%s\n", nodeC.Ready.PID, nodeC.Ready.APIAddress, nodeC.Ready.PeerID)

	// 3. Subscribe to Node A's real-time SSE event stream (/api/v1/events).
	evCtx, evCancel := context.WithCancel(ctx)
	defer evCancel()
	eventsA, _, err := nodeA.SubscribeEvents(evCtx)
	if err != nil {
		log.Fatalf("subscribe Node A events: %v", err)
	}
	go func() {
		for ev := range eventsA {
			fmt.Printf("[node-a][event] %s (%s)\n", ev.Event, ev.Timestamp)
		}
	}()

	// 4. Inspect Health, Node record, read-only Runtime Config, and Status.
	healthA, err := nodeA.Health(ctx)
	if err != nil {
		log.Fatalf("Node A health: %v", err)
	}
	cfgA, err := nodeA.Config(ctx)
	if err != nil {
		log.Fatalf("Node A config: %v", err)
	}
	statusA, err := nodeA.Status(ctx)
	if err != nil {
		log.Fatalf("Node A status: %v", err)
	}
	relayA, err := nodeA.Relay(ctx)
	if err != nil {
		log.Fatalf("Node A relay: %v", err)
	}
	dhtA, err := nodeA.DHT(ctx)
	if err != nil {
		log.Fatalf("Node A dht: %v", err)
	}
	recA, err := nodeA.Node(ctx)
	if err != nil {
		log.Fatalf("Node A info: %v", err)
	}
	fmt.Printf("[node-a] health=%s relay_active=%v (source=%s) crat_running=%v dht_enabled=%v mdns=%v addrs=%d\n",
		healthA, statusA.Relay.ReservationActive, relayA.Source, statusA.CRAT.Running, dhtA.Enabled, cfgA.MDNSEnabled, len(recA.Addrs))

	// 5. Exchange public pairing codes and perform explicit bidirectional pairing.
	codeA, err := nodeA.PairingCode(ctx)
	if err != nil {
		log.Fatalf("Node A pairing code: %v", err)
	}
	codeB, err := nodeB.PairingCode(ctx)
	if err != nil {
		log.Fatalf("Node B pairing code: %v", err)
	}
	codeC, err := nodeC.PairingCode(ctx)
	if err != nil {
		log.Fatalf("Node C pairing code: %v", err)
	}
	peerBOnA, err := nodeA.Pair(ctx, codeB)
	if err != nil {
		log.Fatalf("Node A pair B: %v", err)
	}
	peerCOnA, err := nodeA.Pair(ctx, codeC)
	if err != nil {
		log.Fatalf("Node A pair C: %v", err)
	}
	peerAOnB, err := nodeB.Pair(ctx, codeA)
	if err != nil {
		log.Fatalf("Node B pair A: %v", err)
	}
	peerAOnC, err := nodeC.Pair(ctx, codeA)
	if err != nil {
		log.Fatalf("Node C pair A: %v", err)
	}
	fmt.Printf("[pair] A<->B (%s) and A<->C (%s) paired\n", peerBOnA, peerCOnA)

	// Refresh peer addresses and inspect connection status.
	if err := nodeB.RefreshPeer(ctx, peerAOnB); err != nil {
		log.Printf("[warn] RefreshPeer: %v", err)
	}
	peersOnB, err := nodeB.Peers(ctx)
	if err != nil {
		log.Fatalf("Node B peers: %v", err)
	}
	for _, p := range peersOnB {
		fmt.Printf("[node-b] peer=%s connected=%v transport=%s remote=%s\n", p.PeerID, p.Connected, p.Transport, p.Remote)
	}
	peerDetail, err := nodeB.Peer(ctx, peerAOnB)
	if err != nil {
		log.Fatalf("Node B get single peer: %v", err)
	}
	fmt.Printf("[node-b] single peer lookup: id=%s connected=%v transport=%s\n", peerDetail.PeerID, peerDetail.Connected, peerDetail.Transport)

	// 6. Test libp2p application-layer Ping and SendMessage.
	pong, err := nodeB.Ping(ctx, peerAOnB)
	if err != nil {
		log.Fatalf("Node B ping A: %v", err)
	}
	ack, err := nodeB.SendMessage(ctx, peerAOnB, "hello from Orphe-Core Go SDK")
	if err != nil {
		log.Fatalf("Node B send message: %v", err)
	}
	fmt.Printf("[messaging] ping=%q message_reply=%q\n", pong, ack)

	// 7. Publish TCP HTTP service on Node A (explicitly authorizing Node B) and forward on Node B.
	if _, err := nodeA.AddService(ctx, orphe.Service{
		ID:           "demo-http",
		Protocol:     "tcp",
		Target:       httpAddr,
		AllowedPeers: []string{peerBOnA},
	}); err != nil {
		log.Fatalf("AddService TCP: %v", err)
	}
	svcs, err := nodeA.Services(ctx)
	if err != nil {
		log.Fatalf("ListServices: %v", err)
	}
	fmt.Printf("[node-a] published services: %d\n", len(svcs))

	tcpForwardAddr := pickFreeTCPAddr()
	if _, err := nodeB.AddForward(ctx, orphe.Forward{
		ID:        "to-http",
		Protocol:  "tcp",
		Listen:    tcpForwardAddr,
		PeerID:    peerAOnB,
		ServiceID: "demo-http",
	}); err != nil {
		log.Fatalf("AddForward TCP: %v", err)
	}
	fwds, err := nodeB.Forwards(ctx)
	if err != nil {
		log.Fatalf("ListForwards: %v", err)
	}
	fmt.Printf("[node-b] active forwards: %d\n", len(fwds))

	body, err := fetchHTTP("http://" + tcpForwardAddr + "/hello")
	if err != nil {
		log.Fatalf("HTTP through TCP forward failed: %v", err)
	}
	fmt.Printf("[tcp-forward] HTTP response through P2P tunnel: %q\n", body)

	// 8. Demonstrate live Service ACL enforcement with Node C:
	//    - C is paired with A, but NOT in demo-http allowed_peers -> access denied
	//    - AllowServicePeer grants C access -> succeeds
	//    - DenyServicePeer revokes C -> C denied while B keeps uninterrupted access
	tcpForwardAddrC := pickFreeTCPAddr()
	if _, err := nodeC.AddForward(ctx, orphe.Forward{
		ID:        "to-http-c",
		Protocol:  "tcp",
		Listen:    tcpForwardAddrC,
		PeerID:    peerAOnC,
		ServiceID: "demo-http",
	}); err != nil {
		log.Fatalf("Node C AddForward TCP: %v", err)
	}
	if _, err := fetchHTTP("http://" + tcpForwardAddrC + "/hello"); err == nil {
		log.Fatal("expected Node C HTTP request to fail before AllowServicePeer")
	}
	fmt.Println("[acl] Verified paired-but-unauthorized Node C cannot access demo-http")

	if err := nodeA.AllowServicePeer(ctx, "demo-http", peerCOnA); err != nil {
		log.Fatalf("AllowServicePeer C: %v", err)
	}
	bodyC, err := fetchHTTP("http://" + tcpForwardAddrC + "/hello")
	if err != nil {
		log.Fatalf("Node C HTTP after AllowServicePeer failed: %v", err)
	}
	fmt.Printf("[acl] Verified Node C access after AllowServicePeer: %q\n", bodyC)

	if err := nodeA.DenyServicePeer(ctx, "demo-http", peerCOnA); err != nil {
		log.Fatalf("DenyServicePeer C: %v", err)
	}
	if _, err := fetchHTTP("http://" + tcpForwardAddrC + "/hello"); err == nil {
		log.Fatal("expected Node C HTTP request to fail after DenyServicePeer")
	}
	bodyBStillOK, err := fetchHTTP("http://" + tcpForwardAddr + "/hello")
	if err != nil {
		log.Fatalf("Node B HTTP should remain allowed after denying C: %v", err)
	}
	fmt.Printf("[acl] Verified Node C revoked while Node B still receives: %q\n", bodyBStillOK)

	// 9. Publish UDP echo service on Node A and forward on Node B.
	if _, err := nodeA.AddService(ctx, orphe.Service{
		ID:           "demo-udp",
		Protocol:     "udp",
		Target:       udpAddr,
		AllowedPeers: []string{peerBOnA},
	}); err != nil {
		log.Fatalf("AddService UDP: %v", err)
	}
	udpForwardAddr := pickFreeUDPAddr()
	if _, err := nodeB.AddForward(ctx, orphe.Forward{
		ID:        "to-udp",
		Protocol:  "udp",
		Listen:    udpForwardAddr,
		PeerID:    peerAOnB,
		ServiceID: "demo-udp",
	}); err != nil {
		log.Fatalf("AddForward UDP: %v", err)
	}
	echoReply, err := roundTripUDP(udpForwardAddr, "ping-over-udp-sdk")
	if err != nil {
		log.Fatalf("UDP forward roundtrip failed: %v", err)
	}
	fmt.Printf("[udp-forward] UDP echo reply through P2P tunnel: %q\n", echoReply)

	// 10. Inspect active forwarding sessions on Node B.
	sessions, err := nodeB.Sessions(ctx)
	if err != nil {
		log.Fatalf("Sessions: %v", err)
	}
	fmt.Printf("[node-b] sessions observed: %d\n", len(sessions))
	for _, s := range sessions {
		fmt.Printf("  session id=%d proto=%s service=%s transport=%s tx=%d rx=%d dropped=%d\n",
			s.ID, s.Protocol, s.ServiceID, s.Transport, s.ToRemote, s.FromRemote, s.Dropped)
	}

	// 11. Clean up forwards, services, and pairing.
	if err := nodeB.RemoveForward(ctx, "to-http"); err != nil {
		log.Fatalf("RemoveForward TCP: %v", err)
	}
	if err := nodeC.RemoveForward(ctx, "to-http-c"); err != nil {
		log.Fatalf("RemoveForward TCP C: %v", err)
	}
	if err := nodeB.RemoveForward(ctx, "to-udp"); err != nil {
		log.Fatalf("RemoveForward UDP: %v", err)
	}
	if err := nodeA.RemoveService(ctx, "demo-http"); err != nil {
		log.Fatalf("RemoveService TCP: %v", err)
	}
	if err := nodeA.RemoveService(ctx, "demo-udp"); err != nil {
		log.Fatalf("RemoveService UDP: %v", err)
	}
	if err := nodeB.Unpair(ctx, peerAOnB); err != nil {
		log.Fatalf("Node B Unpair: %v", err)
	}
	if err := nodeC.Unpair(ctx, peerAOnC); err != nil {
		log.Fatalf("Node C Unpair: %v", err)
	}
	if err := nodeA.Unpair(ctx, peerBOnA); err != nil {
		log.Fatalf("Node A Unpair B: %v", err)
	}
	if err := nodeA.Unpair(ctx, peerCOnA); err != nil {
		log.Fatalf("Node A Unpair C: %v", err)
	}
	fmt.Println("[demo] Full SDK lifecycle completed and cleaned up successfully.")
}

func startDemoHTTPServer() (string, func()) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, "hello from Node A HTTP backend")
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	return ln.Addr().String(), func() { _ = srv.Close() }
}

func startDemoUDPEchoServer() (string, func()) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			_, _ = pc.WriteTo(buf[:n], addr)
		}
	}()
	return pc.LocalAddr().String(), func() { _ = pc.Close() }
}

func pickFreeTCPAddr() string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func pickFreeUDPAddr() string {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	addr := pc.LocalAddr().String()
	_ = pc.Close()
	return addr
}

func fetchHTTP(url string) (string, error) {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(raw))
	}
	return string(raw), nil
}

func roundTripUDP(addr, payload string) (string, error) {
	conn, err := net.DialTimeout("udp", addr, 5*time.Second)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte(payload)); err != nil {
		return "", err
	}
	buf := make([]byte, 2048)
	n, err := conn.Read(buf)
	if err != nil {
		return "", err
	}
	return string(buf[:n]), nil
}
