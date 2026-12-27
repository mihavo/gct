package issuer

import (
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/mihavo/gct/internal/config"
	"github.com/mihavo/gct/internal/keystore"
)

type steppingClock struct {
	next time.Time
	step time.Duration
}

func (c *steppingClock) now() time.Time {
	current := c.next
	c.next = c.next.Add(c.step)
	return current
}

type rawToken struct {
	signed    string
	header    map[string]json.RawMessage
	claims    map[string]json.RawMessage
	expiresAt string
}

func (r rawToken) unix(t *testing.T, claim string) int64 {
	t.Helper()
	value, err := strconv.ParseInt(string(r.claims[claim]), 10, 64)
	if err != nil {
		t.Fatalf("%s = %q, want whole seconds: %v", claim, r.claims[claim], err)
	}
	return value
}

func issueRawToken(t *testing.T, h http.Handler) rawToken {
	t.Helper()
	rec := postToken(h, testAPIKey)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201, body %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Token     string          `json:"token"`
		ExpiresAt json.RawMessage `json:"expiresAt"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body %q: %v", rec.Body.String(), err)
	}
	parts := strings.Split(body.Token, ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d parts, want 3: %q", len(parts), body.Token)
	}
	token := rawToken{signed: body.Token, expiresAt: string(body.ExpiresAt)}
	for i, target := range []*map[string]json.RawMessage{&token.header, &token.claims} {
		decoded, err := base64.RawURLEncoding.DecodeString(parts[i])
		if err != nil {
			t.Fatalf("decoding token part %d: %v", i, err)
		}
		if err := json.Unmarshal(decoded, target); err != nil {
			t.Fatalf("decoding token part %d %q: %v", i, decoded, err)
		}
	}
	return token
}

func TestTokenLifetimeIsExactWhateverTheClockDoes(t *testing.T) {
	base := time.Date(2100, time.January, 1, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name  string
		start time.Time
		step  time.Duration
	}{
		{"clock stands still", base, 0},
		{"clock jumps an hour on every read", base, time.Hour},
		{"clock goes back an hour on every read", base, -time.Hour},
		{"next read crosses a second boundary", base.Add(-time.Nanosecond), time.Nanosecond},
		{"next read crosses a second boundary backwards", base, -time.Nanosecond},
		{"clock is in the past", time.Date(2001, time.January, 1, 0, 0, 0, 0, time.UTC), time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mr := seededRedis(t)
			clock := &steppingClock{next: tt.start, step: tt.step}
			handler := NewHandler(redisClient(t, mr.Addr()), testKeys(t), testDelay)
			handler.now = clock.now
			h := handler.Routes()

			for i := range 3 {
				wantIssued := clock.next.Unix()
				token := issueRawToken(t, h)

				issued, expires := token.unix(t, "iat"), token.unix(t, "exp")
				if issued != wantIssued {
					t.Fatalf("token %d: iat = %d, want %d from the handler's clock", i, issued, wantIssued)
				}
				if got := time.Duration(expires-issued) * time.Second; got != TokenExpirationInterval {
					t.Fatalf("token %d: exp - iat = %v, want %v", i, got, TokenExpirationInterval)
				}
				if token.expiresAt != string(token.claims["exp"]) {
					t.Fatalf("token %d: response expiresAt = %s, but the token's exp is %s", i, token.expiresAt, token.claims["exp"])
				}
			}
		})
	}
}

func TestTokenHasExactlyTheExpectedHeaderAndClaims(t *testing.T) {
	mr := seededRedis(t)
	keys := testKeys(t)
	handler := NewHandler(redisClient(t, mr.Addr()), keys, testDelay)
	issuedAt := time.Date(2100, time.January, 1, 12, 0, 0, 0, time.UTC)
	handler.now = func() time.Time { return issuedAt }

	token := issueRawToken(t, handler.Routes())

	tests := []struct {
		name string
		got  map[string]json.RawMessage
		want map[string]string
	}{
		{"header", token.header, map[string]string{
			"alg": `"ES256"`,
			"typ": `"JWT"`,
			"kid": strconv.Quote(keys[0].Kid),
		}},
		{"claims", token.claims, map[string]string{
			"iss": `"gct"`,
			"sub": `"billing-service"`,
			"iat": strconv.FormatInt(issuedAt.Unix(), 10),
			"exp": strconv.FormatInt(issuedAt.Add(10*time.Minute).Unix(), 10),
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := make(map[string]string, len(tt.got))
			for name, value := range tt.got {
				got[name] = string(value)
			}
			if !maps.Equal(got, tt.want) {
				t.Fatalf("%s = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func TestNewIssuerServesTheGivenKeysAndTheRealTime(t *testing.T) {
	mr := seededRedis(t)
	keys := keysAged(t, 72*time.Hour, 30*time.Minute)
	cfg := config.IssuerConfig{
		Server:                      config.ServerConfig{ListenAddress: "localhost", Port: 9090},
		TokenExpirationDelayMinutes: 60,
	}

	issuer, err := NewIssuer(redisClient(t, mr.Addr()), cfg, keys)
	if err != nil {
		t.Fatalf("NewIssuer() unexpected error: %v", err)
	}
	wantKids(t, publishedKids(t, issuer.Server.Handler), keys[0].Kid, keys[1].Kid)

	before := time.Now().Unix()
	token := issueRawToken(t, issuer.Server.Handler)
	after := time.Now().Unix()

	if issued := token.unix(t, "iat"); issued < before || issued > after {
		t.Fatalf("iat = %d, want between %d and %d", issued, before, after)
	}
}

func TestKeyChoiceAndRemovalDoNotDependOnTheHandlerClock(t *testing.T) {
	removalAge := testDelay + 15*time.Minute

	clocks := []struct {
		name   string
		offset time.Duration
	}{
		{"clock a year behind", -365 * 24 * time.Hour},
		{"clock on time", 0},
		{"clock a year ahead", 365 * 24 * time.Hour},
	}

	tests := []struct {
		name          string
		ages          []time.Duration
		wantSigning   int
		wantPublished []int
	}{
		{"new key not yet signing", []time.Duration{72 * time.Hour, time.Minute}, 0, []int{0, 1}},
		{"new key just started signing", []time.Duration{72 * time.Hour, testDelay + time.Minute}, 1, []int{0, 1}},
		{"old key just before its removal", []time.Duration{72 * time.Hour, removalAge - time.Minute}, 1, []int{0, 1}},
		{"old key just after its removal", []time.Duration{72 * time.Hour, removalAge + time.Minute}, 1, []int{1}},
		{"removal keeps the key not yet signing", []time.Duration{72 * time.Hour, 3 * time.Hour, 5 * time.Minute}, 1, []int{1, 2}},
		{"no key old enough", []time.Duration{10 * time.Minute, 20 * time.Minute}, 1, []int{0, 1}},
	}

	for _, clock := range clocks {
		for _, tt := range tests {
			t.Run(clock.name+"/"+tt.name, func(t *testing.T) {
				mr := seededRedis(t)
				keys := keysAged(t, tt.ages...)
				handler := NewHandler(redisClient(t, mr.Addr()), slices.Clone(keys), testDelay)
				handler.now = func() time.Time { return time.Now().Add(clock.offset) }
				h := handler.Routes()

				token := issueRawToken(t, h)
				want := keys[tt.wantSigning]
				if got := string(token.header["kid"]); got != strconv.Quote(want.Kid) {
					t.Fatalf("kid = %s, want key %d %q", got, tt.wantSigning, want.Kid)
				}
				_, err := jwt.Parse(token.signed, func(*jwt.Token) (any, error) {
					return &want.Key.PublicKey, nil
				}, jwt.WithValidMethods([]string{"ES256"}), jwt.WithoutClaimsValidation())
				if err != nil {
					t.Fatalf("token does not verify against key %d, which its kid names: %v", tt.wantSigning, err)
				}
				wantKids(t, publishedKids(t, h), kidsAt(keys, tt.wantPublished)...)
			})
		}
	}
}

func kidsAt(keys []keystore.Key, indexes []int) []string {
	kids := make([]string, len(indexes))
	for i, index := range indexes {
		kids[i] = keys[index].Kid
	}
	return kids
}
