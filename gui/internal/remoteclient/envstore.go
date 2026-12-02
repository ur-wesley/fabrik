package remoteclient

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// LocalEnvID is the reserved environment ID for the local engine. It is never
// stored in the environment list.
const LocalEnvID = "local"

// ErrEnvNotFound is returned when an environment ID is not in the store.
var ErrEnvNotFound = errors.New("remote environment not found")

// ErrUnknownActive is returned by SetActive for an ID that is neither the
// local engine nor a stored environment.
var ErrUnknownActive = errors.New("active environment is neither local nor stored")

// Environment is a paired remote server. It never holds the device token; that
// lives in the OS keychain under the environment ID.
type Environment struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	URL         string    `json:"url"`
	Fingerprint string    `json:"fingerprint"`
	DeviceID    string    `json:"device_id"`
	ServerID    string    `json:"server_id"`
	AddedAt     time.Time `json:"added_at"`
}

// envFile is the on-disk layout of environments.json.
type envFile struct {
	Active       string        `json:"active"`
	Environments []Environment `json:"environments"`
}

// EnvStore persists the environment list and the active environment.
type EnvStore struct {
	mu   sync.Mutex
	path string
	data envFile
}

// OpenEnvStore loads the store at path. A missing file is an empty store.
func OpenEnvStore(path string) (*EnvStore, error) {
	s := &EnvStore{path: path}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read environments: %w", err)
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, fmt.Errorf("parse environments: %w", err)
	}
	return s, nil
}

// List returns a copy of every stored environment.
func (s *EnvStore) List() []Environment {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Environment, len(s.data.Environments))
	copy(out, s.data.Environments)
	return out
}

// Get returns the environment with id.
func (s *EnvStore) Get(id string) (Environment, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.data.Environments {
		if e.ID == id {
			return e, true
		}
	}
	return Environment{}, false
}

// Put adds or replaces the environment with env.ID. The caller assigns the ID.
func (s *EnvStore) Put(env Environment) error {
	if env.ID == "" {
		return errors.New("environment id is required")
	}
	if env.ID == LocalEnvID {
		return fmt.Errorf("environment id %q is reserved", LocalEnvID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make([]Environment, 0, len(s.data.Environments)+1)
	replaced := false
	for _, e := range s.data.Environments {
		if e.ID == env.ID {
			next = append(next, env)
			replaced = true
		} else {
			next = append(next, e)
		}
	}
	if !replaced {
		next = append(next, env)
	}
	return s.saveLocked(envFile{Active: s.data.Active, Environments: next})
}

// Delete removes the environment with id. Deleting the active environment
// makes the local engine active again.
func (s *EnvStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make([]Environment, 0, len(s.data.Environments))
	found := false
	for _, e := range s.data.Environments {
		if e.ID == id {
			found = true
			continue
		}
		next = append(next, e)
	}
	if !found {
		return ErrEnvNotFound
	}
	active := s.data.Active
	if active == id {
		active = ""
	}
	return s.saveLocked(envFile{Active: active, Environments: next})
}

// Active returns the active environment ID. "" and LocalEnvID both mean local.
func (s *EnvStore) Active() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.Active == "" {
		return LocalEnvID
	}
	return s.data.Active
}

// SetActive makes id the active environment. LocalEnvID or a stored ID are
// accepted; anything else returns ErrUnknownActive.
func (s *EnvStore) SetActive(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id != LocalEnvID {
		known := false
		for _, e := range s.data.Environments {
			if e.ID == id {
				known = true
				break
			}
		}
		if !known {
			return ErrUnknownActive
		}
	}
	stored := id
	if id == LocalEnvID {
		stored = ""
	}
	return s.saveLocked(envFile{Active: stored, Environments: s.data.Environments})
}

// saveLocked writes next to disk and only then replaces the in-memory state.
func (s *EnvStore) saveLocked(next envFile) error {
	if next.Environments == nil {
		next.Environments = []Environment{}
	}
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return fmt.Errorf("encode environments: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("create environments dir: %w", err)
	}
	if err := writeFileAtomic(s.path, raw, 0o600); err != nil {
		return err
	}
	s.data = next
	return nil
}
