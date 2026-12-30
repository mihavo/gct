package checker

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mihavo/gct/internal/config"
)

func isControlCharacter(r rune) bool {
	return r <= 0x1f || r >= 0x7f && r <= 0x9f
}

func TestOnlyControlCharactersAreRefusedInANameWhereverTheyStand(t *testing.T) {
	for r := rune(0); r <= 0xff; r++ {
		for _, name := range []string{string(r) + "b", "b" + string(r) + "c", "b" + string(r)} {
			_, err := NewChecker(config.CheckerConfig{
				Interval: time.Second,
				Timeout:  time.Second,
				Workers:  1,
				Targets:  []Target{{Name: "first", URL: "http://localhost/a"}, {Name: name, URL: "http://localhost/b"}},
			})
			got, want := "", ""
			if err != nil {
				got = err.Error()
			}
			if isControlCharacter(r) {
				want = fmt.Sprintf("target 2: name %q must not contain control characters", name)
			}
			if got != want {
				t.Errorf("name %q: error = %q, want %q", name, got, want)
			}
		}
	}
}

func TestNamesWithJoinedCharactersAreServedAsTheyAre(t *testing.T) {
	var targets []Target
	for _, name := range []string{"cafe\u0301", "\U0001F469\u200d\U0001F4BB", "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645", "\u0939\u093f\u0928\u094d\u0926\u0940"} {
		targets = append(targets, Target{Name: name, URL: "http://localhost"})
	}
	readHealth(t, newHealthChecker(t, 1, targets...))
}

func TestNoCharacterInAnErrorReachesTheNextRow(t *testing.T) {
	shown := map[string]string{}
	for b := range 0x100 {
		text := string([]byte{byte(b)})
		switch {
		case b >= 0x80:
			shown[text] = "\ufffd"
		case isControlCharacter(rune(b)):
			shown[text] = " "
		default:
			shown[text] = text
		}
	}
	for r := rune(0x80); r <= 0x9f; r++ {
		shown[string(r)] = " "
	}

	for text, want := range shown {
		var table bytes.Buffer
		err := presentResults(&table, []Result{
			{targetName: "a", errorData: errors.New("one" + text + "two" + text)},
			{targetName: "b", errorData: errors.New("three")},
		}, time.Now(), false)
		if err != nil {
			t.Fatalf("error text with %q: %v", text, err)
		}
		_, got, _ := strings.Cut(table.String(), "\n")
		wantTable := "TARGET  STATUS  EXPECTED  RESULT  DURATION  ERROR\n" +
			"a       -       0         ERROR   0s        one" + want + "two" + want + "\n" +
			"b       -       0         ERROR   0s        three\n" +
			"2 targets, 0 ok, 2 not ok\n"
		if got != wantTable {
			t.Errorf("error text with %q: the table is\n%q\nwant\n%q", text, got, wantTable)
		}
	}
}

func TestEachRowKeepsItsColorAndTheRedrawItsHeightWithLineBreaksInErrors(t *testing.T) {
	broken := errors.New("one\n\n\ttwo\f\x1b[2J\xff")
	const shown = "one   two  [2J\ufffd"
	results := []Result{
		{targetName: "g", outcome: OutcomePending},
		{targetName: "c", outcome: OutcomeUnreachable, errorData: broken},
		{targetName: "a", outcome: OutcomeUnknownError, errorData: broken},
		{targetName: "f", outcome: OutcomeInvalid, errorData: broken},
		{targetName: "b", outcome: OutcomeOK, statusCode: 200},
		{targetName: "e", outcome: OutcomeFail, statusCode: 503},
		{targetName: "d", outcome: OutcomeTimeout, errorData: broken},
	}
	want := strings.Join([]string{
		"\x1b[1mTARGET  STATUS  EXPECTED  RESULT       DURATION  ERROR\x1b[0m",
		"\x1b[1m\x1b[31ma       -       0         ERROR        0s        " + shown + "\x1b[0m",
		"\x1b[32mb       200     0         OK           0s        \x1b[0m",
		"\x1b[35mc       -       0         UNREACHABLE  0s        " + shown + "\x1b[0m",
		"\x1b[33md       -       0         TIMEOUT      0s        " + shown + "\x1b[0m",
		"\x1b[31me       503     0         FAIL         0s        \x1b[0m",
		"\x1b[36mf       -       0         INVALID      0s        " + shown + "\x1b[0m",
		"\x1b[2mg       -       0         PENDING      0s        \x1b[0m",
		"\x1b[31m7 targets, 1 ok, 6 not ok\x1b[0m",
		"",
	}, "\n")

	var screen bytes.Buffer
	table := &tableWriter{w: &screen, tty: true}
	for _, move := range []string{"", "\x1b[10A\x1b[J"} {
		screen.Reset()
		if err := table.render(results); err != nil {
			t.Fatalf("render: %v", err)
		}
		drawn, ok := strings.CutPrefix(screen.String(), move+"\x1b[2mround at ")
		if !ok {
			t.Fatalf("the output is %q, want it to start with %q and the time", screen.String(), move)
		}
		if _, got, _ := strings.Cut(drawn, "\n"); got != want {
			t.Errorf("the table is\n%q\nwant\n%q", got, want)
		}
	}
}
