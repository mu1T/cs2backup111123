package lan

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"cs2backup/internal/version"
)

const (
	// DefaultUDPPort is the standard UDP port for CS2 config sharing discovery.
	DefaultUDPPort = 8766
	// MagicString identifies valid CS2 configuration broadcast packets.
	MagicString = "CS2CFG"
	// BroadcastInterval defines the frequency of announcement packets.
	BroadcastInterval = 3 * time.Second
	// DeviceTimeout defines when an inactive device is evicted.
	DeviceTimeout = 10 * time.Second
)

// DiscoveryMessage represents the broadcast payload format.
type DiscoveryMessage struct {
	Magic   string `json:"magic"`
	Name    string `json:"name"`
	Port    int    `json:"port"`
	Version string `json:"version"`
}

// DiscoveredDevice represents an active peer discovered on the local network.
type DiscoveredDevice struct {
	IP       string    `json:"ip"`
	Port     int       `json:"port"`
	Name     string    `json:"name"`
	Version  string    `json:"version"`
	LastSeen time.Time `json:"last_seen"`
	IsManual bool      `json:"is_manual"`
}

// DiscoveryService coordinates broadcasting local service availability and discovering peers.
type DiscoveryService struct {
	mu          sync.RWMutex
	udpPort     int
	httpPort    int
	shareName   string
	appVersion  string
	bindAddress string
	running     bool
	allowSelf   bool
	devices     map[string]*DiscoveredDevice
	listener    net.PacketConn
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
}

// NewDiscoveryService creates a new discovery service instance.
func NewDiscoveryService(httpPort int, shareName, appVersion string) *DiscoveryService {
	if shareName == "" {
		shareName = "CS2-Client"
	}
	if appVersion == "" {
		appVersion = version.Version
	}
	return &DiscoveryService{
		udpPort:    DefaultUDPPort,
		httpPort:   httpPort,
		shareName:  shareName,
		appVersion: appVersion,
		devices:    make(map[string]*DiscoveredDevice),
	}
}

// SetUDPPort configures the UDP broadcast/listening port (defaults to 8766).
func (s *DiscoveryService) SetUDPPort(port int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.udpPort = port
}

// SetHTTPPort updates the HTTP port announced in discovery broadcasts.
func (s *DiscoveryService) SetHTTPPort(port int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.httpPort = port
}

// SetShareName updates the device announcement name.
func (s *DiscoveryService) SetShareName(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shareName = name
}

// SetBindAddress configures the Shared NIC IPv4 address used to compute subnet-directed
// UDP broadcast targets per ADR-0015. Empty string reverts to global 255.255.255.255.
func (s *DiscoveryService) SetBindAddress(addr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bindAddress = strings.TrimSpace(addr)
}

// ResolveBroadcastTarget computes the IPv4 broadcast destination for a Shared NIC address.
// Empty bindAddr falls back to 255.255.255.255; a bound IPv4 address resolves to its
// subnet's directed broadcast address (e.g. 192.168.10.42/24 -> 192.168.10.255).
func ResolveBroadcastTarget(bindAddr string, ifaceAddrs func() ([]net.Addr, error)) string {
	const globalBroadcast = "255.255.255.255"
	bindAddr = strings.TrimSpace(bindAddr)
	if bindAddr == "" {
		return globalBroadcast
	}
	targetIP := net.ParseIP(bindAddr).To4()
	if targetIP == nil {
		return globalBroadcast
	}
	if ifaceAddrs == nil {
		ifaceAddrs = net.InterfaceAddrs
	}
	addrs, err := ifaceAddrs()
	if err != nil {
		return globalBroadcast
	}
	for _, a := range addrs {
		ipNet, ok := a.(*net.IPNet)
		if !ok || ipNet == nil {
			continue
		}
		ip4 := ipNet.IP.To4()
		if ip4 == nil || !ip4.Equal(targetIP) {
			continue
		}
		if len(ipNet.Mask) != net.IPv4len {
			continue
		}
		ones, bits := ipNet.Mask.Size()
		if bits != 32 || ones >= 32 {
			return globalBroadcast
		}
		bcast := make(net.IP, net.IPv4len)
		for i := 0; i < net.IPv4len; i++ {
			bcast[i] = ip4[i] | ^ipNet.Mask[i]
		}
		return bcast.String()
	}
	return globalBroadcast
}

