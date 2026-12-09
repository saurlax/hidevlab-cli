package config

import (
	"errors"

	"github.com/zalando/go-keyring"
)

const Cookie = "session-cookie"
const CSRF = "csrf-token"
const service = "hidevlab-cli"

type Store interface {
	Get(key string) (string, error)
	Set(key, value string) error
}

type SystemStore struct{}

func (SystemStore) Get(key string) (string, error) {
	v, err := keyring.Get(service, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return v, err
}

func (SystemStore) Set(key, value string) error {
	if value != "" {
		return keyring.Set(service, key, value)
	}
	err := keyring.Delete(service, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
