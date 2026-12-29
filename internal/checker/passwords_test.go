package checker

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

const reasonNotShown = "reason not shown, because it can hold a part of the password (percent-encode special characters in it)"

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

func closedAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listening: %v", err)
	}
	defer l.Close()
	return l.Addr().String()
}

func tableRow(t *testing.T, result Result) []string {
	t.Helper()
	var table bytes.Buffer
	if err := presentResults(&table, []Result{result}, time.Now(), false); err != nil {
		t.Fatalf("printing the table: %v", err)
	}
	lines := strings.Split(table.String(), "\n")
	if len(lines) != 5 {
		t.Fatalf("the table has %d lines, want 5:\n%s", len(lines), table.String())
	}
	fields := strings.Fields(lines[2])
	if len(fields) < 5 {
		t.Fatalf("row %q has too few columns", lines[2])
	}
	return append(fields[:4:4], strings.Join(fields[5:], " "))
}

func TestTheTableHasNoPassword(t *testing.T) {
	dead := closedAddress(t)
	slow := strings.TrimPrefix(blockingServer(t).URL, "http://")
	aborting := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	t.Cleanup(aborting.Close)
	broken := strings.TrimPrefix(aborting.URL, "http://")
	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/moved") {
			panic(http.ErrAbortHandler)
		}
		http.Redirect(w, r, "moved", http.StatusFound)
	}))
	t.Cleanup(redirecting.Close)
	moved := strings.TrimPrefix(redirecting.URL, "http://")
	const deadline = "context deadline exceeded"

	tests := []struct{ name, url, result, want string }{
		{"wrong port", "http://user:s3cret@host:bad/", "INVALID", `parse "http://user:***@host:***": invalid port ":***" after host`},
		{"slash in the password", "http://user:s3/cret@host/", "INVALID", `parse "http://user:***@host/": ` + reasonNotShown},
		{"cut off by YAML", "http://user:s3", "INVALID", `parse "http://user:***": invalid port ":***" after host`},
		{"control character in the password", "http://user:s3\ncret@host", "INVALID", `parse "http://user:***@host": ` + reasonNotShown},
		{"invalid without a password", "http://local host/", "INVALID", `parse "http://local host/": invalid character " " in host name`},
		{"no scheme", "user:s3cret@host/x", "ERROR", `Get "user:***@host/x": unsupported protocol scheme "user"`},
		{"no scheme and no password", "localhost/x", "ERROR", `Get "localhost/x": unsupported protocol scheme ""`},
		{"no answer", "http://user:s3cret@" + broken + "/x", "ERROR", `Get "http://user:***@` + broken + `/x": EOF`},
		{"no answer after a redirect", "http://user:s3cret@" + moved + "/x", "ERROR", `Get "http://user:***@` + moved + `/moved": EOF`},
		{"no answer after a redirect, looks like a password", "http://" + moved + "/made-up/sample@" + moved, "ERROR", `Get "http://127.0.0.1:***@` + moved + `": EOF`},
		{"no answer after a redirect, another host", "http://" + moved + "/made-up/sample@users/a", "ERROR", `Get "http://127.0.0.1:***@users/a": ` + reasonNotShown},
		{"no answer after a redirect, hidden query", "http://" + moved + "?made-up@" + moved, "ERROR", `Get "http://127.0.0.1:***@` + moved + `": EOF`},
		{"no answer after a redirect, hidden fragment", "http://" + moved + "#made-up@" + moved, "ERROR", `Get "http://127.0.0.1:***@` + moved + `": EOF`},
		{"no answer after a redirect without a password", "http://" + moved + "/a/x", "ERROR", `Get "http://` + moved + `/a/moved": EOF`},
		{"another scheme with a user", "ftp://user@host/x", "ERROR", `Get "ftp:***@host/x": unsupported protocol scheme "ftp"`},
		{"another scheme with a password", "ftp://user:s3cret@host/x", "ERROR", `Get "ftp:***@host/x": unsupported protocol scheme "ftp"`},
		{"another scheme without a user", "ftp://host/x", "ERROR", `Get "ftp://host/x": unsupported protocol scheme "ftp"`},
		{"IPv6 host without its bracket", "http://[::1/x", "INVALID", `parse "http://[:***": missing ']' in host`},
		{"timeout", "http://user:s3cret@" + slow + "/x", "TIMEOUT", `Get "http://user:***@` + slow + `/x": ` + deadline},
		{"timeout, looks like a password", "http://" + slow + "/s3cret@users", "TIMEOUT", `Get "http://127.0.0.1:***@users": ` + reasonNotShown},
		{"timeout without a password", "http://" + slow + "/x", "TIMEOUT", `Get "http://` + slow + `/x": ` + deadline},
		{"unreachable", "http://user:s3cret@" + dead + "/x", "UNREACHABLE", `Get "http://user:***@` + dead + `/x": dial tcp ` + dead + ": connect: connection refused"},
		{"unreachable, encoded password", "http://user:s3%2Fcret%22@" + dead + "/x", "UNREACHABLE", `Get "http://user:***@` + dead + `/x": dial tcp ` + dead + ": connect: connection refused"},
		{"unreachable, looks like a password", "http://" + dead + "/s3cret@users", "UNREACHABLE", `Get "http://127.0.0.1:***@users": ` + reasonNotShown},
		{"unreachable without a password", "http://" + dead + "/x?a=1", "UNREACHABLE", `Get "http://` + dead + `/x?a=1": dial tcp ` + dead + ": connect: connection refused"},
	}
	patient := newTestChecker(t, 1, 5*time.Second, Target{Name: "orders", URL: "http://localhost"})
	startWorkers(t, patient, 1)
	hasty := newTestChecker(t, 1, 250*time.Millisecond, Target{Name: "orders", URL: "http://localhost"})
	startWorkers(t, hasty, 1)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := patient
			if tt.result == "TIMEOUT" {
				c = hasty
			}
			send(t, c, Target{Name: "orders", URL: tt.url, ExpectedStatus: http.StatusOK})
			row := tableRow(t, receive(t, c, 5*time.Second))
			want := []string{"orders", "-", "200", tt.result, tt.want}
			for i := range want {
				if row[i] != want[i] {
					t.Errorf("column %d of the row = %q, want %q", i, row[i], want[i])
				}
			}
			if part := passwordPart(strings.Join(row, " "), "s3cret", "s3%2Fcret%22", `s3/cret"`, "made-up/sample"); part != "" {
				t.Errorf("the row shows %q of the password: %q", part, row)
			}
		})
	}
}

