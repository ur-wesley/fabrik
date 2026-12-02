package remoteclient

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

const (
	// discoveryProbeEvery is the probe interval while the discovery client runs.
	discoveryProbeEvery = 5 * time.Second
	// discoveryEntryTTL is how long a server stays listed after its last reply, and how old a probe's nonce
	// may be for its replies to count.
	discoveryEntryTTL = 15 * time.Second
	// discoveryMaxName caps the displayed name in runes.
	discoveryMaxName = 64
	// discoveryReadBuf is larger than any reply the responder sends (512 bytes).
	discoveryReadBuf = 2048
	// discoveryMaxEntries caps the list. New server IDs are ignored while it is full.
	discoveryMaxEntries = 256
	// discoveryNotifyDebounce coalesces change notifications from a burst of replies into one event.
	discoveryNotifyDebounce = 250 * time.Millisecond
)

// DiscoveredServer is one Fabrik server that answered a discovery probe. Name, Fingerprint and AppVersion come
// from the reply and are for display only; pairing still binds through the SAS or the code proof.
// Conflict is set when a reply claiming the same server_id came from another source IP. The first source keeps
// the entry, and Pair must be refused for it.
type DiscoveredServer struct {
	ServerID    string    `json:"server_id"`
	Name        string    `json:"name"`
	Address     string    `json:"address"`
	Fingerprint string    `json:"fingerprint"`
	AppVersion  string    `json:"app_version"`
	Via         string    `json:"via"`
	Approval    bool      `json:"approval"`
	Paired      bool      `json:"paired"`
	Reachable   bool      `json:"reachable"`
	Conflict    bool      `json:"conflict"`
	LastSeen    time.Time `json:"last_seen"`
}

// DiscoveryOptions are the seams of a DiscoverySession. A nil field takes the production default.
type DiscoveryOptions struct {
	// Listen opens the probe socket. Default: an ephemeral udp4 socket on 0.0.0.0.
	Listen func() (net.PacketConn, error)
	// Targets returns the probe destinations for one round, given the Tailscale peers. Default: directed
	// broadcasts of this machine's private IPv4 subnets (only when broadcast is enabled) plus the peers.
	Targets func(peers []netip.Addr) []netip.AddrPort
	// Tailscale returns the online peers. Default: TailscalePeers. It is cached for 30 s.
	Tailscale func(ctx context.Context) ([]netip.Addr, error)
	// IsPaired reports whether a saved environment has this server ID.
	IsPaired func(serverID string) bool
	// OwnServerID returns this machine's server ID, which is never listed. It is read once, when the
	// session is created.
	OwnServerID func() string
	// OnChange receives the full list when it changes. It is called outside the session's locks.
	OnChange func(list []DiscoveredServer)
	// Now is the clock. Default: time.Now.
	Now func() time.Time
	// Interval is the probe interval. Default: 5 s.
	Interval time.Duration
}

// sighting is the first reply seen for a server_id: the source IP, the address it was reached at, its fingerprint,
// and whether the reply used a wildcard host.
type sighting struct {
	src      netip.Addr
	address  string
	fp       string
	wildcard bool
}

// DiscoverySession probes the network for Fabrik servers and keeps the replies that pass the checks.
type DiscoverySession struct {
	opts      DiscoveryOptions
	tailscale *peerCache
	own       string

	// notifyMu keeps OnChange calls in order.
	notifyMu sync.Mutex

	mu          sync.Mutex
	conn        net.PacketConn
	cancel      context.CancelFunc
	broadcastOK bool
	tsMissing   bool
	entries     map[string]DiscoveredServer
	// sources records how each listed server_id was first seen. It decides conflicts and never changes after insert.
	sources     map[string]sighting
	nonces      map[[16]byte]time.Time
	notifyTimer *time.Timer
	emitted     []DiscoveredServer
	emittedMiss bool
}

