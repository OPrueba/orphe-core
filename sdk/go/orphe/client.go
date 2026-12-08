package orphe

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client communicates with a local Orphe-Core HTTP management API over loopback.
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

// Connect creates a Client targeting an already-running local Orphe-Core node.
// apiAddress must be a numeric loopback host:port (or localhost:port).
func Connect(apiAddress, apiToken string) (*Client, error) {
	host, _, err := net.SplitHostPort(apiAddress)
	if err != nil {
		return nil, fmt.Errorf("invalid API address %q: %w", apiAddress, err)
	}
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil, fmt.Errorf("API address must be loopback, got %q", host)
	}
	return &Client{
		baseURL:    "http://" + apiAddress,
		token:      apiToken,
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}, nil
}

type apiEnvelope struct {
	Status bool            `json:"status"`
	Data   json.RawMessage `json:"data,omitempty"`
	Error  string          `json:"error,omitempty"`
}

func (c *Client) do(ctx context.Context, method, path string, reqBody, out any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return err
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return err
	}
	var env apiEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		if resp.StatusCode >= 400 {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
		}
		return fmt.Errorf("invalid API JSON: %w", err)
	}
	if resp.StatusCode >= 400 || !env.Status {
		if env.Error != "" {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, env.Error)
		}
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if out != nil && len(env.Data) > 0 {
		return json.Unmarshal(env.Data, out)
	}
	return nil
}

func (c *Client) Health(ctx context.Context) (string, error) {
	var out struct {
		State string `json:"state"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v1/health", nil, &out); err != nil {
		return "", err
	}
	return out.State, nil
}

func (c *Client) Node(ctx context.Context) (PeerRecord, error) {
	var out PeerRecord
	err := c.do(ctx, http.MethodGet, "/api/v1/node", nil, &out)
	return out, err
}

func (c *Client) Config(ctx context.Context) (RuntimeConfig, error) {
	var out RuntimeConfig
	err := c.do(ctx, http.MethodGet, "/api/v1/config", nil, &out)
	return out, err
}

func (c *Client) Status(ctx context.Context) (RuntimeStatus, error) {
	var out RuntimeStatus
	err := c.do(ctx, http.MethodGet, "/api/v1/status", nil, &out)
	return out, err
}

func (c *Client) Relay(ctx context.Context) (RelayDiagnostics, error) {
	var out RelayDiagnostics
	err := c.do(ctx, http.MethodGet, "/api/v1/relay", nil, &out)
	return out, err
}

func (c *Client) DHT(ctx context.Context) (DHTDiagnostics, error) {
	var out DHTDiagnostics
	err := c.do(ctx, http.MethodGet, "/api/v1/dht", nil, &out)
	return out, err
}

func (c *Client) PairingCode(ctx context.Context) (string, error) {
	var out struct {
		PairingCode string `json:"pairing_code"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v1/node/pairing-code", nil, &out); err != nil {
		return "", err
	}
	return out.PairingCode, nil
}

func (c *Client) Peers(ctx context.Context) ([]Peer, error) {
	var out struct {
		Peers []Peer `json:"peers"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v1/peers", nil, &out); err != nil {
		return nil, err
	}
	return out.Peers, nil
}

func (c *Client) Peer(ctx context.Context, peerID string) (Peer, error) {
	var out Peer
	err := c.do(ctx, http.MethodGet, "/api/v1/peers/"+url.PathEscape(peerID), nil, &out)
	return out, err
}

func (c *Client) Pair(ctx context.Context, pairingCode string) (string, error) {
	var out struct {
		PeerID string `json:"peer_id"`
	}
	err := c.do(ctx, http.MethodPost, "/api/v1/peers", map[string]string{"pairing_code": pairingCode}, &out)
	return out.PeerID, err
}

func (c *Client) Unpair(ctx context.Context, peerID string) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/peers/"+url.PathEscape(peerID), nil, nil)
}

func (c *Client) RefreshPeer(ctx context.Context, peerID string) error {
	return c.do(ctx, http.MethodPost, "/api/v1/peers/"+url.PathEscape(peerID)+"/refresh", nil, nil)
}

func (c *Client) Ping(ctx context.Context, peerID string) (string, error) {
	var out struct {
		Reply string `json:"reply"`
	}
	err := c.do(ctx, http.MethodPost, "/api/v1/peers/"+url.PathEscape(peerID)+"/ping", nil, &out)
	return out.Reply, err
}

func (c *Client) SendMessage(ctx context.Context, peerID, message string) (string, error) {
	var out struct {
		Reply string `json:"reply"`
	}
	err := c.do(ctx, http.MethodPost, "/api/v1/peers/"+url.PathEscape(peerID)+"/message", map[string]string{"message": message}, &out)
	return out.Reply, err
}

func (c *Client) Services(ctx context.Context) ([]Service, error) {
	var out struct {
		Services []Service `json:"services"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v1/services", nil, &out); err != nil {
		return nil, err
	}
	return out.Services, nil
}

