package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/goccy/go-yaml"
	"github.com/mihavo/gct/internal/redact"
)

const hiddenWord = "(not shown, because it can hold a password)"

var (
	faultyWord      = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|alias name .+$`)
	faultyCharacter = regexp.MustCompile(`((?:tag|escape) character )('.+')$|('.') is a reserved character`)
	cutOffPassword  = regexp.MustCompile(`^//[^/:\s\[][^/:\s]*:(\s*(?:[^\d\s]|\d+[^\d\s/?#"',}\]]).*)`)
)

type parseError struct {
	path   string
	reason string
	err    error
}

func (e *parseError) Error() string {
	return fmt.Sprintf("parsing %s: %s", e.path, e.reason)
}

func (e *parseError) Unwrap() error {
	return e.err
}

func reason(err error, source string) string {
	text := err.Error()
	if _, ok := errors.AsType[yaml.Error](err); ok {
		text = yaml.FormatError(err, false, false)
	} else if _, value, ok := strings.Cut(text, "duration "); ok {
		if strings.ContainsAny(value, " \\") {
			return "invalid duration: the value has more than one word and may include the lines after it"
		}
		if canHoldPassword(strings.Trim(value, `"`), source) {
			return "invalid duration " + hiddenWord
		}
		return text
	}
	if match := faultyCharacter.FindStringSubmatch(text); match != nil {
		quoted := match[2] + match[3]
		if character, err := strconv.Unquote(quoted); err != nil || isInPassword(character, source) {
			return strings.Replace(text, quoted, hiddenWord, 1)
		}
		return text
	}
	return faultyWord.ReplaceAllStringFunc(text, func(match string) string {
		prefix, word := "", match
		if name, ok := strings.CutPrefix(match, "alias name "); ok {
			prefix, word = "alias name ", name
		} else if unquoted, err := strconv.Unquote(match); err == nil {
			word = unquoted
		}
		if canHoldPassword(word, source) {
			return prefix + hiddenWord
		}
		return match
	})
}

func isInPassword(character, source string) bool {
	for line := range strings.Lines(source) {
		if start, end, ok := passwordSpan(line); ok && strings.Contains(line[start:end], character) {
			return true
		}
	}
	return false
}

func canHoldPassword(word, source string) bool {
	if word == "" {
		return false
	}
	if looksLikePassword(word) {
		return true
	}
	hasPassword := false
	for line := range strings.Lines(source) {
		start, end, ok := passwordSpan(line)
		hasPassword = hasPassword || ok
		for from := 0; ; {
			i := strings.Index(line[from:], word)
			if i < 0 {
				break
			}
			i += from
			if standsAlone(line, i, i+len(word)) && (!ok || i >= end || i+len(word) <= start) {
				return false
			}
			from = i + 1
		}
	}
	return hasPassword
}

func looksLikePassword(word string) bool {
	if strings.Contains(word, "@") && redact.URL(word) != word {
		return true
	}
	for _, field := range strings.Fields(word) {
		if i := strings.Index(field, "http"); i >= 0 {
			field = field[i:]
		}
		field = strings.TrimLeft(field, `"'{`)
		field = strings.TrimRight(field, `"'},`)
		if redact.URL(field) != field {
			return true
		}
	}
	return false
}

func passwordSpan(line string) (int, int, bool) {
	from := max(strings.Index(line, "//"), 0)
	end := strings.LastIndex(line, "@")
	if end < 0 {
		if part := cutOffPassword.FindStringSubmatchIndex(line[from:]); part != nil {
			return from + part[2], from + part[3], true
		}
		return 0, 0, false
	}
	if from >= end {
		from = 0
	}
	colon := strings.Index(line[from:end], ":")
	if colon < 0 && from > 0 {
		return 0, 0, false
	}
	start := from + colon + 1
	return start, end, strings.TrimSpace(line[start:end]) != ""
}

func standsAlone(line string, start, end int) bool {
	before, _ := utf8.DecodeLastRuneInString(line[:start])
	first, _ := utf8.DecodeRuneInString(line[start:])
	last, _ := utf8.DecodeLastRuneInString(line[:end])
	after, _ := utf8.DecodeRuneInString(line[end:])
	return !(isWordRune(before) && isWordRune(first)) && !(isWordRune(last) && isWordRune(after))
}

func isWordRune(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

func LoadYAML[T any](path string) (*T, error) {
	data, err := os.ReadFile(path)

	if err != nil {
		return nil, err
	}
	var config T

	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, &parseError{path: path, reason: reason(err, string(data)), err: err}
	}
	return &config, nil
}

func (c GateConfig) WithoutPasswords() GateConfig {
	c.IssuerURL = redact.URL(c.IssuerURL)
	c.CheckerURL = redact.URL(c.CheckerURL)
	c.Routes = slices.Clone(c.Routes)
	for i := range c.Routes {
		c.Routes[i].Prefix = redact.URL(c.Routes[i].Prefix)
		c.Routes[i].Location = redact.URL(c.Routes[i].Location)
	}
	return c
}

func (c GateConfig) LogValue() slog.Value {
	type plainConfig GateConfig
	shown := plainConfig(c.WithoutPasswords())
	return slog.AnyValue(&shown)
}

func (c CheckerConfig) WithoutPasswords() CheckerConfig {
	c.Targets = slices.Clone(c.Targets)
	for i := range c.Targets {
		c.Targets[i].URL = redact.URL(c.Targets[i].URL)
	}
	return c
}

func (c CheckerConfig) LogValue() slog.Value {
	type plainConfig CheckerConfig
	shown := plainConfig(c.WithoutPasswords())
	return slog.AnyValue(&shown)
}