// NewDiscoverySession returns a session that is not running. Call Start to probe.
func NewDiscoverySession(opts DiscoveryOptions) *DiscoverySession {
	if opts.Listen == nil {
		opts.Listen = openDiscoverySocket
	}
	if opts.Tailscale == nil {
		opts.Tailscale = TailscalePeers
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Interval <= 0 {
		opts.Interval = discoveryProbeEvery
	}
	d := &DiscoverySession{
		opts:    opts,
		entries: map[string]DiscoveredServer{},
		sources: map[string]sighting{},
		nonces:  map[[16]byte]time.Time{},
	}
	if opts.OwnServerID != nil {
		d.own = opts.OwnServerID()
	}
	d.tailscale = &peerCache{fetch: opts.Tailscale, now: opts.Now}
	if opts.Targets == nil {
		d.opts.Targets = d.defaultTargets
	}
	return d
}

// openDiscoverySocket opens the probe socket on an ephemeral port. Replies come back to it.
func openDiscoverySocket() (net.PacketConn, error) {
	return net.ListenPacket("udp4", "0.0.0.0:0")
}

// enableBroadcast sets SO_BROADCAST on conn so directed broadcast probes can be sent.
func enableBroadcast(conn net.PacketConn) error {
	sc, ok := conn.(interface {
		SyscallConn() (syscall.RawConn, error)
	})
	if !ok {
		return errors.New("probe socket has no file descriptor")
	}
	raw, err := sc.SyscallConn()
	if err != nil {
		return err
	}
	var setErr error
	if err := raw.Control(func(fd uintptr) { setErr = setBroadcast(fd) }); err != nil {
		return err
	}
	return setErr
}

// Start opens the probe socket and probes at once and then every Interval. A second call while running is a
// no-op. Stop ends it.
func (d *DiscoverySession) Start(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn != nil {
		return nil
	}
	conn, err := d.opts.Listen()
	if err != nil {
		return err
	}
	d.broadcastOK = true
	if err := enableBroadcast(conn); err != nil {
		d.broadcastOK = false
		log.Printf("remote discovery: broadcast unavailable, probing unicast targets only: %v", err)
	}
	runCtx, cancel := context.WithCancel(ctx)
	d.conn = conn
	d.cancel = cancel
	go d.read(runCtx, conn)
	go d.loop(runCtx)
	return nil
}

// Stop ends probing, closes the socket and forgets every entry. It is safe to call more than once.
func (d *DiscoverySession) Stop() {
	d.mu.Lock()
	conn, cancel := d.conn, d.cancel
	d.conn, d.cancel = nil, nil
	d.entries = map[string]DiscoveredServer{}
	d.sources = map[string]sighting{}
	d.nonces = map[[16]byte]time.Time{}
	if d.notifyTimer != nil {
		d.notifyTimer.Stop()
		d.notifyTimer = nil
	}
	d.emitted = nil
	d.emittedMiss = false
	d.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if conn != nil {
		_ = conn.Close()
	}
}

// Snapshot returns the live entries, sorted by name. Expired entries are removed first.
func (d *DiscoverySession) Snapshot() []DiscoveredServer {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.snapshotLocked(d.opts.Now())
}

// TailscaleMissing reports whether the last peer lookup found no tailscale command.
func (d *DiscoverySession) TailscaleMissing() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.tsMissing
}

func (d *DiscoverySession) loop(ctx context.Context) {
	d.probe(ctx)
	t := time.NewTicker(d.opts.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			d.probe(ctx)
		}
	}
}

// probe sends one round of probes with a fresh nonce to every target.
func (d *DiscoverySession) probe(ctx context.Context) {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return
	}
	peers := d.peerList(ctx)
	targets := d.opts.Targets(peers)
	now := d.opts.Now()

	d.mu.Lock()
	conn := d.conn
	d.nonces[nonce] = now
	for k, sent := range d.nonces {
		if now.Sub(sent) > discoveryEntryTTL {
			delete(d.nonces, k)
		}
	}
	d.mu.Unlock()
	if conn == nil {
		return
	}
	probe := remoteserver.EncodeProbe(nonce)
	for _, target := range targets {
		_, _ = conn.WriteTo(probe, net.UDPAddrFromAddrPort(target))
	}
	d.mu.Lock()
	d.scheduleNotifyLocked()
	d.mu.Unlock()
}

// peerList returns the cached Tailscale peers and records whether the command is missing.
func (d *DiscoverySession) peerList(ctx context.Context) []netip.Addr {
	peers, err := d.tailscale.get(ctx)
	d.mu.Lock()
	d.tsMissing = errors.Is(err, ErrNoTailscale)
	d.mu.Unlock()
	if err != nil {
		return nil
	}
	return peers
}

// defaultTargets is the production probe destination list.
func (d *DiscoverySession) defaultTargets(peers []netip.Addr) []netip.AddrPort {
	if !d.broadcastOK {
		return ProbeTargets(nil, peers)
	}
	return ProbeTargets(localPrivatePrefixes(), peers)
}