// SetAllowSelf controls whether packets from the local device are recorded.
func (s *DiscoveryService) SetAllowSelf(allow bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.allowSelf = allow
}

// IsRunning reports whether the discovery service is actively listening and broadcasting.
func (s *DiscoveryService) IsRunning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running
}

// AddManualDevice explicitly registers a device IP and port.
func (s *DiscoveryService) AddManualDevice(ip string, port int, name string) {
	ip = strings.TrimSpace(ip)
	if ip == "" || port <= 0 {
		return
	}
	if name == "" {
		name = fmt.Sprintf("手动设备 (%s:%d)", ip, port)
	}

	key := fmt.Sprintf("%s:%d", ip, port)
	s.mu.Lock()
	defer s.mu.Unlock()

	s.devices[key] = &DiscoveredDevice{
		IP:       ip,
		Port:     port,
		Name:     name,
		Version:  "manual",
		LastSeen: time.Now(),
		IsManual: true,
	}
}

// RemoveManualDevice removes a manually added device matching ip and port.
// Auto-discovered devices are preserved; returns true only if a manual device was removed.
func (s *DiscoveryService) RemoveManualDevice(ip string, port int) bool {
	ip = strings.TrimSpace(ip)
	if ip == "" || port <= 0 {
		return false
	}

	key := fmt.Sprintf("%s:%d", ip, port)
	s.mu.Lock()
	defer s.mu.Unlock()

	dev, exists := s.devices[key]
	if !exists || !dev.IsManual {
		return false
	}
	delete(s.devices, key)
	return true
}

// GetDevices returns a snapshot of all discovered active and manual devices.
// Devices not seen for more than 10 seconds (excluding manual devices) are pruned.
func (s *DiscoveryService) GetDevices() []DiscoveredDevice {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.pruneExpiredLocked()

	list := make([]DiscoveredDevice, 0, len(s.devices))
	for _, dev := range s.devices {
		list = append(list, *dev)
	}

	// Sort: manual first, then by LastSeen descending
	sort.Slice(list, func(i, j int) bool {
		if list[i].IsManual != list[j].IsManual {
			return list[i].IsManual
		}
		return list[i].LastSeen.After(list[j].LastSeen)
	})

	return list
}

func (s *DiscoveryService) pruneExpiredLocked() {
	now := time.Now()
	for key, dev := range s.devices {
		if !dev.IsManual && now.Sub(dev.LastSeen) > DeviceTimeout {
			delete(s.devices, key)
		}
	}
}

// Start launches the UDP discovery listener and background broadcast loops.
func (s *DiscoveryService) Start() error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.ctx = ctx
	s.cancel = cancel

	port := s.udpPort
	s.mu.Unlock()

	lc := net.ListenConfig{
		Control: controlReusePort,
	}

	addr := fmt.Sprintf("0.0.0.0:%d", port)
	conn, err := lc.ListenPacket(ctx, "udp4", addr)
	if err != nil {
		cancel()
		return fmt.Errorf("failed to bind UDP discovery port %d: %w", port, err)
	}

	s.mu.Lock()
	s.listener = conn
	s.running = true
	s.mu.Unlock()

	s.wg.Add(3)
	go s.listenLoop(conn)
	go s.broadcastLoop(ctx)
	go s.evictionLoop(ctx)

	return nil
}

// Stop terminates discovery listening and broadcasting loops.
func (s *DiscoveryService) Stop() error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return nil
	}
	s.running = false
	if s.cancel != nil {
		s.cancel()
	}
	if s.listener != nil {
		_ = s.listener.Close()
	}
	s.mu.Unlock()

	s.wg.Wait()
	return nil
}

