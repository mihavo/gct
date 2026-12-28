package config

import (
	"fmt"
	"os"

	"github.com/goccy/go-yaml"
)

type parseError struct {
	path string
	err  error
}

func (e *parseError) Error() string {
	return fmt.Sprintf("parsing %s: %s", e.path, yaml.FormatError(e.err, false, false))
}

func (e *parseError) Unwrap() error {
	return e.err
}

func LoadYAML[T any](path string) (*T, error) {
	data, err := os.ReadFile(path)

	if err != nil {
		return nil, err
	}
	var config T

	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, &parseError{path: path, err: err}
	}
	return &config, nil
}