// read takes replies off the socket until it closes. Read errors that are not a close are retried, because
// Windows reports ICMP port-unreachable as a read error on UDP sockets.
func (d *DiscoverySession) read(ctx context.Context, conn net.PacketConn) {
	buf := make([]byte, discoveryReadBuf)
	for {
		if ctx.Err() != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		n, addr, err := conn.ReadFrom(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			time.Sleep(10 * time.Millisecond)
			continue
		}
		udp, ok := addr.(*net.UDPAddr)
		if !ok {
			continue
		}
		d.handleReply(udp.IP, buf[:n])
	}
}

// validReplyHost accepts an empty host (wildcard) or a plain IP literal without a zone. Anything else, such as a
// name, a userinfo part or a bracketed address, makes the reply invalid.
func validReplyHost(host string) (string, bool) {
	if host == "" {
		return "", true
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || ip.Zone() != "" {
		return "", false
	}
	return ip.String(), true
}

// cleanDisplayName removes control and format characters (bidi overrides and isolates, zero-width marks),
// then caps the result at discoveryMaxName runes.
func cleanDisplayName(name string) string {
	out := make([]rune, 0, discoveryMaxName)
	for _, r := range name {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			continue
		}
		if len(out) == discoveryMaxName {
			break
		}
		out = append(out, r)
	}
	return strings.TrimSpace(string(out))
}

// handleReply checks one reply and records it. A reply is dropped unless it came from an allowed IP, parses,
// has a valid host and port, has a nonce sent within the last 15 s, and is not from this machine's own server.
// A reply for a listed server_id from another IP sets Conflict and leaves the entry as it is.
func (d *DiscoverySession) handleReply(src net.IP, raw []byte) {
	if !remoteserver.AllowedIP(src) {
		return
	}
	var rep remoteserver.DiscoveryReply
	if err := json.Unmarshal(raw, &rep); err != nil {
		return
	}
	if rep.V != 1 || rep.ServerID == "" || rep.Port < 1 || rep.Port > 65535 {
		return
	}
	host, ok := validReplyHost(rep.Host)
	if !ok {
		return
	}
	nonceBytes, err := hex.DecodeString(rep.Nonce)
	if err != nil || len(nonceBytes) != 16 {
		return
	}
	var nonce [16]byte
	copy(nonce[:], nonceBytes)
	if rep.ServerID == d.own {
		return
	}
	srcAddr, ok := netip.AddrFromSlice(src)
	if !ok {
		return
	}
	srcAddr = srcAddr.Unmap()

	now := d.opts.Now()
	probed := srcAddr.String()
	// A wildcard host means the reply's own address is the one that reached us.
	addressHost := host
	if addressHost == "" {
		addressHost = probed
	}
	address := net.JoinHostPort(addressHost, strconv.Itoa(rep.Port))
	reachable := host == "" || host == probed
	via := "lan"
	if tailscaleCGNAT.Contains(srcAddr) {
		via = "tailscale"
	}
	displayName := cleanDisplayName(rep.Name)
	if displayName == "" {
		displayName = address
	}
	entry := DiscoveredServer{
		ServerID:    rep.ServerID,
		Name:        displayName,
		Address:     address,
		Fingerprint: rep.Fingerprint,
		AppVersion:  rep.AppVersion,
		Via:         via,
		Approval:    rep.Approval,
		Reachable:   reachable,
		LastSeen:    now,
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	sent, known := d.nonces[nonce]
	if !known || now.Sub(sent) > discoveryEntryTTL {
		return
	}
	d.pruneLocked(now)
	prev, have := d.entries[rep.ServerID]
	first := d.sources[rep.ServerID]
	thisSighting := sighting{src: srcAddr, address: address, fp: rep.Fingerprint, wildcard: host == ""}
	// Bind addresses are always specific, so two specific replies are the same machine when their Address and
	// fingerprint match, whatever IP they came from. A wildcard reply cannot name its bind address, so from a
	// different IP it is treated as a conflict.
	var conflict bool
	if host == "" || first.wildcard {
		conflict = srcAddr != first.src
	} else {
		conflict = address != first.address || rep.Fingerprint != first.fp
	}
	switch {
	case !have:
		if len(d.entries) >= discoveryMaxEntries {
			return
		}
		d.entries[rep.ServerID] = entry
		d.sources[rep.ServerID] = thisSighting
	case conflict:
		// Another identity claims this server_id. Keep the first entry and its LastSeen, so a forged reply cannot
		// redirect Pair. Only the warning changes.
		prev.Conflict = true
		d.entries[rep.ServerID] = prev
	case srcAddr == first.src:
		// The original source again: refresh the entry from it.
		entry.Conflict = prev.Conflict
		d.entries[rep.ServerID] = entry
	default:
		// The same machine reached from another IP. The first sighting keeps Address and Via. This one only
		// refreshes LastSeen and can add Reachable when it came from the bind host itself.
		prev.LastSeen = now
		prev.Reachable = prev.Reachable || reachable
		d.entries[rep.ServerID] = prev
	}
	d.scheduleNotifyLocked()
}

// pruneLocked drops entries whose last reply is older than the TTL. Caller holds mu.
func (d *DiscoverySession) pruneLocked(now time.Time) {
	for id, e := range d.entries {
		if now.Sub(e.LastSeen) > discoveryEntryTTL {
			delete(d.entries, id)
			delete(d.sources, id)
		}
	}
}

// snapshotLocked drops expired entries and returns the rest. Caller holds mu.
func (d *DiscoverySession) snapshotLocked(now time.Time) []DiscoveredServer {
	d.pruneLocked(now)
	out := make([]DiscoveredServer, 0, len(d.entries))
	for id, e := range d.entries {
		if d.opts.IsPaired != nil {
			e.Paired = d.opts.IsPaired(id)
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ServerID < out[j].ServerID
	})
	return out
}

// scheduleNotifyLocked arms one debounced notify. Calls while it is pending do nothing. Caller holds mu.
func (d *DiscoverySession) scheduleNotifyLocked() {
	if d.notifyTimer != nil || d.opts.OnChange == nil {
		return
	}
	d.notifyTimer = time.AfterFunc(discoveryNotifyDebounce, func() {
		d.mu.Lock()
		d.notifyTimer = nil
		d.mu.Unlock()
		d.notify()
	})
}

// notify calls OnChange when the list or the Tailscale state changed since the last call. LastSeen alone does
// not count as a change.
func (d *DiscoverySession) notify() {
	if d.opts.OnChange == nil {
		return
	}
	d.notifyMu.Lock()
	defer d.notifyMu.Unlock()
	d.mu.Lock()
	list := d.snapshotLocked(d.opts.Now())
	changed := !sameServers(list, d.emitted) || d.tsMissing != d.emittedMiss
	if !changed {
		d.mu.Unlock()
		return
	}
	d.emitted = list
	d.emittedMiss = d.tsMissing
	d.mu.Unlock()
	d.opts.OnChange(list)
}

// sameServers compares two lists, ignoring LastSeen.
func sameServers(a, b []DiscoveredServer) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		x.LastSeen, y.LastSeen = time.Time{}, time.Time{}
		if x != y {
			return false
		}
	}
	return true
}

