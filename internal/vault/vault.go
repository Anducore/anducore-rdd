package vault

import (
	"fmt"

	"github.com/zalando/go-keyring"
)

// service is the namespace used inside each OS secret store.
const service = "Anducore.RDD"

// Set stores a secret under key in the OS native secret store.
func Set(key, secret string) error {
	if err := keyring.Set(service, key, secret); err != nil {
		return fmt.Errorf("vault set %q: %w", key, err)
	}
	return nil
}

// Get retrieves a secret. Returns keyring.ErrNotFound if absent.
func Get(key string) (string, error) {
	s, err := keyring.Get(service, key)
	if err != nil {
		return "", fmt.Errorf("vault get %q: %w", key, err)
	}
	return s, nil
}

// Delete removes a secret. Missing keys are not an error.
func Delete(key string) error {
	if err := keyring.Delete(service, key); err != nil && err != keyring.ErrNotFound {
		return fmt.Errorf("vault delete %q: %w", key, err)
	}
	return nil
}