func (s *DiscoveryService) listenLoop(conn net.PacketConn) {
	defer s.wg.Done()
	buffer := make([]byte, 2048)

	for {
		n, remoteAddr, err := conn.ReadFrom(buffer)
		if err != nil {
			// Listener closed or shutdown
			return
		}

		if n <= 0 {
			continue
		}

		var msg DiscoveryMessage
		if err := json.Unmarshal(buffer[:n], &msg); err != nil {
			continue
		}

		if msg.Magic != MagicString || msg.Port <= 0 || msg.Port > 65535 {
			continue
		}

		remoteUDP, ok := remoteAddr.(*net.UDPAddr)
		if !ok || remoteUDP.IP == nil {
			continue
		}
		remoteIP := remoteUDP.IP.String()

		s.handleIncomingMessage(remoteIP, msg)
	}
}

func (s *DiscoveryService) handleIncomingMessage(remoteIP string, msg DiscoveryMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.allowSelf {
		// Filter out own broadcast: match HTTP port and local IP
		if msg.Port == s.httpPort {
			if remoteIP == "127.0.0.1" || remoteIP == "::1" {
				return
			}
			for _, localIP := range GetLocalIPs() {
				if remoteIP == localIP {
					return
				}
			}
		}
	}

	key := fmt.Sprintf("%s:%d", remoteIP, msg.Port)
	if existing, found := s.devices[key]; found {
		existing.LastSeen = time.Now()
		existing.Name = msg.Name
		existing.Version = msg.Version
	} else {
		s.devices[key] = &DiscoveredDevice{
			IP:       remoteIP,
			Port:     msg.Port,
			Name:     msg.Name,
			Version:  msg.Version,
			LastSeen: time.Now(),
			IsManual: false,
		}
	}
}

func (s *DiscoveryService) broadcastLoop(ctx context.Context) {
	defer s.wg.Done()

	lc := net.ListenConfig{
		Control: controlBroadcast,
	}

	openConn := func(bindAddr string) (net.PacketConn, error) {
		addr := ":0"
		if bindAddr != "" {
			addr = net.JoinHostPort(bindAddr, "0")
		}
		conn, err := lc.ListenPacket(ctx, "udp4", addr)
		if err != nil && bindAddr != "" {
			// Fall back to unbound egress if the configured NIC address is temporarily unavailable.
			return lc.ListenPacket(ctx, "udp4", ":0")
		}
		return conn, err
	}

	s.mu.RLock()
	activeBind := s.bindAddress
	s.mu.RUnlock()

	bconn, err := openConn(activeBind)
	if err != nil {
		return
	}
	defer func() {
		if bconn != nil {
			_ = bconn.Close()
		}
	}()

	// Initial broadcast immediately
	s.sendBroadcast(bconn)

	ticker := time.NewTicker(BroadcastInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.mu.RLock()
			currentBind := s.bindAddress
			s.mu.RUnlock()
			if currentBind != activeBind {
				if newConn, err := openConn(currentBind); err == nil {
					_ = bconn.Close()
					bconn = newConn
					activeBind = currentBind
				}
			}
			s.sendBroadcast(bconn)
		}
	}
}

func (s *DiscoveryService) sendBroadcast(conn net.PacketConn) {
	s.mu.RLock()
	msg := DiscoveryMessage{
		Magic:   MagicString,
		Name:    s.shareName,
		Port:    s.httpPort,
		Version: s.appVersion,
	}
	udpPort := s.udpPort
	bindAddr := s.bindAddress
	s.mu.RUnlock()

	data, err := json.Marshal(msg)
	if err != nil {
		return
	}

	// 1. Broadcast to Shared NIC subnet-directed broadcast (or 255.255.255.255 when unbound)
	bcastIP := ResolveBroadcastTarget(bindAddr, net.InterfaceAddrs)
	bcastAddr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:%d", bcastIP, udpPort))
	if err == nil {
		_, _ = conn.WriteTo(data, bcastAddr)
	}

	// 2. Local loopback broadcast for same-host testing
	loopAddr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("127.0.0.1:%d", udpPort))
	if err == nil {
		_, _ = conn.WriteTo(data, loopAddr)
	}
}

func (s *DiscoveryService) evictionLoop(ctx context.Context) {
	defer s.wg.Done()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.mu.Lock()
			s.pruneExpiredLocked()
			s.mu.Unlock()
		}
	}
}