// ProbeTargets returns the probe destinations on port 7421: the directed broadcast of each private IPv4 subnet
// in local, and each peer. Public, Tailscale-range, IPv6 and host (/32) prefixes are skipped as broadcast
// sources. Duplicates are removed.
func ProbeTargets(local []netip.Prefix, peers []netip.Addr) []netip.AddrPort {
	out := make([]netip.AddrPort, 0, len(local)+len(peers))
	seen := make(map[netip.AddrPort]bool)
	add := func(a netip.Addr) {
		ap := netip.AddrPortFrom(a, remoteserver.DiscoveryPort)
		if !seen[ap] {
			seen[ap] = true
			out = append(out, ap)
		}
	}
	for _, p := range local {
		if !p.IsValid() {
			continue
		}
		a := p.Addr()
		if !a.Is4() || !a.IsPrivate() || p.Bits() < 0 || p.Bits() >= 32 {
			continue
		}
		add(directedBroadcast(p))
	}
	for _, peer := range peers {
		if peer.IsValid() {
			add(peer)
		}
	}
	return out
}

// directedBroadcast returns the all-hosts address of an IPv4 prefix.
func directedBroadcast(p netip.Prefix) netip.Addr {
	b := p.Masked().Addr().As4()
	for i := 0; i < 32-p.Bits(); i++ {
		b[3-i/8] |= 1 << (i % 8)
	}
	return netip.AddrFrom4(b)
}

// localPrivatePrefixes returns the IPv4 addresses of every up interface, with their prefix lengths.
func localPrivatePrefixes() []netip.Prefix {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []netip.Prefix
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipn.IP.To4()
			if ip4 == nil {
				continue
			}
			ones, bits := ipn.Mask.Size()
			if bits == 128 {
				ones -= 96
			}
			if bits == 0 || ones < 0 {
				continue
			}
			out = append(out, netip.PrefixFrom(netip.AddrFrom4([4]byte(ip4)), ones))
		}
	}
	return out
}