func TestTheTableKeepsTheCauseOfAnError(t *testing.T) {
	dead := closedAddress(t)
	c := newTestChecker(t, 1, 5*time.Second, Target{Name: "orders", URL: "http://localhost"})
	startWorkers(t, c, 1)
	for _, location := range []string{"http://user:s3cret@" + dead, "http://" + dead + "/s3cret@users"} {
		send(t, c, Target{Name: "orders", URL: location})
		result := receive(t, c, 5*time.Second)
		if opErr, ok := errors.AsType[*net.OpError](result.errorData); !ok || opErr.Op != "dial" {
			t.Errorf("%q: errors.As finds no dial error in %v", location, result.errorData)
		}
		if _, ok := errors.AsType[*url.Error](result.errorData); !ok {
			t.Errorf("%q: errors.As finds no *url.Error in %v", location, result.errorData)
		}
		if errors.Is(result.errorData, context.DeadlineExceeded) {
			t.Errorf("%q: errors.Is finds a deadline in %v", location, result.errorData)
		}
	}
}

func TestATargetProbeSendsThePasswordFromTheConfig(t *testing.T) {
	logins := make(chan [2]string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		user, password, _ := r.BasicAuth()
		logins <- [2]string{user, password}
	}))
	t.Cleanup(srv.Close)
	target := Target{Name: "orders", URL: "http://us%40er:s3%2Fcret%3A@" + strings.TrimPrefix(srv.URL, "http://"), ExpectedStatus: http.StatusOK}
	c := newTestChecker(t, 1, 5*time.Second, target)
	startWorkers(t, c, 1)
	send(t, c, target)
	if result := receive(t, c, 5*time.Second); result.outcome != OutcomeOK {
		t.Fatalf("result = %v with %v, want OK", result.outcome, result.errorData)
	}
	if got, want := <-logins, [2]string{"us@er", "s3/cret:"}; got != want {
		t.Errorf("the target got %q, want %q", got, want)
	}
}
