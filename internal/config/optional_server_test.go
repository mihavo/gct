package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/goccy/go-yaml"
)

type optionalServerProgram struct {
	name string
	key  string
	load func(path string) (block *ServerConfig, check error, rest any, err error)
}

func optionalServerPrograms() []optionalServerProgram {
	return []optionalServerProgram{
		{
			name: "gate",
			key:  "status_server",
			load: func(path string) (*ServerConfig, error, any, error) {
				cfg, err := LoadYAML[GateConfig](path)
				if err != nil {
					return nil, nil, nil, err
				}
				block, check := cfg.StatusServer, cfg.CheckStatusServer()
				cfg.StatusServer = nil
				return block, check, *cfg, nil
			},
		},
		{
			name: "tailer",
			key:  "server",
			load: func(path string) (*ServerConfig, error, any, error) {
				cfg, err := LoadYAML[TailerConfig](path)
				if err != nil {
					return nil, nil, nil, err
				}
				block, check := cfg.Server, cfg.CheckServer()
				cfg.Server = nil
				return block, check, *cfg, nil
			},
		},
	}
}

func writeOptionalServerConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.yml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}
	return path
}

func TestOptionalServerBlockCases(t *testing.T) {
	empty := &ServerConfig{}
	tests := []struct {
		name    string
		content string
		want    *ServerConfig
		missing bool
	}{
		{name: "no block", content: "other: 1\n"},
		{name: "no block in an empty file", content: ""},
		{name: "no block in a file with only a comment", content: "# KEY:\n"},
		{name: "no block in an empty document", content: "---\n"},
		{name: "no block in an empty map", content: "{}\n"},
		{name: "a block only in a second document", content: "other: 1\n---\nKEY:\n"},
		{name: "a block only below another key", content: "other:\n  KEY:\n"},

		{name: "nothing under the block", content: "KEY:\n", want: empty, missing: true},
		{name: "nothing under the block and no line end", content: "KEY:", want: empty, missing: true},
		{name: "nothing under the block before another key", content: "KEY:\nother: 1\n", want: empty, missing: true},
		{name: "a comment under the block", content: "KEY:\n  # port: 9092\n", want: empty, missing: true},
		{name: "null", content: "KEY: null\n", want: empty, missing: true},
		{name: "tilde", content: "KEY: ~\n", want: empty, missing: true},
		{name: "an empty map", content: "KEY: {}\n", want: empty, missing: true},
		{name: "a settings block that isn't indented", content: "KEY:\nport: 9092\n", want: empty, missing: true},
		{name: "an alias of nothing", content: "other: &a ~\nKEY: *a\n", want: empty, missing: true},
		{name: "an alias of an empty map", content: "other: &a {}\nKEY: *a\n", want: empty, missing: true},
		{name: "an empty block from a merge", content: "other: &a\n  KEY:\n<<: *a\n", want: empty, missing: true},

		{name: "only an address", content: "KEY:\n  listen_address: 127.0.0.1\n", want: &ServerConfig{ListenAddress: "127.0.0.1"}, missing: true},
		{name: "every setting except the port", content: "KEY:\n  listen_address: 127.0.0.1\n  enable_ssl: true\n  health_probe_timeout: 2s\n", want: &ServerConfig{ListenAddress: "127.0.0.1", EnableSsl: true, HealthProbeTimeout: 2 * time.Second}, missing: true},
		{name: "a port without a value", content: "KEY:\n  port:\n", want: empty, missing: true},
		{name: "port 0", content: "KEY:\n  port: 0\n", want: empty, missing: true},
		{name: "a misspelled port", content: "KEY:\n  prot: 9092\n", want: empty, missing: true},

		{name: "only a port", content: "KEY:\n  port: 9092\n", want: &ServerConfig{Port: 9092}},
		{name: "a port and an address", content: "KEY:\n  listen_address: 127.0.0.1\n  port: 9092\n", want: &ServerConfig{ListenAddress: "127.0.0.1", Port: 9092}},
		{name: "a port on one line", content: "KEY: {port: 9092}\n", want: &ServerConfig{Port: 9092}},
		{name: "an anchored block", content: "KEY: &a\n  port: 9092\nother: *a\n", want: &ServerConfig{Port: 9092}},
		{name: "an alias of a block with a port", content: "other: &a\n  port: 9092\nKEY: *a\n", want: &ServerConfig{Port: 9092}},
		{name: "a port from a merge into the block", content: "other: &a\n  port: 9092\nKEY:\n  <<: *a\n  listen_address: 127.0.0.1\n", want: &ServerConfig{ListenAddress: "127.0.0.1", Port: 9092}},
		{name: "a block with a port from a merge", content: "other: &a\n  KEY:\n    port: 9092\n<<: *a\n", want: &ServerConfig{Port: 9092}},
	}

	for _, program := range optionalServerPrograms() {
		for _, tt := range tests {
			t.Run(program.name+"/"+tt.name, func(t *testing.T) {
				path := writeOptionalServerConfig(t, strings.ReplaceAll(tt.content, "KEY", program.key))

				got, check, _, err := program.load(path)
				if err != nil {
					t.Fatalf("LoadYAML() error = %v", err)
				}
				if !reflect.DeepEqual(got, tt.want) {
					t.Errorf("block = %+v, want %+v", got, tt.want)
				}
				if !tt.missing {
					if check != nil {
						t.Errorf("port check = %v, want nil", check)
					}
					return
				}
				if want := program.key + ".port is missing"; check == nil || check.Error() != want {
					t.Errorf("port check = %v, want %q", check, want)
				}
			})
		}
	}
}

