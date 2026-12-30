package checker

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode"
)

func requireOneLinePerTarget(t *testing.T, results []Result, want ...string) {
	t.Helper()
	colors := strings.NewReplacer(ansiReset, "", ansiBold, "", ansiDim, "", ansiRed, "", ansiGreen, "")
	for _, color := range []bool{false, true} {
		var table bytes.Buffer
		if err := presentResults(&table, results, time.Now(), color); err != nil {
			t.Fatalf("presentResults: %v", err)
		}
		lines := strings.Split(strings.TrimSuffix(table.String(), "\n"), "\n")
		if len(lines) != len(want)+3 {
			t.Fatalf("table has %d lines, want %d:\n%q", len(lines), len(want)+3, table.String())
		}
		for i, line := range lines {
			if color {
				line = colors.Replace(line)
			}
			if strings.ContainsFunc(line, unicode.IsControl) {
				t.Errorf("line has a control character: %q", line)
			}
			if i >= 2 && i-2 < len(want) && line != want[i-2] {
				t.Errorf("row %d = %q, want %q", i-1, line, want[i-2])
			}
		}
	}
}

func TestAnErrorTextStaysOnTheLineOfItsTarget(t *testing.T) {
	tests := []struct {
		name, text, want string
	}{
		{"plain", "connection refused", "connection refused"},
		{"other languages", "σφάλμα 失敗", "σφάλμα 失敗"},
		{"line break", "one\ntwo", "one two"},
		{"line break at the end", "one\n", "one "},
		{"only line breaks", "\n\n\n", "   "},
		{"carriage return and line break", "one\r\ntwo", "one  two"},
		{"form feed", "one\ftwo", "one two"},
		{"tab", "one\ttwo", "one two"},
		{"vertical tab", "one\vtwo", "one two"},
		{"escape character", "one\x1b[2Jtwo", "one [2Jtwo"},
		{"control character above ASCII", "one\u0085two", "one two"},
		{"invalid UTF-8", "one\xfftwo", "one\ufffdtwo"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireOneLinePerTarget(t, []Result{
				{targetName: "a", errorData: errors.New(tt.text)},
				{targetName: "b", errorData: errors.New(tt.text)},
				{targetName: "c", statusCode: 200, expectedStatus: 200, outcome: OutcomeOK},
			},
				"a       -       0         ERROR   0s        "+tt.want,
				"b       -       0         ERROR   0s        "+tt.want,
				"c       200     200       OK      0s        ",
			)
		})
	}
}

func TestACertificateNameWithALineBreakKeepsTheTableWhole(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generating a key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		DNSNames:     []string{"one\ntwo"},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("creating a certificate: %v", err)
	}
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	srv.StartTLS()
	t.Cleanup(srv.Close)

	target := Target{Name: "a", URL: srv.URL, ExpectedStatus: 200}
	c := newTestChecker(t, 1, 5*time.Second, target)
	trust(t, c, srv)
	c.client.Transport.(*http.Transport).TLSClientConfig.ServerName = "localhost"
	startWorkers(t, c, 1)
	send(t, c, target)
	result := receive(t, c, 5*time.Second)
	if result.errorData == nil || !strings.Contains(result.errorData.Error(), "one\ntwo") {
		t.Fatalf("error = %v, want one with the certificate's name", result.errorData)
	}
	result.duration = 0

	requireOneLinePerTarget(t, []Result{result},
		"a       -       200       ERROR   0s        "+strings.ReplaceAll(result.errorData.Error(), "\n", " "))
}
