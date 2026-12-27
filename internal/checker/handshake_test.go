package checker

import (
	"io"
	"net"
	"testing"
	"time"
)

func TestStuckHandshakeConnectionClosesWithItsProbe(t *testing.T) {
	tests := []struct {
		name    string
		timeout time.Duration
		cut     bool
	}{
		{"checker stops", 30 * time.Second, true},
		{"probe times out", 200 * time.Millisecond, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { ln.Close() })
			accepted := make(chan struct{})
			closed := make(chan struct{})
			go func() {
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				close(accepted)
				io.Copy(io.Discard, conn)
				close(closed)
			}()
			target := Target{Name: "a", URL: "https://" + ln.Addr().String(), ExpectedStatus: 200}
			c := newHealthChecker(t, 1, target)
			c.Config.Timeout = tt.timeout
			if tt.cut {
				stop := startSchedule(t, c)
				<-accepted
				stop()
			} else {
				startWorkers(t, c, 1)
				send(t, c, target)
				if r := receive(t, c, 3*time.Second); r.outcome != OutcomeTimeout {
					t.Fatalf("outcome = %s, want TIMEOUT", r.outcome)
				}
			}
			ended := time.Now()
			select {
			case <-closed:
			case <-time.After(2 * time.Second):
				<-closed
				t.Fatalf("the connection stayed open for %s after the probe ended", time.Since(ended).Round(time.Millisecond))
			}
		})
	}
}
