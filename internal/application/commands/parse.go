package commands

import (
	"errors"
	"strings"

	"github.com/akane-bot/akane/internal/domain/command"
)

// DefaultPrefix is used when configuration does not set one.
const DefaultPrefix = "!"

// Parsed is a command name plus its arguments.
type Parsed struct {
	Name string
	Args []string
}

// Parse splits body into a command name and quoted arguments.
//
// Rules: body must start with prefix; whitespace separates arguments; double or
// single quotes group text and may be escaped with a backslash.
func Parse(prefix, body string) (Parsed, error) {
	if prefix == "" {
		prefix = DefaultPrefix
	}
	if !strings.HasPrefix(body, prefix) {
		return Parsed{}, command.ErrNotCommand
	}
	rest := strings.TrimPrefix(body, prefix)

	fields, err := split(rest)
	if err != nil {
		return Parsed{}, err
	}
	if len(fields) == 0 {
		return Parsed{}, command.ErrEmptyCommand
	}
	return Parsed{Name: strings.ToLower(fields[0]), Args: fields[1:]}, nil
}

func split(s string) ([]string, error) {
	var (
		fields  []string
		cur     strings.Builder
		have    bool
		quote   rune
		escaped bool
	)
	flush := func() {
		if have {
			fields = append(fields, cur.String())
			cur.Reset()
			have = false
		}
	}

	for _, r := range s {
		switch {
		case escaped:
			cur.WriteRune(r)
			have = true
			escaped = false
		case r == '\\':
			escaped = true
			have = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			have = true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			flush()
		default:
			cur.WriteRune(r)
			have = true
		}
	}

	if escaped {
		return nil, command.ErrBadEscape
	}
	if quote != 0 {
		return nil, command.ErrUnterminatedQuote
	}
	flush()
	return fields, nil
}

// usageError carries a command usage string alongside ErrUsage.
type usageError struct {
	usage string
}

func (u usageError) Error() string        { return "usage: " + u.usage }
func (u usageError) Is(target error) bool { return target == command.ErrUsage }

// Usage returns a usage error carrying the command's usage string.
func Usage(usage string) error { return usageError{usage: usage} }

// UsageOf extracts the usage string from a Usage error, if present.
func UsageOf(err error) (string, bool) {
	var u usageError
	if errors.As(err, &u) {
		return u.usage, true
	}
	return "", false
}
