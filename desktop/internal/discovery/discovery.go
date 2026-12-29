package discovery

import (
	"context"
	"encoding/json"
	"net"
	"runtime"
	"sort"
	"sync"
	"time"
)

const (
	PacketTypeBeacon   = "beacon"
	PacketTypeDiscover = "discover"
	PeerTTL            = 10 * time.Second
	BeaconInterval     = 2 * time.Second
)

type Packet struct {
	Type     string `json:"type"`
	ID       string `json:"id,omitempty"`
	Name     string `json:"name,omitempty"`
	Port     int    `json:"port,omitempty"`
	Platform string `json:"platform,omitempty"`
	Version  string `json:"version,omitempty"`
}

type Peer struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	IP       string    `json:"ip"`
	Port     int       `json:"port"`
	Platform string    `json:"platform"`
	Version  string    `json:"version"`
	LastSeen time.Time `json:"last_seen"`
}

// Service broadcasts this host on the LAN and tracks discovered peers.
type Service struct {
	selfID      string
	selfName    string
	servicePort int
	udpPort     int
	version     string

	mu    sync.RWMutex
	peers map[string]Peer
	nowFn func() time.Time
}

func NewService(selfID, selfName string, servicePort, udpPort int, version string) *Service {
	return &Service{
		selfID:      selfID,
		selfName:    selfName,
		servicePort: servicePort,
		udpPort:     udpPort,
		version:     version,
		peers:       make(map[string]Peer),
		nowFn:       time.Now,
	}
}

// Start runs the UDP listener and periodic LAN broadcaster until ctx is canceled.
func (s *Service) Start(ctx context.Context) error {
	addr := &net.UDPAddr{IP: net.IPv4zero, Port: s.udpPort}
	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		return err
	}

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	// Listener loop
	go func() {
		buf := make([]byte, 2048)
		for {
			n, remoteAddr, readErr := conn.ReadFromUDP(buf)
			if readErr != nil {
				return
			}
			var pkt Packet
			if err := json.Unmarshal(buf[:n], &pkt); err != nil {
				continue
			}
			switch pkt.Type {
			case PacketTypeBeacon:
				s.HandleBeacon(pkt, remoteAddr.IP.String())
			case PacketTypeDiscover:
				s.sendBeaconTo(conn, remoteAddr)
			}
		}
	}()

	// Broadcaster loop
	go func() {
		ticker := time.NewTicker(BeaconInterval)
		defer ticker.Stop()
		s.broadcastBeacon(conn)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.broadcastBeacon(conn)
				s.PruneExpired()
			}
		}
	}()

	return nil
}

// HandleBeacon records or updates a discovered LAN peer.
func (s *Service) HandleBeacon(pkt Packet, ip string) {
	if pkt.ID == "" || pkt.ID == s.selfID || pkt.Port <= 0 {
		return
	}
	s.mu.Lock()
	s.peers[pkt.ID] = Peer{
		ID:       pkt.ID,
		Name:     pkt.Name,
		IP:       ip,
		Port:     pkt.Port,
		Platform: pkt.Platform,
		Version:  pkt.Version,
		LastSeen: s.nowFn(),
	}
	s.mu.Unlock()
}

// PruneExpired removes peers that have not been seen within PeerTTL.
func (s *Service) PruneExpired() {
	cutoff := s.nowFn().Add(-PeerTTL)
	s.mu.Lock()
	for id, peer := range s.peers {
		if peer.LastSeen.Before(cutoff) {
			delete(s.peers, id)
		}
	}
	s.mu.Unlock()
}

// Peers returns active LAN peers sorted by ID.
func (s *Service) Peers() []Peer {
	s.PruneExpired()
	s.mu.RLock()
	out := make([]Peer, 0, len(s.peers))
	for _, p := range s.peers {
		out = append(out, p)
	}
	s.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Lookup finds a peer by 9-digit device ID.
func (s *Service) Lookup(id string) (Peer, bool) {
	s.PruneExpired()
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.peers[id]
	return p, ok
}

func (s *Service) beaconBytes() []byte {
	raw, _ := json.Marshal(Packet{
		Type:     PacketTypeBeacon,
		ID:       s.selfID,
		Name:     s.selfName,
		Port:     s.servicePort,
		Platform: runtime.GOOS,
		Version:  s.version,
	})
	return raw
}

func (s *Service) sendBeaconTo(conn *net.UDPConn, dst *net.UDPAddr) {
	_, _ = conn.WriteToUDP(s.beaconBytes(), dst)
}

func (s *Service) broadcastBeacon(conn *net.UDPConn) {
	payload := s.beaconBytes()
	targets := broadcastAddrs(s.udpPort)
	for _, dst := range targets {
		_, _ = conn.WriteToUDP(payload, dst)
	}
}

func broadcastAddrs(port int) []*net.UDPAddr {
	seen := map[string]struct{}{"255.255.255.255": {}}
	out := []*net.UDPAddr{{IP: net.IPv4bcast, Port: port}}

	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || len(ipNet.Mask) != 4 {
				continue
			}
			bcast := make(net.IP, 4)
			for i := 0; i < 4; i++ {
				bcast[i] = ip4[i] | ^ipNet.Mask[i]
			}
			key := bcast.String()
			if _, exists := seen[key]; !exists {
				seen[key] = struct{}{}
				out = append(out, &net.UDPAddr{IP: bcast, Port: port})
			}
		}
	}
	return out
}

// LocalIPv4s returns non-loopback local IPv4 addresses for display.
func LocalIPv4s() []string {
	var ips []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return ips
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipNet, ok := a.(*net.IPNet); ok {
				if ip4 := ipNet.IP.To4(); ip4 != nil {
					ips = append(ips, ip4.String())
				}
			}
		}
	}
	sort.Strings(ips)
	return ips
}