func TestOptionalServerBlockLeavesTheOtherSettingsAlone(t *testing.T) {
	settings := map[string][]string{
		"gate": {
			"server:\n  listen_address: 127.0.0.1\n  port: 8080\n",
			"limiter:\n  bucket_size: 10\n  refill_rate:\n    tokens: 1\n    per: 1s\n",
			"jwks_refresh_interval_minutes: 5\nissuer_url: http://localhost:9090\nchecker_url: http://localhost:9091\nhealth_poll_interval: 2s\n",
			"routes:\n  - name: users\n    prefix: /users\n    location: http://localhost:8081\n    proxy_retry_attempts: 2\n",
		},
		"tailer": {
			"sources:\n  - name: gate\n    path: gate.log\n  - name: checker\n    path: checker.log\n",
			"out: all.log\n",
		},
	}
	want := map[string]any{
		"gate": GateConfig{
			Server:                     ServerConfig{ListenAddress: "127.0.0.1", Port: 8080},
			Limiter:                    LimiterConfig{BucketSize: 10, RefillRate: RefillRate{Tokens: 1, Per: time.Second}},
			JWKSRefreshIntervalMinutes: 5,
			IssuerURL:                  "http://localhost:9090",
			CheckerURL:                 "http://localhost:9091",
			HealthPollInterval:         2 * time.Second,
			Routes:                     []RoutesConfig{{Name: "users", Prefix: "/users", Location: "http://localhost:8081", ProxyRetryAttempts: 2}},
		},
		"tailer": TailerConfig{
			Sources: []SourceConfig{{Name: "gate", Path: "gate.log"}, {Name: "checker", Path: "checker.log"}},
			Out:     "all.log",
		},
	}
	blocks := map[string]string{
		"no block":               "",
		"an empty block":         "KEY:\n",
		"a block without a port": "KEY:\n  listen_address: 127.0.0.2\n",
		"a block with a port":    "KEY:\n  listen_address: 127.0.0.2\n  port: 9092\n",
	}

	for _, program := range optionalServerPrograms() {
		for name, block := range blocks {
			for position := range len(settings[program.name]) + 1 {
				var content strings.Builder
				for i, setting := range settings[program.name] {
					if i == position {
						content.WriteString(block)
					}
					content.WriteString(setting)
				}
				if position == len(settings[program.name]) {
					content.WriteString(block)
				}
				path := writeOptionalServerConfig(t, strings.ReplaceAll(content.String(), "KEY", program.key))

				_, _, rest, err := program.load(path)
				if err != nil {
					t.Errorf("%s with %s at position %d: LoadYAML() error = %v", program.name, name, position, err)
					continue
				}
				if !reflect.DeepEqual(rest, want[program.name]) {
					t.Errorf("%s with %s at position %d:\n got %+v\nwant %+v", program.name, name, position, rest, want[program.name])
				}
			}
		}
	}
}

