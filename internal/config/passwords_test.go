package config

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

const wordNotShown = "(not shown, because it can hold a password)"

func passwordPart(text string, passwords ...string) string {
	const size = 3
	for _, password := range passwords {
		for i := 0; i+size <= len(password); i++ {
			part := password[i : i+size]
			quoted := strconv.Quote(part)
			if strings.Contains(text, part) || strings.Contains(text, quoted[1:len(quoted)-1]) {
				return part
			}
		}
	}
	return ""
}

func loadSource[T any](t *testing.T, source string) (*T, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.yml")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}
	config, err := LoadYAML[T](path)
	if err == nil {
		return config, ""
	}
	text, ok := strings.CutPrefix(err.Error(), "parsing "+path+": ")
	if !ok {
		t.Fatalf("error %q doesn't name the file %s first", err, path)
	}
	return nil, text
}

type programLoader struct {
	name string
	load func(t *testing.T, source string) string
}

func programLoaders() []programLoader {
	return []programLoader{
		{"gate", func(t *testing.T, source string) string { _, text := loadSource[GateConfig](t, source); return text }},
		{"checker", func(t *testing.T, source string) string { _, text := loadSource[CheckerConfig](t, source); return text }},
		{"issuer", func(t *testing.T, source string) string { _, text := loadSource[IssuerConfig](t, source); return text }},
		{"tailer", func(t *testing.T, source string) string { _, text := loadSource[TailerConfig](t, source); return text }},
	}
}

func unmarshalOrPanicText(source string, config any) (err error, panicText string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			panicText = fmt.Sprint(recovered)
		}
	}()
	return yaml.Unmarshal([]byte(source), config), ""
}

func TestStrayCharactersNeverShowAPassword(t *testing.T) {
	passwords := []string{"QXZWJ", "VK/YB", "GHPDM"}
	const gateSource = `issuer_url: "http://iss:QXZWJ@localhost:8090"
checker_url: http://chk:VK/YB@localhost:8082
health_poll_interval: 2s
routes:
  - {name: orders, prefix: /o, location: 'http://ord:GHPDM@localhost:8081'}
`
	const checkerSource = `interval: 5s
workers: 2
targets:
  - name: orders
    url: "http://ord:QXZWJ@localhost:8081"
  - name: users
    url: http://usr:VK/YB@localhost:8082
  - {name: keys, url: 'http://key:GHPDM@localhost:8083', expected_status: 200}
`
	characters := strings.Split("|>*&!%@`\"'{}[],#:-?\\\t\n= 5aß", "")

	tests := []struct {
		name, source string
		texts        func(source string) (failed bool, texts string)
	}{
		{"gate", gateSource, func(source string) (bool, string) {
			var config GateConfig
			err, panicText := unmarshalOrPanicText(source, &config)
			if panicText != "" {
				return true, panicText
			}
			if err != nil {
				return true, reason(err, source)
			}
			return false, fmt.Sprint(config.WithoutPasswords())
		}},
		{"checker", checkerSource, func(source string) (bool, string) {
			var config CheckerConfig
			err, panicText := unmarshalOrPanicText(source, &config)
			if panicText != "" {
				return true, panicText
			}
			if err != nil {
				return true, reason(err, source)
			}
			return false, fmt.Sprint(config.WithoutPasswords())
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if failed, text := tt.texts(tt.source); failed {
				t.Fatalf("the config without a mistake doesn't load: %s", text)
			}
			failures, hidden := 0, 0
			for i := range len(tt.source) + 1 {
				for _, character := range characters {
					source := tt.source[:i] + character + tt.source[i:]
					failed, text := tt.texts(source)
					if failed {
						failures++
					}
					if strings.Contains(text, wordNotShown) {
						hidden++
					}
					if part := passwordPart(text, passwords...); part != "" {
						t.Errorf("%q at byte %d shows %q of a password: %s", character, i, part, text)
					}
				}
			}
			if failures < 500 || hidden < 20 {
				t.Errorf("%d mistakes gave an error and %d of those left out a word, want at least 500 and 20", failures, hidden)
			}
		})
	}
}

