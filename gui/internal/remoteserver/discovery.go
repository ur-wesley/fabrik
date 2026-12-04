package remoteserver

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net"
	"os"
	"strconv"
	"sync"
	"time"
	"unicode"
)

// DiscoveryPort is the UDP port the discovery responder listens on.
const DiscoveryPort = 7421

const (
	// discoveryMagic opens every probe and reply-capable packet.
	discoveryMagic = "FBKD1"
	// discoveryNonceLen is the nonce length that follows the magic.
	discoveryNonceLen = 16
	// discoveryPacketLen is the size of a probe and the largest reply.
	discoveryPacketLen = 512
	// discoveryNameMax caps the reply's Name in characters.
	discoveryNameMax = 64
	// discoveryRepliesPerWindow replies are sent per source IP within discoveryWindow. Extra probes get no reply.
	discoveryRepliesPerWindow = 5
	discoveryWindow           = 10 * time.Second
	// discoveryMaxSources bounds the per-IP limiter map.
	discoveryMaxSources = 1024
	// discoveryReadBuf is large enough to read any probe the responder could be sent.
	discoveryReadBuf = 2048
)

// DiscoveryReply is the JSON a responder sends back to a probe. Approval is true on a GUI host that can
// approve pair requests.
type DiscoveryReply struct {
	V           int    `json:"v"`
	ServerID    string `json:"server_id"`
	Name        string `json:"name"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Fingerprint string `json:"fp"`
	AppVersion  string `json:"app_version"`
	Nonce       string `json:"nonce"`
	Approval    bool   `json:"approval"`
}

// EncodeProbe returns a discovery probe: the magic, the nonce, then zero padding to 512 bytes.
func EncodeProbe(nonce [16]byte) []byte {
	p := make([]byte, discoveryPacketLen)
	copy(p, discoveryMagic)
	copy(p[len(discoveryMagic):], nonce[:])
	return p
}

// discoveryListen opens the UDP socket for the responder on the wildcard address of the given network
// ("udp4" or "udp6") at DiscoveryPort. It is a package var so tests can use a loopback socket instead.
var discoveryListen = func(network string) (net.PacketConn, error) {
	return net.ListenPacket(network, ":"+strconv.Itoa(DiscoveryPort))
}

// Responder answers discovery probes on one UDP socket. It is created by StartResponder and stopped by Close.
type Responder struct {
	conn  net.PacketConn
	info  func() DiscoveryReply
	allow func(ip string) bool
	limit *replyLimiter
	once  sync.Once
	done  chan struct{}
}

// StartResponder opens a socket with listenUDP and answers probes in the background. info returns the reply
// fields for each answer. allow reports whether a source IP may be answered. The responder stops when ctx ends
// or Close is called.
func StartResponder(
	ctx context.Context,
	listenUDP func() (net.PacketConn, error),
	info func() DiscoveryReply,
	allow func(ip string) bool,
) (*Responder, error) {
	if listenUDP == nil || info == nil || allow == nil {
		return nil, errors.New("remoteserver: discovery responder needs listen, info and allow")
	}
	conn, err := listenUDP()
	if err != nil {
		return nil, err
	}
	r := &Responder{
		conn:  conn,
		info:  info,
		allow: allow,
		limit: newReplyLimiter(time.Now),
		done:  make(chan struct{}),
	}
	go r.serve()
	go func() {
		select {
		case <-ctx.Done():
			_ = r.Close()
		case <-r.done:
		}
	}()
	return r, nil
}

// Close stops the responder and closes its socket. It waits for the read loop to end and is safe to call twice.
func (r *Responder) Close() error {
	var err error
	r.once.Do(func() { err = r.conn.Close() })
	<-r.done
	return err
}

// serve reads probes until the socket closes. Read errors that are not a close are retried, because Windows
// reports ICMP port-unreachable as a read error on UDP sockets.
func (r *Responder) serve() {
	defer close(r.done)
	buf := make([]byte, discoveryReadBuf)
	for {
		n, addr, err := r.conn.ReadFrom(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if !validProbe(buf[:n]) {
			continue
		}
		udp, ok := addr.(*net.UDPAddr)
		if !ok {
			continue
		}
		ip := udp.IP.String()
		if !r.allow(ip) || !r.limit.allow(ip) {
			continue
		}
		reply, ok := r.buildReply(buf[len(discoveryMagic) : len(discoveryMagic)+discoveryNonceLen])
		if !ok {
			continue
		}
		_, _ = r.conn.WriteTo(reply, addr)
	}
}

// validProbe reports whether p is at least 512 bytes and starts with the magic.
func validProbe(p []byte) bool {
	return len(p) >= discoveryPacketLen && string(p[:len(discoveryMagic)]) == discoveryMagic
}

// buildReply encodes the reply for a probe with the given nonce. The reply is never larger than the probe or
// 512 bytes; when it would be, Name is shortened until it fits.
func (r *Responder) buildReply(nonce []byte) ([]byte, bool) {
	rep := r.info()
	rep.V = 1
	rep.Nonce = hex.EncodeToString(nonce)
	rep.Name = sanitizeDiscoveryName(rep.Name)
	for {
		raw, err := json.Marshal(rep)
		if err != nil {
			return nil, false
		}
		if len(raw) <= discoveryPacketLen {
			return raw, true
		}
		runes := []rune(rep.Name)
		if len(runes) == 0 {
			return nil, false
		}
		rep.Name = string(runes[:len(runes)-1])
	}
}

// sanitizeDiscoveryName keeps printable characters only and caps the result at discoveryNameMax characters.
func sanitizeDiscoveryName(name string) string {
	out := make([]rune, 0, discoveryNameMax)
	for _, c := range name {
		if len(out) == discoveryNameMax {
			break
		}
		if unicode.IsPrint(c) {
			out = append(out, c)
		}
	}
	return string(out)
}

// replyLimiter allows discoveryRepliesPerWindow replies per source IP in each discoveryWindow.
type replyLimiter struct {
	mu   sync.Mutex
	now  func() time.Time
	hits map[string][]time.Time
}

func newReplyLimiter(now func() time.Time) *replyLimiter {
	return &replyLimiter{now: now, hits: make(map[string][]time.Time)}
}

// allow records a reply to ip and reports whether it may be sent. A new source is refused when the map is full
// even after pruning expired entries.
func (l *replyLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	cutoff := now.Add(-discoveryWindow)

	recent, known := l.hits[ip]
	if !known && len(l.hits) >= discoveryMaxSources {
		l.prune(cutoff)
		if len(l.hits) >= discoveryMaxSources {
			return false
		}
	}
	kept := recent[:0]
	for _, t := range recent {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= discoveryRepliesPerWindow {
		l.hits[ip] = kept
		return false
	}
	l.hits[ip] = append(kept, now)
	return true
}

// prune drops sources whose newest reply is not after cutoff. Caller holds mu.
func (l *replyLimiter) prune(cutoff time.Time) {
	for ip, ts := range l.hits {
		if len(ts) == 0 || !ts[len(ts)-1].After(cutoff) {
			delete(l.hits, ip)
		}
	}
}

// discoveryReplyFor returns the reply builder for a server whose TCP listener is tcp. Every field is fixed
// once the server is created, so the builder reads no mutable state and needs no lock. An advertise address
// replaces the listener host and port, so a bridge-mode container reports its reachable Tailscale/LAN address.
func (s *Server) discoveryReplyFor(tcp *net.TCPAddr) func() DiscoveryReply {
	host := ""
	port := tcp.Port
	if s.cfg.AdvertiseAddr != "" {
		adv := resolveAdvertiseAddr(s.cfg.AdvertiseAddr, tcp.String())
		if h, p, err := net.SplitHostPort(adv); err == nil {
			host = h
			if n, err := strconv.Atoi(p); err == nil {
				port = n
			}
		}
	} else if !tcp.IP.IsUnspecified() {
		host = tcp.IP.String()
	}
	name, _ := os.Hostname()
	return func() DiscoveryReply {
		return DiscoveryReply{
			ServerID:    s.serverID,
			Name:        name,
			Host:        host,
			Port:        port,
			Fingerprint: s.fingerprint,
			AppVersion:  s.deps.AppVersion,
			Approval:    approverAvailable(s.deps.Approver),
		}
	}
}

// startDiscoveryLocked runs the discovery responders when discovery is enabled. A listen failure (for example
// another Fabrik holds the port) leaves discovery off and the TCP server running. Caller holds mu.
func (s *Server) startDiscoveryLocked() {
	s.discoveryActive = false
	if !s.cfg.DiscoveryEnabled() || s.discoveryReply == nil {
		return
	}
	allow := func(ip string) bool { return AllowedIP(net.ParseIP(ip)) }
	ctx := context.Background()
	r4, err := StartResponder(ctx, func() (net.PacketConn, error) { return discoveryListen("udp4") }, s.discoveryReply, allow)
	if err != nil {
		log.Printf("remoteserver: discovery unavailable, UDP port %d: %v", DiscoveryPort, err)
		s.audit.Log("discovery_unavailable", map[string]any{"port": DiscoveryPort, "error": err.Error()})
		return
	}
	s.discovery = []*Responder{r4}
	s.discoveryActive = true
	// The IPv6 socket is optional: IPv4 discovery works without it.
	r6, err := StartResponder(ctx, func() (net.PacketConn, error) { return discoveryListen("udp6") }, s.discoveryReply, allow)
	if err != nil {
		log.Printf("remoteserver: discovery IPv6 unavailable, UDP port %d: %v", DiscoveryPort, err)
		return
	}
	s.discovery = append(s.discovery, r6)
}

// stopDiscoveryLocked closes every discovery responder. Caller holds mu.
func (s *Server) stopDiscoveryLocked() {
	for _, r := range s.discovery {
		_ = r.Close()
	}
	s.discovery = nil
	s.discoveryActive = false
}

// DiscoveryActive reports whether the discovery responder is answering probes. It is false when discovery is
// off or its port is in use.
func (s *Server) DiscoveryActive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.discoveryActive
}

// SetDiscovery turns the discovery responder on or off while the server runs. The TCP server keeps running.
// Before the server starts, it only records the choice for the start.
func (s *Server) SetDiscovery(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.Discovery = &on
	if !s.started || s.closed {
		return
	}
	s.stopDiscoveryLocked()
	s.startDiscoveryLocked()
}
