package redact

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	mask         = "***"
	hiddenReason = "reason not shown, because it can hold a part of the password (percent-encode special characters in it)"
)

var (
	httpScheme     = regexp.MustCompile(`^(?i:https?)://`)
	anyScheme      = regexp.MustCompile(`^(?i:[a-z][a-z0-9+.-]*:)?//`)
	mistypedScheme = regexp.MustCompile(`^(?is:.{0,2}h.?t.?t.?p.?s?.?:.?/.?/?)`)
)

type hiddenError struct {
	text string
	err  error
}

func (e *hiddenError) Error() string {
	return e.text
}

func (e *hiddenError) Unwrap() error {
	return e.err
}

func URL(raw string) string {
	if start, end, ok := passwordSpan(raw); ok {
		raw = raw[:start] + mask + raw[end:]
	}
	if start, ok := invalidPort(raw); ok {
		raw = raw[:start] + mask
	}
	return raw
}

func Error(raw string, err error) error {
	safe := URL(raw)
	if err == nil || safe == raw {
		return err
	}
	parsed, parseErr := url.Parse(raw)
	safeParsed, safeErr := url.Parse(safe)
	if parseErr != nil {
		return &hiddenError{text: fmt.Sprintf("parse %q: %s", safe, parseReason(safeErr)), err: err}
	}

	urlErr, isURLErr := errors.AsType[*url.Error](err)
	hostIsHidden := safeErr != nil || safeParsed.Host != parsed.Host
	if hostIsHidden || isURLErr && urlErr.Op == "parse" {
		if isURLErr {
			return &hiddenError{text: fmt.Sprintf("%s %q: %s", urlErr.Op, safe, hiddenReason), err: err}
		}
		return &hiddenError{text: hiddenReason, err: err}
	}

	urls := []string{raw, parsed.String()}
	if isURLErr {
		urls = append(urls, urlErr.URL)
	}
	text := hidePasswords(err.Error(), urls)
	if text == err.Error() {
		return err
	}
	return &hiddenError{text: text, err: err}
}

func passwordSpan(raw string) (int, int, bool) {
	from := len(httpScheme.FindString(raw))
	colon := strings.Index(raw[from:], ":")
	if colon < 0 {
		return 0, 0, false
	}
	start, end := from+colon+1, strings.LastIndex(raw, "@")
	return start, end, start < end
}

func invalidPort(raw string) (int, bool) {
	from := len(anyScheme.FindString(raw))
	if from == 0 {
		from = len(mistypedScheme.FindString(raw))
	}
	authority := raw[from:]
	if i := strings.IndexAny(authority, "/?#"); i >= 0 {
		authority = authority[:i]
	}
	if i := strings.LastIndex(authority, "@"); i >= 0 {
		from += i + 1
		authority = authority[i+1:]
	}
	if i := strings.LastIndex(authority, "]"); i >= 0 && strings.HasPrefix(authority, "[") {
		from += i + 1
		authority = authority[i+1:]
		if authority != "" && authority[0] != ':' {
			return from, true
		}
	}
	_, port, _ := strings.Cut(authority, ":")
	if strings.Trim(port, "0123456789") == "" {
		return 0, false
	}
	return from + len(authority) - len(port), true
}

func parseReason(err error) string {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		return urlErr.Err.Error()
	}
	return hiddenReason
}

func hidePasswords(text string, urls []string) string {
	slices.SortFunc(urls, func(a, b string) int {
		return cmp.Compare(len(b), len(a))
	})
	for _, raw := range urls {
		text = replace(text, raw, URL(raw))
	}
	for _, raw := range urls {
		if start, end, ok := passwordSpan(raw); ok {
			text = replace(text, ":"+raw[start:end]+"@", ":"+mask+"@")
		}
	}
	return text
}

func replace(text, old, shown string) string {
	text = strings.ReplaceAll(text, old, shown)
	quoted := strconv.Quote(old)
	return strings.ReplaceAll(text, quoted[1:len(quoted)-1], shown)
}