func TestOptionalServerBlockMistakesNameTheirPlace(t *testing.T) {
	isTypeError := func(err error) bool { _, ok := errors.AsType[*yaml.TypeError](err); return ok }
	isNodeError := func(err error) bool { _, ok := errors.AsType[*yaml.UnexpectedNodeTypeError](err); return ok }
	isOverflowError := func(err error) bool { _, ok := errors.AsType[*yaml.OverflowError](err); return ok }
	isSyntaxError := func(err error) bool { _, ok := errors.AsType[*yaml.SyntaxError](err); return ok }
	gate := func(path string) error { _, err := LoadYAML[GateConfig](path); return err }
	tailer := func(path string) error { _, err := LoadYAML[TailerConfig](path); return err }
	tests := []struct {
		name    string
		load    func(string) error
		content string
		want    string
		wantIs  func(error) bool
	}{
		{"gate, text for the port", gate, "status_server:\n  port: ninety\n", "[2:9] cannot unmarshal string into Go struct field GateConfig.StatusServer of type int", isTypeError},
		{"tailer, text for the port", tailer, "server:\n  port: ninety\n", "[2:9] cannot unmarshal string into Go struct field TailerConfig.Server of type int", isTypeError},
		{"gate, a list for the address", gate, "status_server:\n  port: 9092\n  listen_address: []\n", "[3:19] cannot unmarshal []interface {} into Go struct field GateConfig.StatusServer of type string", isTypeError},
		{"gate, a port that is too large for a number", gate, "status_server:\n  port: 99999999999999999999\n", "[2:9] cannot unmarshal 99999999999999999999 into Go value of type int ( overflow )", isOverflowError},
		{"gate, text for the block", gate, "status_server: on\n", "[1:16] string was used where mapping is expected", isNodeError},
		{"tailer, a port for the block", tailer, "server: 9092\n", "[1:9] int was used where mapping is expected", isNodeError},
		{"tailer, a list for the block", tailer, "server:\n  - port: 9092\n", "[2:3] sequence was used where mapping is expected", isNodeError},
		{"gate, the block twice", gate, "status_server:\n  port: 9092\nstatus_server:\n", "[3:1] mapping key \"status_server\" already defined at [1:1]", isSyntaxError},

		{"gate, a mistake without the block", gate, "limiter:\n  bucket_size: ten\n", "[2:16] cannot unmarshal string into Go struct field GateConfig.Limiter of type int", isTypeError},
		{"gate, a mistake before the block", gate, "limiter:\n  bucket_size: ten\nstatus_server:\n  port: 9092\n", "[2:16] cannot unmarshal string into Go struct field GateConfig.Limiter of type int", isTypeError},
		{"gate, a mistake before an empty block", gate, "limiter:\n  bucket_size: ten\nstatus_server:\n", "[2:16] cannot unmarshal string into Go struct field GateConfig.Limiter of type int", isTypeError},
		{"gate, a mistake after the block", gate, "status_server:\n  port: 9092\nlimiter:\n  bucket_size: ten\n", "[4:16] cannot unmarshal string into Go struct field GateConfig.Limiter of type int", isTypeError},
		{"gate, a mistake after an empty block", gate, "status_server:\nlimiter:\n  bucket_size: ten\n", "[3:16] cannot unmarshal string into Go struct field GateConfig.Limiter of type int", isTypeError},
		{"gate, text for a map after an empty block", gate, "status_server:\nlimiter: ten\n", "[2:10] string was used where mapping is expected", isNodeError},
		{"tailer, a mistake without the block", tailer, "out: []\n", "[1:6] cannot unmarshal []interface {} into Go struct field TailerConfig.Out of type string", isTypeError},
		{"tailer, a mistake after an empty block", tailer, "server:\nout: []\n", "[2:6] cannot unmarshal []interface {} into Go struct field TailerConfig.Out of type string", isTypeError},
		{"gate, two mistakes name the first setting", gate, "status_server:\n  port: ninety\nlimiter:\n  bucket_size: ten\n", "[4:16] cannot unmarshal string into Go struct field GateConfig.Limiter of type int", isTypeError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeOptionalServerConfig(t, tt.content)

			err := tt.load(path)
			if err == nil {
				t.Fatal("LoadYAML() error = nil, want an error")
			}
			if want := "parsing " + path + ": " + tt.want; err.Error() != want {
				t.Errorf("error = %q\n want %q", err, want)
			}
			if !tt.wantIs(err) {
				t.Errorf("the cause cannot be unwrapped from %T: %v", err, err)
			}
		})
	}
}

