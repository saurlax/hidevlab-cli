package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type File string

func (f File) load() (map[string]string, error) {
	values := map[string]string{}
	data, err := os.ReadFile(string(f))
	if errors.Is(err, os.ErrNotExist) {
		return values, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(data, &values) != nil || values == nil {
		return nil, fmt.Errorf("invalid credential file")
	}
	return values, nil
}

func (f File) Get(key string) (string, error) { v, err := f.load(); return v[key], err }

func (f File) Set(key, value string) error {
	dir := filepath.Dir(string(f))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// Serialize read-modify-write across CLI processes so token rotation preserves the cookie.
	lock := string(f) + ".lock"
	guard, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("lock credential file: %w", err)
	}
	defer os.Remove(lock)
	guard.Close()
	v, err := f.load()
	if err != nil {
		return err
	}
	if value == "" {
		delete(v, key)
	} else {
		v[key] = value
	}
	tmp, err := os.CreateTemp(dir, ".hidevlab-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := json.NewEncoder(tmp).Encode(v); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), string(f))
}
