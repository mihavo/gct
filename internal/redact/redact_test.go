package redact

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

const reasonNotShown = "reason not shown, because it can hold a part of the password (percent-encode special characters in it)"

func passwordPart(text string, forms ...string) string {
	const size = 3
	for _, form := range forms {
		for i := 0; i+size <= len(form); i++ {
			part := form[i : i+size]
			quoted := strconv.Quote(part)
			if strings.Contains(text, part) || strings.Contains(text, quoted[1:len(quoted)-1]) {
				return part
			}
		}
	}
	return ""
}

func passwordForms(password string) []string {
	forms := []string{password, url.QueryEscape(password), url.PathEscape(password)}
	decoded, err := url.PathUnescape(password)
	if err != nil {
		decoded = password
	}
	_, encoded, _ := strings.Cut(url.UserPassword("", decoded).String(), ":")
	return append(forms, decoded, encoded)
}

func requestError(raw string, cause error) error {
	client := &http.Client{Transport: failingTransport{cause}}
	request, err := http.NewRequest(http.MethodGet, raw, nil)
	if err != nil {
		return err
	}
	_, err = client.Do(request)
	return err
}

type failingTransport struct{ cause error }

func (f failingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if f.cause != nil {
		return nil, f.cause
	}
	return nil, &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: r.URL.Host, IsNotFound: true}}
}

