package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/goccy/go-yaml"
)

type parseError struct {
	path string
	err  error
}

func (e *parseError) Error() string {
	return fmt.Sprintf("parsing %s: %s", e.path, reason(e.err))
}

func (e *parseError) Unwrap() error {
	return e.err
}

func reason(err error) string {
	if _, ok := errors.AsType[yaml.Error](err); ok {
		return yaml.FormatError(err, false, false)
	}
	text := err.Error()
	if _, value, _ := strings.Cut(text, "duration "); strings.ContainsAny(value, " \\") {
		return "invalid duration: the value has more than one word and may include the lines after it"
	}
	return text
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
