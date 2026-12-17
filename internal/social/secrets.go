// Package social posts finished videos to YouTube (Data API v3) and Facebook Pages (Reels API)
// with the channel owner's own accounts. It uses only the standard library.
package social

import (
	"errors"
	"os/exec"
	"strings"
	"sync"
)

// Secrets keeps tokens out of the database.
type Secrets interface {
	Get(key string) (string, error) // "" with nil error when absent
	Set(key, value string) error
	Delete(key string) error
}

// Keychain stores secrets as generic passwords in the macOS login keychain.
type Keychain struct {
	Service string // e.g. "clip-publisher"
}

const securityBin = "/usr/bin/security"

// Get reads a secret; a missing item is "".
func (k Keychain) Get(key string) (string, error) {
	out, err := exec.Command(securityBin, "find-generic-password", "-s", k.Service, "-a", key, "-w").Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 44 { // errSecItemNotFound
			return "", nil
		}
		return "", errors.New("Không đọc được Keychain: " + err.Error())
	}
	return strings.TrimRight(string(out), "\n"), nil
}

// Set adds or replaces a secret.
func (k Keychain) Set(key, value string) error {
	out, err := exec.Command(securityBin, "add-generic-password", "-U", "-s", k.Service, "-a", key, "-w", value).CombinedOutput()
	if err != nil {
		return errors.New("Không lưu được vào Keychain: " + strings.TrimSpace(string(out)))
	}
	return nil
}

// Delete removes a secret; a missing item is fine.
func (k Keychain) Delete(key string) error {
	err := exec.Command(securityBin, "delete-generic-password", "-s", k.Service, "-a", key).Run()
	var ee *exec.ExitError
	if err != nil && !(errors.As(err, &ee) && ee.ExitCode() == 44) {
		return errors.New("Không xoá được khỏi Keychain: " + err.Error())
	}
	return nil
}

// MemSecrets is an in-memory Secrets for tests.
type MemSecrets struct {
	mu sync.Mutex
	m  map[string]string
}

func (m *MemSecrets) Get(key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.m[key], nil
}

func (m *MemSecrets) Set(key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.m == nil {
		m.m = map[string]string{}
	}
	m.m[key] = value
	return nil
}

func (m *MemSecrets) Delete(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.m, key)
	return nil
}

// Cached remembers what a Secrets returned, so repeated reads do not run `security` again.
func Cached(s Secrets) Secrets { return &cached{inner: s, m: map[string]string{}} }

type cached struct {
	mu    sync.Mutex
	inner Secrets
	m     map[string]string
}

func (c *cached) Get(key string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v, ok := c.m[key]; ok {
		return v, nil
	}
	v, err := c.inner.Get(key)
	if err == nil {
		c.m[key] = v
	}
	return v, err
}

func (c *cached) Set(key, value string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, key)
	if err := c.inner.Set(key, value); err != nil {
		return err
	}
	c.m[key] = value
	return nil
}

func (c *cached) Delete(key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, key)
	if err := c.inner.Delete(key); err != nil {
		return err
	}
	c.m[key] = ""
	return nil
}