func TestURLHidesWhatCanBeAPassword(t *testing.T) {
	tests := []struct{ raw, want string }{
		{"http://user:s3cret@host:8081/x", "http://user:***@host:8081/x"},
		{"HTTPS://user:s3cret@host/x?a=1#f", "HTTPS://user:***@host/x?a=1#f"},
		{"http://user:s3cret@host:bad/", "http://user:***@host:***"},
		{"http://user:s3/cret@host/", "http://user:***@host/"},
		{"user:s3cret@host/x", "user:***@host/x"},
		{"//user:s3cret@host/x", "//user:***@host/x"},
		{"http:/user:s3cret@host", "http:***@host"},
		{"http://:s3cret@host", "http://:***@host"},
		{"http://user:s3cret@[::1]:8081/x", "http://user:***@[::1]:8081/x"},
		{"http://us%3Aer:s3cret@host", "http://us%3Aer:***@host"},
		{"http://user:s3@cret@host", "http://user:***@host"},
		{"http://user:s3:cret@host", "http://user:***@host"},
		{"http://user:s3?cret#x@host", "http://user:***@host"},
		{"http://user:s3\ncret@host", "http://user:***@host"},
		{"http://user:@s3cret@host", "http://user:***@host"},
		{"http://user:80/80x@host", "http://user:***@host"},
		{"http://user:x@host", "http://user:***@host"},
		{"http://host:s3cret@host:80/host", "http://host:***@host:80/host"},
		{"http://user:***@host", "http://user:***@host"},
		{"http://host:8080/x?mail=a@b", "http://host:***@b"},
		{"http://user:s3", "http://user:***"},
		{"user:s3", "user:***"},
		{"//user:s3", "//user:***"},
		{"http://user:12ab", "http://user:***"},
		{"http://user:s3/cr?et", "http://user:***"},
		{"http://user:s3cret%40host/", "http://user:***"},
		{"http://host:808O/api", "http://host:***"},
		{"http://[::1]:808O/api", "http://[::1]:***"},
		{"http://[::1]808O/api", "http://[::1]***"},
		{"http://user:?s3", "http://user:***"},
		{"http://user:/s3", "http://user:***"},
		{"|http://user:s3", "|http://user:***"},
		{"http:/user:s3", "http:/user:***"},
		{"\"http://user:s3", "\"http://user:***"},
		{"http://user:#s3", "http://user:***"},
		{"http://host:/path", "http://host:***"},
		{"http://user@host:/path", "http://user@host:***"},
	}
	for _, tt := range tests {
		if got := URL(tt.raw); got != tt.want {
			t.Errorf("URL(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func TestURLWithoutAPasswordStaysAsItIs(t *testing.T) {
	cause := errors.New("connection refused")
	for _, raw := range []string{
		"",
		"/",
		"localhost",
		"localhost:8081",
		"localhost:8081/x",
		"http://localhost",
		"http://localhost:8081",
		"http://localhost:8081/a/b?c=d&e=12:30#f",
		"http://localhost:",
		"HTTP://LOCALHOST:8081/",
		"https://users.internal:443/health",
		"http://10.0.0.7:80/",
		"http://[::1]",
		"http://[::1]:8081/x",
		"http://[fe80::1%25en0]:8081/x",
		"http://user@localhost:8081/x",
		"http://user@[::1]:8081/x",
		"http://user:@localhost:8081/x",
		"http://localhost/a@b",
		"http://localhost:8081/x?mail=a%40b",
		"http://localhost/x?next=http://other:8082/y",
		"http://localhost/a:b",
		"ftp://localhost:21/x",
		"http://local host/",
		"http://localhost/%zz",
		"http://localhost/\n",
	} {
		if got := URL(raw); got != raw {
			t.Errorf("URL(%q) = %q, want it unchanged", raw, got)
		}
		for _, err := range []error{cause, &url.Error{Op: "Get", URL: raw, Err: cause}, requestError(raw, cause)} {
			if got := Error(raw, err); got != err {
				t.Errorf("Error(%q, %v) = %v, want the same error value", raw, err, got)
			}
			if got := ErrorOfRewritten(raw, raw, err); got != err {
				t.Errorf("ErrorOfRewritten(%q, %v) = %v, want the same error value", raw, err, got)
			}
		}
	}
}

func TestErrorsWithoutACauseStayNil(t *testing.T) {
	const raw = "http://user:s3cret@host"
	if err := Error(raw, nil); err != nil {
		t.Errorf("Error(nil) = %v, want nil", err)
	}
	if err := ErrorOfRewritten(raw, raw+"/keys", nil); err != nil {
		t.Errorf("ErrorOfRewritten(nil) = %v, want nil", err)
	}
}

func TestErrorSaysWhyWithoutThePassword(t *testing.T) {
	refused := errors.New("connection refused")
	tests := []struct {
		name, raw string
		cause     error
		want      string
	}{
		{"valid", "http://user:s3cret@host/x", refused, `Get "http://user:***@host/x": connection refused`},
		{"encoded", "http://user:s3%2Fcret@host/x", refused, `Get "http://user:***@host/x": connection refused`},
		{"needlessly encoded", "http://user:%733cret@host/x", refused, `Get "http://user:***@host/x": connection refused`},
		{"wrong port", "http://user:s3cret@host:bad/", nil, `parse "http://user:***@host:***": invalid port ":***" after host`},
		{"slash in the password", "http://user:s3/cret@host/", nil, `parse "http://user:***@host/": ` + reasonNotShown},
		{"no scheme", "user:s3cret@host/x", errors.New(`unsupported protocol scheme "user"`), `Get "user:***@host/x": unsupported protocol scheme "user"`},
		{"cut off by YAML", "http://user:s3", nil, `parse "http://user:***": invalid port ":***" after host`},
		{"space in the user name", "http://us er:s3cret@host", nil, `parse "http://us er:***@host": net/url: invalid userinfo`},
		{"digits before a slash", "http://user:12/cret@host/", nil, `Get "http://user:***@host/": ` + reasonNotShown},
		{"empty port", "http://user:s3cret@host:/x", refused, `Get "http://user:***@host:***": connection refused`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			original := requestError(tt.raw, tt.cause)
			if got := Error(tt.raw, original).Error(); got != tt.want {
				t.Errorf("Error() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestErrorHidesTheURLInTextAroundTheCause(t *testing.T) {
	const raw = "http://user:s3cret@host/x"
	for _, tt := range []struct {
		name string
		err  error
		want string
	}{
		{"plain", errors.New("asking " + raw + " failed"), "asking http://user:***@host/x failed"},
		{"quoted", fmt.Errorf("asking %q failed", raw), `asking "http://user:***@host/x" failed`},
		{"twice", fmt.Errorf("asking %q: %w", raw, &url.Error{Op: "Get", URL: raw, Err: syscall.ECONNREFUSED}), `asking "http://user:***@host/x": Get "http://user:***@host/x": connection refused`},
		{"other path", errors.New("asking http://user:s3cret@host/y failed"), "asking http://user:***@host/y failed"},
	} {
		if got := Error(raw, tt.err).Error(); got != tt.want {
			t.Errorf("%s: Error() = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestErrorKeepsAnErrorThatNamesNoURL(t *testing.T) {
	cause := errors.New("the answer has 3 parts")
	if got := Error("http://user:s3cret@host/x", cause); got != cause {
		t.Errorf("Error() = %v, want the same error value", got)
	}
}

func TestHiddenErrorsKeepTheirCause(t *testing.T) {
	timeout := &net.OpError{Op: "dial", Net: "tcp", Err: context.DeadlineExceeded}
	for _, raw := range []string{
		"http://user:s3cret@host/x",
		"http://user:12/cret@host/",
		"http://user:s3cret@host:/x",
		"user:s3cret@host/x",
	} {
		original := requestError(raw, timeout)
		for name, hidden := range map[string]error{
			"Error":            Error(raw, original),
			"ErrorOfRewritten": ErrorOfRewritten(raw, raw, original),
		} {
			if part := passwordPart(hidden.Error(), "s3cret", "12/cret"); part != "" {
				t.Errorf("%s(%q) shows %q of the password: %v", name, raw, part, hidden)
			}
			if !errors.Is(hidden, context.DeadlineExceeded) {
				t.Errorf("%s(%q): errors.Is doesn't find the deadline", name, raw)
			}
			if opErr, ok := errors.AsType[*net.OpError](hidden); !ok || opErr != timeout {
				t.Errorf("%s(%q): errors.As finds %v, want the original dial error", name, raw, opErr)
			}
			if netErr, ok := errors.AsType[net.Error](hidden); !ok || !netErr.Timeout() {
				t.Errorf("%s(%q): the timeout isn't found", name, raw)
			}
			if errors.Is(hidden, fs.ErrNotExist) {
				t.Errorf("%s(%q): errors.Is finds an error that isn't there", name, raw)
			}
		}
	}
	const invalid = "http://user:s3/cret@host/"
	original := requestError(invalid, nil)
	if urlErr, ok := errors.AsType[*url.Error](Error(invalid, original)); !ok || error(urlErr) != original {
		t.Errorf("errors.As finds %v for an invalid URL, want the original parse error", urlErr)
	}
}

func TestErrorOfRewrittenShowsTheURLFromTheConfig(t *testing.T) {
	refused := errors.New("connection refused")
	for _, tt := range []struct{ name, raw, want string }{
		{"valid", "http://user:s3cret@host/", `fetching "http://user:***@host/keys": Get "http://user:***@host/keys": connection refused`},
		{"cut off after an empty port", "http://user:?s3", `fetching "http://user:***": Get "http://user:***": connection refused`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rewritten, err := url.JoinPath(tt.raw, "/keys")
			if err != nil {
				t.Fatalf("joining the path: %v", err)
			}
			original := fmt.Errorf("fetching %q: %w", rewritten, requestError(rewritten, refused))
			hidden := ErrorOfRewritten(tt.raw, rewritten, original)
			if got := hidden.Error(); got != tt.want {
				t.Errorf("ErrorOfRewritten() = %q, want %q", got, tt.want)
			}
			if !errors.Is(hidden, refused) {
				t.Error("errors.Is doesn't find the cause")
			}
		})
	}
	const cutOff = "user:?s3cret"
	rewritten, err := url.JoinPath(cutOff, "/keys")
	if err != nil {
		t.Fatalf("joining the path: %v", err)
	}
	original := fmt.Errorf("fetching %q: %w", rewritten, requestError(rewritten, refused))
	if part := passwordPart(ErrorOfRewritten(cutOff, rewritten, original).Error(), "s3cret"); part != "" {
		t.Errorf("ErrorOfRewritten() shows %q of the password in %q", part, cutOff)
	}
}

func TestNoErrorShowsAPartOfThePassword(t *testing.T) {
	passwords := []string{
		"QXZWJVKY",
		"QX/ZWJ", "QX?ZWJ", "QX#ZWJ", "QX@ZWJ", "QX:ZWJ", "QX ZWJ", "QX%ZWJ", "QX+ZWJ", "QX&ZWJ",
		"/QXZWJ", "?QXZWJ", "@QXZWJ", "//QXZWJ", "QXZWJ/..", "7319/QXZWJ", "7319?QXZWJ", "7319@QXZWJ",
		"QX\"ZWJ", "QX'ZWJ", "QX\\ZWJ", "QX\nZWJ", "QX\tZWJ", "QX\x00ZWJ", "QX\xffZWJ", "[QXZWJ]", "<QXZWJ>",
		"QXßZWJ", "→QXZWJ", "QX%2FZWJ", "QX%40ZWJ", "%51%58ZWJ", "QX%C3%9FZWJ", "QX%22ZWJ",
		"7319", "%zzQXZWJ",
	}
	shapes := []string{
		"http://user:%s@localhost:8081/x",
		"https://user:%s@[::1]:8081",
		"http://us%%7Eer:%s@localhost/x?a=1#f",
		"http://:%s@localhost",
		"http://user:%s@localhost:bad/",
		"http://user:%s@localhost:/x",
		"http://user:%s@local host/",
		"user:%s@localhost/x",
		"//user:%s@localhost/x",
		"ftp://user:%s@localhost/x",
		"http:/user:%s@localhost",
		" http://user:%s@localhost",
		"http://localhost/user:%s@users",
	}
	for _, shape := range shapes {
		for _, password := range passwords {
			raw := fmt.Sprintf(shape, password)
			texts := map[string]string{"URL": URL(raw)}
			_, parseErr := url.Parse(raw)
			for name, err := range map[string]error{"parsing": parseErr, "requesting": requestError(raw, nil)} {
				if err != nil {
					texts[name] = Error(raw, err).Error()
				}
			}
			rewritten, err := url.JoinPath(raw, "/keys")
			if err != nil {
				texts["joining"] = Error(raw, err).Error()
			} else {
				texts["fetching"] = ErrorOfRewritten(raw, rewritten, fmt.Errorf("fetching %q: %w", rewritten, requestError(rewritten, nil))).Error()
			}
			for name, text := range texts {
				if part := passwordPart(text, passwordForms(password)...); part != "" {
					t.Errorf("%s %q shows %q of the password: %s", name, raw, part, text)
				}
			}
		}
	}
}

func TestACutOffPasswordIsHidden(t *testing.T) {
	for _, password := range []string{"QXZWJVKY", "QX/ZWJ", "QX?ZWJ", "/QXZWJ", "?QXZWJ", "#QXZWJ", "73QXZWJ", "QX:ZWJ", "QX%2FZWJ", "[QXZWJ", "QXßZWJ"} {
		for _, shape := range []string{"http://user:%s", "https://user:%s", "//user:%s", "http://us%%7Eer:%s"} {
			for end := 3; end <= len(password); end++ {
				raw := fmt.Sprintf(shape, password[:end])
				texts := []string{URL(raw)}
				if err := requestError(raw, nil); err != nil {
					texts = append(texts, Error(raw, err).Error())
				}
				for _, text := range texts {
					if part := passwordPart(text, password[:end]); part != "" {
						t.Errorf("%q shows %q of the password: %s", raw, part, text)
					}
				}
			}
		}
	}
}

func TestAJoinedURLShowsNoHiddenText(t *testing.T) {
	refused := errors.New("connection refused")
	const hidden = "made-up/sample"
	for _, tt := range []struct{ raw, shown, reason string }{
		{"http://host:80/made-up/sample@host:80/..", "http://host:***@host:80/..", "connection refused"},
		{"http://host:80/made-up/sample@users/..", "http://host:***@users/..", reasonNotShown},
		{"http://host:80/made-up/@users/..", "http://host:***@users/..", reasonNotShown},
		{"http://host:80/made-up/sample@users/a/../..", "http://host:***@users/a/../..", reasonNotShown},
		{"http://host:80/made-up/sample@users/%2e%2e", "http://host:***@users/%2e%2e/keys", reasonNotShown},
		{"http://host:80/made-up/./sample@users/a", "http://host:***@users/a", reasonNotShown},
		{"http://host:80/made-up//sample@users/a", "http://host:***@users/a", reasonNotShown},
		{"http://host:80/made-up/../sample@users/a", "http://host:***@users/a", reasonNotShown},
		{"http://host:80/made-up/%2e%2e/sample@users/a", "http://host:***@users/a/keys", reasonNotShown},
		{"http://host:80?made-up/sample@users/..", "http://host:***@users/..", reasonNotShown},
		{"http://host:80#made-up/sample@users/..", "http://host:***@users/..", reasonNotShown},
		{"http://host:80/made-up/sample@users/..?a=1", "http://host:***@users/..?a=1", reasonNotShown},
		{"http://host:80/made-up/sample@users/a", "http://host:***@users/a/keys", reasonNotShown},
		{"http://user:made-up@host/..", "http://user:***@host/keys", "connection refused"},
		{"http://user:made-up@host/a/../b?c=d", "http://user:***@host/b/keys?c=d", "connection refused"},
		{"http://host:80/a/..", "http://host:80/keys", "connection refused"},
		{"http://user@host/a//b/./c", "http://user@host/a/b/c/keys", "connection refused"},
		{"http://host/a@b/..", "http://host/keys", "connection refused"},
	} {
		joined, err := url.JoinPath(tt.raw, "/keys")
		if err != nil {
			t.Fatalf("joining the path to %q: %v", tt.raw, err)
		}
		if got := URLOfRewritten(tt.raw, joined); got != tt.shown {
			t.Errorf("URLOfRewritten(%q, %q) = %q, want %q", tt.raw, joined, got, tt.shown)
		}
		failed := ErrorOfRewritten(tt.raw, joined, requestError(joined, refused))
		if got, want := failed.Error(), fmt.Sprintf("Get %q: %s", tt.shown, tt.reason); got != want {
			t.Errorf("ErrorOfRewritten(%q) = %q, want %q", tt.raw, got, want)
		}
		if part := passwordPart(failed.Error()+URLOfRewritten(tt.raw, joined), hidden); part != "" {
			t.Errorf("%q: the text shows %q of the hidden part", tt.raw, part)
		}
		if !errors.Is(failed, refused) {
			t.Errorf("%q: errors.Is doesn't find the cause", tt.raw)
		}
	}
}

func TestAnEmptyPortWithoutAPasswordIsNotHidden(t *testing.T) {
	joined, err := url.JoinPath("http://host:", "/keys")
	if err != nil {
		t.Fatalf("joining the path: %v", err)
	}
	if got := URLOfRewritten("http://host:", joined); got != joined {
		t.Errorf("URLOfRewritten() = %q, want %q", got, joined)
	}
	failed := requestError(joined, errors.New("connection refused"))
	if got := ErrorOfRewritten("http://host:", joined, failed); got != failed {
		t.Errorf("ErrorOfRewritten() = %v, want the same error", got)
	}
}