func TestAMistakeOnAURLsLineNeverShowsThePassword(t *testing.T) {
	mistakes := []struct{ name, format, want string }{
		{"literal in front", `server: |"%s"`, "[1:9] invalid header option: " + wordNotShown},
		{"folded in front", `server: > %s`, "[1:9] invalid header option: " + wordNotShown},
		{"alias", `server: *%s`, "[1:10] could not find alias " + wordNotShown},
		{"merged alias", `<<: *%s`, "cannot find anchor by alias name " + wordNotShown},
		{"key twice", "\"%[1]s\": 1\n\"%[1]s\": 2", "[2:1] mapping key " + wordNotShown + " already defined at [1:1]"},
		{"YAML version", "%%YAML %s\n---\na: 1", "[1:7] unknown YAML version " + wordNotShown},
	}
	for _, location := range []string{
		"http://user:s3cret@host:bad/",
		"http://user:s3/cret@host/",
		"user:s3cret@host/x",
		"http://user:s3cret@host",
		"http://user:s3%2Fcret@host",
	} {
		for _, mistake := range mistakes {
			source := fmt.Sprintf(mistake.format, location) + "\n"
			for _, program := range programLoaders() {
				got := program.load(t, source)
				if got != mistake.want {
					t.Errorf("%s, %s, %s: error = %q, want %q", program.name, mistake.name, location, got, mistake.want)
				}
			}
		}
	}
}

func TestAURLAsADurationNeverShowsThePassword(t *testing.T) {
	loaders := []struct{ name, key string }{{"gate", "health_poll_interval"}, {"checker", "interval"}, {"issuer", "health_probe_timeout"}}
	for _, value := range []string{
		"http://user:s3cret@host:bad/",
		"http://user:s3/cret@host/",
		"user:s3cret@host/x",
		"http://user:s3",
		"user:s3cret",
		"5shttp://user:s3cret@host",
		"s3cret@host",
		"5s3cret@host",
	} {
		for _, loader := range loaders {
			source := fmt.Sprintf("%s: %q\n", loader.key, value)
			if loader.name == "issuer" {
				source = "server:\n  " + source
			}
			for _, program := range programLoaders() {
				if program.name != loader.name {
					continue
				}
				if got, want := program.load(t, source), "invalid duration "+wordNotShown; got != want {
					t.Errorf("%s with %q: error = %q, want %q", loader.name, value, got, want)
				}
			}
		}
	}
}

