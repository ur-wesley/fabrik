package remoteserver

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

var (
	// ErrUnknownDevice is returned by Revoke when no device has the given ID.
	ErrUnknownDevice = errors.New("unknown device")
	// ErrPairInvalid is returned for a wrong, expired or already-used pair
	// code, and for malformed device IDs or names.
	ErrPairInvalid = errors.New("invalid pairing request")
	// ErrPairRateLimited is returned while an IP is locked out after too many
	// failed pair attempts.
	ErrPairRateLimited = errors.New("too many failed pairing attempts")
)

const (
	devicesFileName    = "devices.json"
	deviceTokenPrefix  = "fbt_"
	maxDeviceIDLen     = 64
	maxDeviceNameLen   = 64
	touchWriteInterval = 60 * time.Second
	deviceLockTimeout  = 2 * time.Second
)

// Device is a paired client. TokenHash is the lowercase hex SHA-256 of the
// device token; the plaintext token is never stored.
type Device struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	TokenHash  string    `json:"token_hash"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	LastIP     string    `json:"last_ip"`
	// Permissions is nil for devices written before permissions existed; they are full access.
	Permissions *Permissions `json:"permissions,omitempty"`
}

// EffectivePermissions returns the device's permissions, treating a missing
// value (a v1 devices.json entry) as the full preset.
func (d Device) EffectivePermissions() Permissions {
	src := d.Permissions
	if src == nil {
		full, _ := PresetPermissions("full")
		src = &full
	}
	out := *src
	out.Caps = slices.Clone(src.Caps)
	out.Projects = slices.Clone(src.Projects)
	return out
}

// PublicDevice is the view of a Device that is safe to return to API callers
// and CLI output. It carries no token material.
type PublicDevice struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	CreatedAt   time.Time   `json:"created_at"`
	LastSeenAt  time.Time   `json:"last_seen_at"`
	LastIP      string      `json:"last_ip"`
	Permissions Permissions `json:"permissions"`
}

type devicesFile struct {
	Devices []Device `json:"devices"`
}

// DeviceStore holds paired devices in dir/devices.json. It is safe for
// concurrent use. Other processes sharing the directory are picked up by
// reloading the file whenever its mtime or size changed.
type DeviceStore struct {
	mu      sync.Mutex
	path    string
	devices []Device
	stamp   fileStamp
	// checkedAt is when the throttled read path last confirmed the file's stamp. Lookup reuses that
	// result for freshnessInterval. checked is false after a failed read, so a failure is never reused.
	checkedAt time.Time
	checked   bool
	// now and statFile are the clock and the file stat. Tests replace them. Nil means the real ones.
	now      func() time.Time
	statFile func(path string) (fileStamp, error)
}

// freshnessInterval bounds how often Lookup stats devices.json. In-process changes never wait for it.
const freshnessInterval = time.Second

func (s *DeviceStore) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *DeviceStore) stampOf() (fileStamp, error) {
	if s.statFile != nil {
		return s.statFile(s.path)
	}
	return statStamp(s.path)
}

// fileStamp identifies a version of a file on disk for change detection.
type fileStamp struct {
	exists  bool
	modTime time.Time
	size    int64
}

func statStamp(path string) (fileStamp, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return fileStamp{}, nil
	}
	if err != nil {
		return fileStamp{}, fmt.Errorf("stat %s: %w", filepath.Base(path), err)
	}
	return fileStamp{exists: true, modTime: info.ModTime(), size: info.Size()}, nil
}

// OpenDeviceStore opens (creating the directory if needed) the device store in dir.
func OpenDeviceStore(dir string) (*DeviceStore, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create server dir: %w", err)
	}
	s := &DeviceStore{path: filepath.Join(dir, devicesFileName)}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.reloadLocked(true); err != nil {
		return nil, err
	}
	return s, nil
}

// reloadLocked re-reads the file when it changed on disk since the last read.
// If force is set it always re-reads. The stamp and in-memory state change only
// after a successful read and parse. On failure the state is cleared and the
// stamp is zeroed, so the next call retries and mutating calls refuse to save
// over a file that could not be parsed. Caller must hold s.mu.
func (s *DeviceStore) reloadLocked(force bool) error {
	stamp, err := s.stampOf()
	if err != nil {
		return err
	}
	if !force && stamp == s.stamp {
		return nil
	}
	devs, err := readDevicesFile(s.path, stamp.exists)
	if err != nil {
		s.devices = nil
		s.stamp = fileStamp{}
		return err
	}
	s.devices = devs
	s.stamp = stamp
	return nil
}

// refreshLocked is reloadLocked for the read paths. When throttled, a check that succeeded less than
// freshnessInterval ago is reused, so a burst of lookups costs one stat. A failed check is never reused.
// Caller must hold s.mu.
func (s *DeviceStore) refreshLocked(throttled bool) error {
	now := s.clock()
	if throttled && s.checked && now.Sub(s.checkedAt) < freshnessInterval {
		return nil
	}
	if err := s.reloadLocked(false); err != nil {
		s.checked = false
		return err
	}
	s.checked = true
	s.checkedAt = now
	return nil
}

func readDevicesFile(path string, exists bool) ([]Device, error) {
	if !exists {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read devices.json: %w", err)
	}
	var file devicesFile
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &file); err != nil {
			return nil, fmt.Errorf("parse devices.json: %w", err)
		}
	}
	return file.Devices, nil
}

// lockDevices takes the cross-process lock guarding devices.json. Every
// load-modify-save (add, Revoke, Touch) runs under it, after a forced reload,
// so a CLI revoke cannot be undone by a server write from stale state. Caller
// must hold s.mu and call the returned release function.
func (s *DeviceStore) lockDevices() (func(), error) {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return nil, fmt.Errorf("create server dir: %w", err)
	}
	return acquireFileLock(s.path+".lock", deviceLockTimeout)
}

// saveLocked writes the device list atomically and records the new file stamp.
// Caller must hold s.mu.
func (s *DeviceStore) saveLocked() error {
	raw, err := json.MarshalIndent(devicesFile{Devices: s.devices}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode devices.json: %w", err)
	}
	if err := writeFileAtomic(s.path, raw, 0o600); err != nil {
		return err
	}
	stamp, err := statStamp(s.path)
	if err != nil {
		return err
	}
	s.stamp = stamp
	return nil
}

// List returns the paired devices without token material.
func (s *DeviceStore) List() []PublicDevice {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.reloadLocked(false); err != nil {
		return nil
	}
	out := make([]PublicDevice, 0, len(s.devices))
	for _, d := range s.devices {
		out = append(out, publicDeviceView(d))
	}
	return out
}

// Verify reports the device that owns token. Tokens without the fbt_ prefix
// are rejected before any hashing. A read error is treated as not verified.
func (s *DeviceStore) Verify(token string) (Device, bool) {
	dev, ok, err := s.Lookup(token)
	if err != nil {
		return Device{}, false
	}
	return dev, ok
}

// Lookup is Verify with the reload error reported. found is false with a nil
// error when the token belongs to no device. A non-nil error means devices.json
// could not be read, so the device's state is unknown. The file's freshness is
// checked at most once per freshnessInterval; changes this process makes apply at once.
func (s *DeviceStore) Lookup(token string) (dev Device, found bool, err error) {
	return s.lookup(token, true)
}

// LookupFresh is Lookup without the freshness throttle. The revocation watcher uses it so that an
// external revocation is seen on the watcher's own schedule.
func (s *DeviceStore) LookupFresh(token string) (dev Device, found bool, err error) {
	return s.lookup(token, false)
}

func (s *DeviceStore) lookup(token string, throttled bool) (dev Device, found bool, err error) {
	if !strings.HasPrefix(token, deviceTokenPrefix) {
		return Device{}, false, nil
	}
	sum := sha256.Sum256([]byte(token))
	want := []byte(hex.EncodeToString(sum[:]))

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshLocked(throttled); err != nil {
		return Device{}, false, err
	}
	for _, d := range s.devices {
		if subtle.ConstantTimeCompare([]byte(d.TokenHash), want) == 1 {
			dev = d
			found = true
		}
	}
	return dev, found, nil
}

// Touch records that the device was seen at time at from ip. Unknown IDs are
// ignored.
func (s *DeviceStore) Touch(id, ip string, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	release, err := s.lockDevices()
	if err != nil {
		return
	}
	defer release()
	if err := s.reloadLocked(true); err != nil {
		return
	}
	for i := range s.devices {
		d := &s.devices[i]
		if d.ID != id {
			continue
		}
		// Write only on an IP change or after 60s, so other instances do not
		// reload on every request.
		if d.LastIP == ip && at.Sub(d.LastSeenAt) <= touchWriteInterval {
			return
		}
		d.LastSeenAt = at
		d.LastIP = ip
		_ = s.saveLocked()
		return
	}
}

// publicDeviceView returns the token-free view of d with effective permissions.
func publicDeviceView(d Device) PublicDevice {
	return PublicDevice{
		ID:          d.ID,
		Name:        d.Name,
		CreatedAt:   d.CreatedAt,
		LastSeenAt:  d.LastSeenAt,
		LastIP:      d.LastIP,
		Permissions: d.EffectivePermissions(),
	}
}

// SetPermissions normalizes p and stores it on the device with the given ID. It
// uses the same locked reload and atomic write as Revoke. ErrUnknownDevice is
// returned when no device has the ID.
func (s *DeviceStore) SetPermissions(id string, p Permissions) (PublicDevice, error) {
	norm, err := p.Normalize()
	if err != nil {
		return PublicDevice{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	release, err := s.lockDevices()
	if err != nil {
		return PublicDevice{}, err
	}
	defer release()
	if err := s.reloadLocked(true); err != nil {
		return PublicDevice{}, err
	}
	for i := range s.devices {
		if s.devices[i].ID == id {
			s.devices[i].Permissions = &norm
			if err := s.saveLocked(); err != nil {
				return PublicDevice{}, err
			}
			return publicDeviceView(s.devices[i]), nil
		}
	}
	return PublicDevice{}, ErrUnknownDevice
}

// Revoke removes the device with the given ID. Its token stops verifying for
// every DeviceStore that shares the directory after their next read.
func (s *DeviceStore) Revoke(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	release, err := s.lockDevices()
	if err != nil {
		return err
	}
	defer release()
	if err := s.reloadLocked(true); err != nil {
		return err
	}
	for i := range s.devices {
		if s.devices[i].ID == id {
			s.devices = append(s.devices[:i], s.devices[i+1:]...)
			return s.saveLocked()
		}
	}
	return ErrUnknownDevice
}

// add creates a device with the work preset. See addWith.
func (s *DeviceStore) add(name, deviceID string) (string, Device, error) {
	return s.addWith(name, deviceID, defaultPairPermissions())
}

// addWith creates a device with a fresh token and the given permissions. An
// existing device with the same ID is replaced, so its old token stops working.
// It returns the plaintext token, which is never stored.
func (s *DeviceStore) addWith(name, deviceID string, perms Permissions) (string, Device, error) {
	cleanName, err := normalizeDeviceName(name)
	if err != nil {
		return "", Device{}, err
	}
	if err := validateDeviceID(deviceID); err != nil {
		return "", Device{}, err
	}
	norm, err := perms.Normalize()
	if err != nil {
		return "", Device{}, err
	}
	token, err := newDeviceToken()
	if err != nil {
		return "", Device{}, err
	}
	now := time.Now().UTC()
	dev := Device{
		ID:          deviceID,
		Name:        cleanName,
		TokenHash:   sha256Hex(token),
		CreatedAt:   now,
		LastSeenAt:  now,
		Permissions: &norm,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	release, err := s.lockDevices()
	if err != nil {
		return "", Device{}, err
	}
	defer release()
	// A failed reload returns here, before any save, so an unparseable
	// devices.json is never overwritten.
	if err := s.reloadLocked(true); err != nil {
		return "", Device{}, err
	}
	kept := s.devices[:0]
	for _, d := range s.devices {
		if d.ID != deviceID {
			kept = append(kept, d)
		}
	}
	s.devices = append(kept, dev)
	if err := s.saveLocked(); err != nil {
		return "", Device{}, err
	}
	return token, dev, nil
}

func newDeviceToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate device token: %w", err)
	}
	return deviceTokenPrefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// validateDeviceID accepts 1 to 64 characters from [A-Za-z0-9-].
func validateDeviceID(id string) error {
	if id == "" || len(id) > maxDeviceIDLen {
		return ErrPairInvalid
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-':
		default:
			return ErrPairInvalid
		}
	}
	return nil
}

// normalizeDeviceName strips control characters, trims spaces and requires
// 1 to 64 characters.
func normalizeDeviceName(name string) (string, error) {
	stripped := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	trimmed := strings.TrimSpace(stripped)
	n := utf8.RuneCountInString(trimmed)
	if n < 1 || n > maxDeviceNameLen {
		return "", ErrPairInvalid
	}
	return trimmed, nil
}
