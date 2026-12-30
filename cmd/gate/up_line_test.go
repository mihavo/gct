package main

import (
	"net"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

const upMessage = "gate server is up"

func upLines(lines []string) []string {
	var found []string
	for _, line := range lines {
		if strings.Contains(line, upMessage) {
			found = append(found, line)
		}
	}
	return found
}

func TestTheUpLineNamesTheOpenedAddresses(t *testing.T) {
	for _, withStatus := range []bool{false, true} {
		name := "without a status server"
		if withStatus {
			name = "with a status server"
		}
		t.Run(name, func(t *testing.T) {
			log := captureStatusTestLog(t)
			clients, status := watchServer(answerWith("client")), watchedServer{}
			if withStatus {
				status = watchServer(answerWith("status"))
			}

			stop, result := runBoth(t, clients, status)
			want := `level=INFO msg="gate server is up" address=` + within(t, "clients are served", clients.serving).Addr().String()
			if withStatus {
				want += " status_address=" + within(t, "the status is served", status.serving).Addr().String()
			}
			stop()
			if err := within(t, "the end after a stop", result); err != nil {
				t.Errorf("run() = %v, want nil", err)
			}

			if lines := log.lines(); len(lines) != 1 || !strings.HasSuffix(lines[0], want) {
				t.Errorf("log = %q, want one line that ends with %q", lines, want)
			}
		})
	}
}

func TestTheUpLineNamesAPortTheSystemPicked(t *testing.T) {
	surroundings := newGateSurroundings(t, answerWith("upstream"))
	p := startPortProcess(t, 0, surroundings.env(t, 0))
	p.output.waitFor(t, upMessage)

	match := regexp.MustCompile(`INFO gate server is up address=(\S+)$`).FindStringSubmatch(p.output.lines()[0])
	if match == nil {
		t.Fatalf("output is %q, want the address at the end of the first line", p.output.lines())
	}
	if _, port, err := net.SplitHostPort(match[1]); err != nil || port == "0" {
		t.Fatalf("address = %q, want one with the real port", match[1])
	}
	if got := askOnce(match[1], "/users/1", surroundings.token); got != "200 upstream" {
		t.Errorf("answer on %s = %q, want 200 upstream", match[1], got)
	}

	p.stop(t)
	code, lines := p.wait(t)
	if code != 0 || len(upLines(lines)) != 1 {
		t.Errorf("exit code = %d and output %q, want 0 and one line that the gate is up", code, lines)
	}
}

func TestAGateWithAStatusPortSaysOnceThatItIsUp(t *testing.T) {
	surroundings := newGateSurroundings(t, func(http.ResponseWriter, *http.Request) {})
	statusAddr := ""
	p := startPortProcessUntilItServes(t, func(port int) []string {
		statusPort := freePort(t)
		statusAddr = (&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: statusPort}).String()
		return withStatusBlock(t, surroundings.env(t, port), statusBlock(statusPort))
	})
	p.output.waitFor(t, upMessage)

	p.stop(t)
	code, lines := p.wait(t)

	want := "INFO gate server is up address=" + p.addr + " status_address=" + statusAddr
	if up := upLines(lines); code != 0 || len(up) != 1 || !strings.HasSuffix(up[0], want) {
		t.Errorf("exit code = %d and output %q, want 0 and one line that ends with %q", code, lines, want)
	}
}