func TestAWordWithoutAPasswordIsStillNamed(t *testing.T) {
	const urls = "issuer_url: \"http://user:s3cret@host\"\nchecker_url: \"http://user:orders@host\"\n"
	tests := []struct{ name, line, want string }{
		{"duration word", "health_poll_interval: soon", `time: invalid duration "soon"`},
		{"duration unit", "health_poll_interval: 10x", `time: unknown unit "x" in duration "10x"`},
		{"duration without a unit", "health_poll_interval: 1h30", `time: missing unit in duration "1h30"`},
		{"clock time", "health_poll_interval: 12:30", `time: unknown unit ":" in duration "12:30"`},
		{"alias", "server: *shared", `[LINE:10] could not find alias "shared"`},
		{"header", "server: |shared", `[LINE:9] invalid header option: "shared"`},
		{"key twice", "server: {port: 1, port: 2}", `[LINE:19] mapping key "port" already defined at [LINE:10]`},
		{"word that is also a password", "server: *orders", `[LINE:10] could not find alias "orders"`},
		{"escape", `server: "\q"`, `[LINE:11] found unknown escape character 'q'`},
		{"reserved", "server: @x", `[LINE:9] '@' is a reserved character`},
		{"URL without a password", "server: *http://localhost:8081/x", `[LINE:10] could not find alias "http://localhost:8081/x"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, got := loadSource[GateConfig](t, urls+tt.line+"\n")
			if want := strings.ReplaceAll(tt.want, "LINE", "3"); got != want {
				t.Errorf("with passwords in the file, error = %q, want %q", got, want)
			}
			_, got = loadSource[GateConfig](t, tt.line+"\n")
			if want := strings.ReplaceAll(tt.want, "LINE", "1"); got != want {
				t.Errorf("without passwords in the file, error = %q, want %q", got, want)
			}
		})
	}
}

func TestACharacterFromAPasswordIsNotNamed(t *testing.T) {
	for _, tt := range []struct{ source, want string }{
		{`issuer_url: "http://user:s3\qret@host"`, "[1:29] found unknown escape character " + wordNotShown},
		{`issuer_url: "http://user:s3cret@host/\q"`, "[1:39] found unknown escape character 'q'"},
	} {
		for _, program := range programLoaders() {
			if got := program.load(t, tt.source+"\n"); got != tt.want {
				t.Errorf("%s with %s: error = %q, want %q", program.name, tt.source, got, tt.want)
			}
		}
	}
}

func TestAWordFromAPasswordIsOnlyNamedWhenItStandsElsewhere(t *testing.T) {
	const inFile = "http://user:ord@host"
	for _, tt := range []struct {
		name, word, source string
		want               bool
	}{
		{"only in the password", "ord", "url: " + inFile + "\n", true},
		{"part of another word", "ord", "url: " + inFile + "\nname: orders\nprefix: border\n", true},
		{"a word of its own", "ord", "url: " + inFile + "\nname: ord\n", false},
		{"on the password's line", "ord", "{url: " + inFile + ", name: ord}\n", false},
		{"in two passwords", "ord", "url: " + inFile + "\nurl: " + inFile + "\n", true},
		{"after a cut", "cret", "url: http://user:s3 *cret\n", true},
		{"in no line", "cret", "url: " + inFile + "\n", true},
		{"no password in the file", "cret", "url: http://host:8081\n", false},
	} {
		if got := canHoldPassword(tt.word, tt.source); got != tt.want {
			t.Errorf("%s: canHoldPassword(%q, %q) = %v, want %v", tt.name, tt.word, tt.source, got, tt.want)
		}
	}
}

func TestAConfigErrorWithoutAPasswordKeepsItsCause(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.yml")
	if err := os.WriteFile(path, []byte("checker_url: *http://user:s3cret@host\n"), 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}
	_, err := LoadYAML[GateConfig](path)
	yamlErr, ok := errors.AsType[yaml.Error](err)
	if !ok {
		t.Fatalf("errors.As finds no YAML error in %v", err)
	}
	if !errors.Is(err, yamlErr) {
		t.Error("errors.Is doesn't find the original error")
	}
	if position := yamlErr.GetToken().Position; position.Line != 1 || position.Column != 15 {
		t.Errorf("the original error is at [%d:%d], want [1:15]", position.Line, position.Column)
	}
}

func debugLines(message string, value any) (text, json string) {
	var textBuf, jsonBuf bytes.Buffer
	options := &slog.HandlerOptions{Level: slog.LevelDebug, ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey && len(groups) == 0 {
			return slog.Attr{}
		}
		return a
	}}
	slog.New(slog.NewTextHandler(&textBuf, options)).Debug(message, "config", value)
	slog.New(slog.NewJSONHandler(&jsonBuf, options)).Debug(message, "config", value)
	return textBuf.String(), jsonBuf.String()
}

func TestALoggedConfigHasNoPasswords(t *testing.T) {
	type plainGateConfig GateConfig
	type plainCheckerConfig CheckerConfig
	urls := []struct{ raw, shown string }{
		{"http://user:s3cret@host:bad/", "http://user:***@host:***"},
		{"http://user:s3/cret@host/", "http://user:***@host/"},
		{"user:s3cret@host/x", "user:***@host/x"},
		{"http://user:s3", "http://user:***"},
		{"http://localhost:8081/x", "http://localhost:8081/x"},
		{"http://[::1]:8081", "http://[::1]:8081"},
	}
	for _, u := range urls {
		gate := func(location string) GateConfig {
			return GateConfig{Server: ServerConfig{Port: 8080}, IssuerURL: location, CheckerURL: location, Routes: []RoutesConfig{{Name: "orders", Prefix: "/orders", Location: location}, {Name: "users", Prefix: location, Location: location}}}
		}
		checker := func(location string) CheckerConfig {
			return CheckerConfig{Workers: 2, Targets: []TargetConfig{{Name: "orders", URL: location, ExpectedStatus: 200}, {Name: "users", URL: location}}}
		}
		gateConfig, checkerConfig := gate(u.raw), checker(u.raw)
		shownGate, shownChecker := plainGateConfig(gate(u.shown)), plainCheckerConfig(checker(u.shown))
		for _, tt := range []struct {
			name        string
			value, want any
		}{
			{"gate", &gateConfig, &shownGate},
			{"gate by value", gateConfig, &shownGate},
			{"checker", &checkerConfig, &shownChecker},
			{"checker by value", checkerConfig, &shownChecker},
		} {
			text, json := debugLines("config loaded", tt.value)
			wantText, wantJSON := debugLines("config loaded", tt.want)
			if text != wantText {
				t.Errorf("%s with %q is logged as %s, want %s", tt.name, u.raw, text, wantText)
			}
			if json != wantJSON {
				t.Errorf("%s with %q is logged as JSON as %s, want %s", tt.name, u.raw, json, wantJSON)
			}
		}
		if !reflect.DeepEqual(gateConfig, gate(u.raw)) || !reflect.DeepEqual(checkerConfig, checker(u.raw)) {
			t.Errorf("logging a config with %q changed the config", u.raw)
		}
	}
}

func TestACopyWithoutPasswordsSharesNothingWithTheConfig(t *testing.T) {
	const location = "http://user:s3cret@host"
	gate := GateConfig{Routes: []RoutesConfig{{Name: "orders", Location: location}}}
	gateCopy := gate.WithoutPasswords()
	gateCopy.Routes[0] = RoutesConfig{Name: "changed"}
	if want := (RoutesConfig{Name: "orders", Location: location}); gate.Routes[0] != want {
		t.Errorf("changing the copy changed the gate's route to %+v", gate.Routes[0])
	}
	checker := CheckerConfig{Targets: []TargetConfig{{Name: "orders", URL: location}}}
	checkerCopy := checker.WithoutPasswords()
	checkerCopy.Targets[0] = TargetConfig{Name: "changed"}
	if want := (TargetConfig{Name: "orders", URL: location}); checker.Targets[0] != want {
		t.Errorf("changing the copy changed the checker's target to %+v", checker.Targets[0])
	}
}

func TestALoggedConfigShowsOrdinaryPrefixesAsTheyAre(t *testing.T) {
	for _, prefix := range []string{"", "/", "//", "/users", "/orders/", "users", "/v1/users:batch", "/users:", "/@me", "/a b", "/a%20b", "/users?x=1", "/caf\u00e9", "/users\n"} {
		shown := GateConfig{Routes: []RoutesConfig{{Prefix: prefix}}}.WithoutPasswords()
		if got := shown.Routes[0].Prefix; got != prefix {
			t.Errorf("prefix %q is shown as %q", prefix, got)
		}
	}
}

func TestALoadedConfigKeepsItsPasswords(t *testing.T) {
	const location = "http://user:s3cret@localhost:8081/x"
	gate, text := loadSource[GateConfig](t, fmt.Sprintf("issuer_url: %[1]s\nchecker_url: %[1]s\nroutes:\n  - location: %[1]s\n", location))
	if gate == nil {
		t.Fatalf("loading the gate's config: %s", text)
	}
	checker, text := loadSource[CheckerConfig](t, "targets:\n  - url: "+location+"\n")
	if checker == nil {
		t.Fatalf("loading the checker's config: %s", text)
	}
	for name, got := range map[string]string{"issuer_url": gate.IssuerURL, "checker_url": gate.CheckerURL, "location": gate.Routes[0].Location, "url": checker.Targets[0].URL} {
		parsed, err := url.Parse(got)
		if err != nil {
			t.Fatalf("parsing %s: %v", name, err)
		}
		if password, _ := parsed.User.Password(); got != location || password != "s3cret" {
			t.Errorf("%s = %q, want %q", name, got, location)
		}
	}
}
