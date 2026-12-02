package remoteclient

import (
	"errors"
	"sync"

	"github.com/zalando/go-keyring"
)

// keychainService is the OS keychain service name for device tokens. The
// account is the environment ID.
const keychainService = "io.w4y.fabrik.remote"

// ErrTokenNotFound is returned by Get when no token is stored for an environment.
var ErrTokenNotFound = errors.New("device token not found")

// TokenStore holds one device token per environment. Tokens never go in
// environments.json.
type TokenStore interface {
	Get(envID string) (string, error)
	Set(envID, token string) error
	Delete(envID string) error
}

type keychainStore struct{}

// NewKeychainTokenStore stores tokens in the OS keychain (Credential Manager,
// Keychain, or the Secret Service on Linux).
func NewKeychainTokenStore() TokenStore {
	return keychainStore{}
}

func (keychainStore) Get(envID string) (string, error) {
	tok, err := keyring.Get(keychainService, envID)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrTokenNotFound
	}
	return tok, err
}

func (keychainStore) Set(envID, token string) error {
	return keyring.Set(keychainService, envID, token)
}

// Delete removes the token. A missing token is not an error.
func (keychainStore) Delete(envID string) error {
	err := keyring.Delete(keychainService, envID)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// memoryTokenStore keeps tokens in process memory. Tests use it.
type memoryTokenStore struct {
	mu     sync.Mutex
	tokens map[string]string
}

// NewMemoryTokenStore returns an in-memory TokenStore.
func NewMemoryTokenStore() TokenStore {
	return &memoryTokenStore{tokens: make(map[string]string)}
}

func (m *memoryTokenStore) Get(envID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tok, ok := m.tokens[envID]
	if !ok {
		return "", ErrTokenNotFound
	}
	return tok, nil
}

func (m *memoryTokenStore) Set(envID, token string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tokens[envID] = token
	return nil
}

func (m *memoryTokenStore) Delete(envID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.tokens, envID)
	return nil
}
