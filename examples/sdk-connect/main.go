// Command sdk-connect demonstrates connecting to an already-running Orphe-Core
// node using the public Go Thin SDK (sdk/go/orphe), authenticating with a
// Bearer token, inspecting node state, and streaming live SSE events.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"oprueba.com/orphe-core/sdk/go/orphe"
)

func main() {
	apiAddr := flag.String("api-address", "127.0.0.1:18700", "Local loopback API address of running orphe-core node")
	apiToken := flag.String("api-token", os.Getenv("ORPHE_CORE_API_TOKEN"), "Optional Bearer token (or ORPHE_CORE_API_TOKEN)")
	pairCode := flag.String("pair", "", "Optional remote pairing code to pair immediately")
	pingPeer := flag.String("ping", "", "Optional paired Peer ID to ping")
	sendPeer := flag.String("send-peer", "", "Optional paired Peer ID to send --message to")
	message := flag.String("message", "", "Message text for --send-peer")
	watchEvents := flag.Bool("watch-events", false, "Stream live SSE events from /api/v1/events until Ctrl+C")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	client, err := orphe.Connect(*apiAddr, *apiToken)
	if err != nil {
		log.Fatalf("connect: %v", err)
	}

	health, err := client.Health(ctx)
	if err != nil {
		log.Fatalf("health: %v", err)
	}
	node, err := client.Node(ctx)
	if err != nil {
		log.Fatalf("node: %v", err)
	}
	cfg, err := client.Config(ctx)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	code, err := client.PairingCode(ctx)
	if err != nil {
		log.Fatalf("pairing code: %v", err)
	}

	fmt.Printf("Health:       %s\n", health)
	fmt.Printf("Peer ID:      %s\n", node.PeerID)
	fmt.Printf("Relay:        %s (source=%s)\n", cfg.RelayAddress, cfg.RelaySource)
	fmt.Printf("DHT/mDNS:     dht=%v mdns=%v\n", cfg.DHTEnabled, cfg.MDNSEnabled)
	fmt.Printf("Pairing Code: %s\n", code)

	if *pairCode != "" {
		id, err := client.Pair(ctx, *pairCode)
		if err != nil {
			log.Fatalf("pair: %v", err)
		}
		fmt.Printf("Paired:       %s\n", id)
	}

	if *pingPeer != "" {
		reply, err := client.Ping(ctx, *pingPeer)
		if err != nil {
			log.Fatalf("ping: %v", err)
		}
		fmt.Printf("Ping Reply:   %s\n", reply)
	}

	if *sendPeer != "" && *message != "" {
		reply, err := client.SendMessage(ctx, *sendPeer, *message)
		if err != nil {
			log.Fatalf("send message: %v", err)
		}
		fmt.Printf("Send Reply:   %s\n", reply)
	}

	peers, err := client.Peers(ctx)
	if err != nil {
		log.Fatalf("peers: %v", err)
	}
	services, err := client.Services(ctx)
	if err != nil {
		log.Fatalf("services: %v", err)
	}
	forwards, err := client.Forwards(ctx)
	if err != nil {
		log.Fatalf("forwards: %v", err)
	}
	sessions, err := client.Sessions(ctx)
	if err != nil {
		log.Fatalf("sessions: %v", err)
	}

	summary, _ := json.MarshalIndent(map[string]any{
		"peers":    peers,
		"services": services,
		"forwards": forwards,
		"sessions": sessions,
	}, "", "  ")
	fmt.Println(string(summary))

	if *watchEvents {
		fmt.Println("Streaming /api/v1/events (press Ctrl+C to stop)...")
		events, errs, err := client.SubscribeEvents(ctx)
		if err != nil {
			log.Fatalf("subscribe events: %v", err)
		}
		for {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-events:
				if !ok {
					return
				}
				fmt.Printf("[%s] %s\n", ev.Timestamp, ev.Event)
			case err, ok := <-errs:
				if ok && err != nil {
					log.Fatalf("event stream error: %v", err)
				}
				return
			}
		}
	}
}