func TestOptionalServerCheckIgnoresTheOtherServerBlocks(t *testing.T) {
	t.Run("gate without a client port", func(t *testing.T) {
		cfg, err := LoadYAML[GateConfig](writeOptionalServerConfig(t, "server:\n  listen_address: 127.0.0.1\n"))
		if err != nil {
			t.Fatalf("LoadYAML() error = %v", err)
		}
		if cfg.StatusServer != nil {
			t.Errorf("status block = %+v, want none", cfg.StatusServer)
		}
		if err := cfg.CheckStatusServer(); err != nil {
			t.Errorf("CheckStatusServer() = %v, want nil", err)
		}
	})
	t.Run("the client port doesn't count for the status port", func(t *testing.T) {
		cfg, err := LoadYAML[GateConfig](writeOptionalServerConfig(t, "server:\n  port: 8080\nstatus_server:\n"))
		if err != nil {
			t.Fatalf("LoadYAML() error = %v", err)
		}
		if cfg.Server.Port != 8080 {
			t.Errorf("client port = %d, want 8080", cfg.Server.Port)
		}
		if cfg.CheckStatusServer() == nil {
			t.Error("CheckStatusServer() = nil, want an error")
		}
	})
	t.Run("checker with an address and no port", func(t *testing.T) {
		cfg, err := LoadYAML[CheckerConfig](writeOptionalServerConfig(t, "server:\n  listen_address: 127.0.0.1\n"))
		if err != nil {
			t.Fatalf("LoadYAML() error = %v", err)
		}
		if want := (ServerConfig{ListenAddress: "127.0.0.1"}); cfg.Server != want {
			t.Errorf("server = %+v, want %+v", cfg.Server, want)
		}
	})
}

func TestShippedConfigFilesPassTheOptionalServerCheck(t *testing.T) {
	root := filepath.Join("..", "..")
	files := map[string][]string{
		"gate": {
			filepath.Join(root, "configs", "gate.yml"),
			filepath.Join(root, "examples", "compose", "gate.yml"),
			filepath.Join(root, "examples", "deploy", "gate.yml"),
		},
		"tailer": {
			filepath.Join(root, "configs", "tailer.yml"),
			filepath.Join(root, "examples", "compose", "tailer.yml"),
		},
	}
	for _, program := range optionalServerPrograms() {
		for _, path := range files[program.name] {
			if _, check, _, err := program.load(path); err != nil || check != nil {
				t.Errorf("%s: load error = %v, port check = %v, want nil for both", path, err, check)
			}
		}
	}
}
