package orphe

import "time"

// LaunchOptions configures a managed Orphe-Core sidecar process.
type LaunchOptions struct {
	// BinaryPath is the path to the signed orphe-core executable.
	// If empty, "orphe-core" is looked up in PATH.
	BinaryPath string
	StateDir   string
	ListenIP   string
	ListenPort int
	Advertise  string
	// Relay is the required circuit-v2 Relay multiaddress.
	Relay string
	// Identification is the required CRAT Identification multiaddress.
	Identification string
	UDPMode        string
	MDNS           bool
	DHT            bool
	Bootstrap      string
	Pair           string
	APIListen      string
	APIToken       string
	LowMemory      bool
	MemLimitMB     int
	StartTimeout   time.Duration
}

// ReadyInfo is emitted by orphe-core --embedded when the local API is ready.
type ReadyInfo struct {
	Event      string `json:"event"`
	PID        int    `json:"pid"`
	APIAddress string `json:"api_address"`
	APIToken   string `json:"api_token,omitempty"`
	PeerID     string `json:"peer_id"`
}

// Event represents an asynchronous event pushed by /api/v1/events.
type Event struct {
	Event     string `json:"event"`
	Timestamp string `json:"timestamp"`
}

// PeerRecord is the public identity and multiaddress record of a node.
type PeerRecord struct {
	Version int      `json:"version"`
	PeerID  string   `json:"peer_id"`
	Addrs   []string `json:"addrs"`
}

// Peer describes a manually paired remote peer and its live transport state.
type Peer struct {
	PeerID    string   `json:"peer_id"`
	Addresses []string `json:"addresses"`
	Connected bool     `json:"connected"`
	Transport string   `json:"transport"`
	Remote    string   `json:"remote"`
}

// Service publishes a local loopback TCP or UDP target to authorized peers.
type Service struct {
	ID           string   `json:"id"`
	Protocol     string   `json:"protocol"`
	Target       string   `json:"target"`
	AllowedPeers []string `json:"allowed_peers"`
}

// Forward binds a local loopback listener and forwards traffic to a remote peer's service.
type Forward struct {
	ID        string `json:"id"`
	Protocol  string `json:"protocol"`
	Listen    string `json:"listen"`
	PeerID    string `json:"peer_id"`
	ServiceID string `json:"service_id"`
}

// Session represents an active application forwarding session.
type Session struct {
	ID         uint64    `json:"id"`
	RuleID     string    `json:"rule_id"`
	ServiceID  string    `json:"service_id"`
	Protocol   string    `json:"protocol"`
	PeerID     string    `json:"peer_id"`
	Since      time.Time `json:"since"`
	ToRemote   int64     `json:"to_remote"`
	FromRemote int64     `json:"from_remote"`
	Dropped    uint64    `json:"dropped"`
	Transport  string    `json:"transport"`
}

// RuntimeConfig is the read-only effective startup configuration reported by /api/v1/config.
type RuntimeConfig struct {
	StateDir              string   `json:"state_dir,omitempty"`
	ListenIP              string   `json:"listen_ip,omitempty"`
	ListenPort            int      `json:"listen_port"`
	Advertise             string   `json:"advertise,omitempty"`
	APIListen             string   `json:"api_listen,omitempty"`
	UDPMode               string   `json:"udp_mode,omitempty"`
	RelayAddress          string   `json:"relay_address,omitempty"`
	RelaySource           string   `json:"relay_source,omitempty"`
	IdentificationAddress string   `json:"identification_address,omitempty"`
	IdentificationSource  string   `json:"identification_source,omitempty"`
	BootstrapAddresses    []string `json:"bootstrap_addresses"`
	BootstrapSource       string   `json:"bootstrap_source,omitempty"`
	MDNSEnabled           bool     `json:"mdns_enabled"`
	DHTEnabled            bool     `json:"dht_enabled"`
	RelayEnabled          bool     `json:"relay_enabled"`
	CRATEnabled           bool     `json:"crat_enabled"`
}

// RelayHealth reports circuit-v2 reservation health for the configured Relay.
type RelayHealth struct {
	Connected          bool      `json:"connected"`
	ReservationActive  bool      `json:"reservation_active"`
	ReservationExpires time.Time `json:"reservation_expires,omitempty"`
	LastReservedAt     time.Time `json:"last_reserved_at,omitempty"`
	LastError          string    `json:"last_error,omitempty"`
}

// RelayStatus combines the configured Relay address with live RelayHealth.
type RelayStatus struct {
	Address string `json:"address"`
	RelayHealth
}

// CRATStatus reports the state of the relay-assisted hole-punch worker.
type CRATStatus struct {
	Running                bool   `json:"running"`
	ObservedPublicEndpoint string `json:"observed_public_endpoint,omitempty"`
}

// DHTStatus reports the active DHT worker and Bootstrap connection counts.
type DHTStatus struct {
	Running            bool     `json:"running"`
	BootstrapConnected int      `json:"bootstrap_connected"`
	BootstrapTotal     int      `json:"bootstrap_total"`
	ConnectedPeers     []string `json:"connected_peers"`
}

// MDNSStatus reports opt-in LAN mDNS discovery state.
type MDNSStatus struct {
	Enabled bool `json:"enabled"`
	Running bool `json:"running"`
}

// RuntimeStatus is the live diagnostics snapshot returned by /api/v1/status.
type RuntimeStatus struct {
	Relay RelayStatus `json:"relay"`
	CRAT  CRATStatus  `json:"crat"`
	DHT   DHTStatus   `json:"dht"`
	MDNS  MDNSStatus  `json:"mdns"`
}

// RelayDiagnostics is returned by /api/v1/relay.
type RelayDiagnostics struct {
	Address               string     `json:"address"`
	Source                string     `json:"source"`
	Connected             bool       `json:"connected"`
	ReservationActive     bool       `json:"reservation_active"`
	ReservationExpires    time.Time  `json:"reservation_expires,omitempty"`
	LastReservedAt        time.Time  `json:"last_reserved_at,omitempty"`
	LastError             string     `json:"last_error,omitempty"`
	IdentificationAddress string     `json:"identification_address"`
	IdentificationSource  string     `json:"identification_source"`
	CRAT                  CRATStatus `json:"crat"`
}

// DHTDiagnostics is returned by /api/v1/dht.
type DHTDiagnostics struct {
	Enabled            bool     `json:"enabled"`
	Running            bool     `json:"running"`
	BootstrapAddresses []string `json:"bootstrap_addresses"`
	BootstrapSource    string   `json:"bootstrap_source"`
	BootstrapTotal     int      `json:"bootstrap_total"`
	BootstrapConnected int      `json:"bootstrap_connected"`
	ConnectedPeers     []string `json:"connected_peers"`
}