func (c *Client) AddService(ctx context.Context, svc Service) (Service, error) {
	var out Service
	err := c.do(ctx, http.MethodPost, "/api/v1/services", svc, &out)
	return out, err
}

func (c *Client) RemoveService(ctx context.Context, serviceID string) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/services/"+url.PathEscape(serviceID), nil, nil)
}

func (c *Client) AllowServicePeer(ctx context.Context, serviceID, peerID string) error {
	return c.do(ctx, http.MethodPost, "/api/v1/services/"+url.PathEscape(serviceID)+"/allowed-peers", map[string]string{"peer_id": peerID}, nil)
}

func (c *Client) DenyServicePeer(ctx context.Context, serviceID, peerID string) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/services/"+url.PathEscape(serviceID)+"/allowed-peers/"+url.PathEscape(peerID), nil, nil)
}

func (c *Client) Forwards(ctx context.Context) ([]Forward, error) {
	var out struct {
		Forwards []Forward `json:"forwards"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v1/forwards", nil, &out); err != nil {
		return nil, err
	}
	return out.Forwards, nil
}

func (c *Client) AddForward(ctx context.Context, fwd Forward) (Forward, error) {
	var out Forward
	err := c.do(ctx, http.MethodPost, "/api/v1/forwards", fwd, &out)
	return out, err
}

func (c *Client) RemoveForward(ctx context.Context, forwardID string) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/forwards/"+url.PathEscape(forwardID), nil, nil)
}

func (c *Client) Sessions(ctx context.Context) ([]Session, error) {
	var out struct {
		Sessions []Session `json:"sessions"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v1/sessions", nil, &out); err != nil {
		return nil, err
	}
	return out.Sessions, nil
}

// SubscribeEvents opens an SSE stream to /api/v1/events and returns a channel
// of parsed Event messages until ctx is canceled or the stream closes.
func (c *Client) SubscribeEvents(ctx context.Context) (<-chan Event, <-chan error, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/v1/events", nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Accept", "text/event-stream")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	streamClient := &http.Client{}
	resp, err := streamClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		return nil, nil, fmt.Errorf("SSE HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	events := make(chan Event, 32)
	errs := make(chan error, 1)
	go func() {
		defer close(events)
		defer close(errs)
		defer resp.Body.Close()

		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 4096), 256*1024)
		var eventType string
		var dataLines []string
		flush := func() {
			if len(dataLines) == 0 {
				eventType = ""
				return
			}
			payload := strings.Join(dataLines, "\n")
			isReady := eventType == "ready"
			eventType = ""
			dataLines = nil
			if isReady {
				return
			}
			var ev Event
			if err := json.Unmarshal([]byte(payload), &ev); err != nil {
				return
			}
			select {
			case events <- ev:
			case <-ctx.Done():
			}
		}
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				flush()
				continue
			}
			if strings.HasPrefix(line, ":") {
				continue
			}
			if v, ok := strings.CutPrefix(line, "event:"); ok {
				eventType = strings.TrimSpace(v)
			} else if v, ok := strings.CutPrefix(line, "data:"); ok {
				dataLines = append(dataLines, strings.TrimSpace(v))
			}
		}
		if err := scanner.Err(); err != nil && !errors.Is(err, context.Canceled) {
			errs <- err
		}
	}()
	return events, errs, nil
}
