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

var httpScheme = regexp.MustCompile(`^(?i:https?)://`)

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
	start, end, ok := passwordSpan(raw)
	if !ok {
		return raw
	}
	return raw[:start] + mask + raw[end:]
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

	urls := []string{raw, parsed.String()}
	urlErr, isURLErr := errors.AsType[*url.Error](err)
	if isURLErr {
		urls = append(urls, urlErr.URL)
	}

	_, hasPassword := parsed.User.Password()
	hostIsHidden := hasPassword && (safeErr != nil || safeParsed.Host != parsed.Host)
	if hostIsHidden || isURLErr && urlErr.Op == "parse" {
		if isURLErr {
			return &hiddenError{text: fmt.Sprintf("%s %q: %s", urlErr.Op, URL(urlErr.URL), hiddenReason), err: err}
		}
		return &hiddenError{text: hiddenReason, err: err}
	}

	text := err.Error()
	if host, ok := strings.CutSuffix(parsed.Host, ":"); ok {
		requested := *parsed
		requested.Host = host
		text = replace(text, requested.String(), safe)
	}
	text = hidePasswords(text, urls)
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
	start := from + colon + 1
	end := strings.LastIndex(raw, "@")
	return start, end, start < end
}

func parseReason(err error) string {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		return urlErr.Err.Error()
	}
	return hiddenReason
}

func hidePasswords(text string, urls []string) string {
	var passwords []string
	for _, raw := range urls {
		if start, end, ok := passwordSpan(raw); ok {
			passwords = append(passwords, raw[start:end])
		}
	}
	slices.SortFunc(passwords, func(a, b string) int {
		return cmp.Compare(len(b), len(a))
	})
	for _, password := range passwords {
		text = replace(text, ":"+password+"@", ":"+mask+"@")
	}
	return text
}

func replace(text, old, shown string) string {
	text = strings.ReplaceAll(text, old, shown)
	quoted := strconv.Quote(old)
	return strings.ReplaceAll(text, quoted[1:len(quoted)-1], shown)
}
