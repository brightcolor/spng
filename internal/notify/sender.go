package notify

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/brightcolor/spng/internal/probe"
	"github.com/nicholas-fedor/shoutrrr/pkg/router"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Sender delivers a message to a service address. It exists so tests can replace the real services.
type Sender interface {
	// Validate checks that the address names a supported service and is complete, without sending anything.
	Validate(rawURL string) error
	// Send delivers one message. The title is shown by services that have a title or subject.
	Send(ctx context.Context, rawURL, title, message string) error
	// Schemes lists the supported services.
	Schemes() []string
}

// Shoutrrr is the Sender that uses the Shoutrrr library, which knows many messaging and mail services.
type Shoutrrr struct {
	// Denied returns the networks no message may be sent into (setting notify.denied_networks). The address of every
	// single connection is checked, so a name that resolves into such a network and a redirect are covered as well.
	// Nil denies nothing.
	Denied func() []string
}

// Validate creates the service from the address, which checks every part of it.
func (Shoutrrr) Validate(rawURL string) error {
	r, err := router.NewWithOptions(nil, types.SenderOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	return r.AddService(rawURL)
}

// Send delivers the message through the service named by the address.
func (s Shoutrrr) Send(ctx context.Context, rawURL, title, message string) error {
	var guard probe.Guard
	if s.Denied != nil {
		var err error
		if guard, err = NetworkGuard(s.Denied()); err != nil {
			return err
		}
	}
	client, dial := guardedClient(rawURL, guard)
	defer client.CloseIdleConnections()
	r, err := router.NewWithOptions(nil, types.SenderOptions{HTTPClient: client, DialContext: dial})
	if err != nil {
		return err
	}
	if err := r.AddService(rawURL); err != nil {
		return err
	}
	// The message has been sent or has failed by the time Close runs, so a failure to close changes nothing.
	defer func() { _ = r.Close() }()
	if errs := r.SendContext(ctx, message, &types.Params{"title": title}); len(errs) > 0 {
		return errs[0]
	}
	return nil
}

// Schemes lists the supported services, for example ntfy and telegram.
func (Shoutrrr) Schemes() []string { return router.SupportedSchemas() }

// SchemeOf returns the service of an address: the text before "://", without any "+" part ("generic+https" gives
// "generic"). It returns "" when the address has no scheme.
func SchemeOf(rawURL string) string {
	i := strings.Index(rawURL, "://")
	if i <= 0 {
		return ""
	}
	s := strings.ToLower(rawURL[:i])
	if j := strings.Index(s, "+"); j > 0 {
		s = s[:j]
	}
	return s
}

// Describe returns the address with everything secret removed: the service and nothing else.
func Describe(rawURL string) string {
	s := SchemeOf(rawURL)
	if s == "" {
		return ""
	}
	return s + "://…"
}

// secrets returns the parts of an address that must not appear in a message: the user name, the password, the
// path pieces and the values of the query, longest first. Short pieces such as "587" or "to" are left out, because
// they would blank harmless text.
func secrets(rawURL string) []string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var parts []string
	add := func(p string) {
		if len(p) < minSecretLength {
			return
		}
		for _, form := range []string{p, url.QueryEscape(p), url.PathEscape(p)} {
			if !seen[form] {
				seen[form] = true
				parts = append(parts, form)
			}
		}
	}
	if u.User != nil {
		add(u.User.Username())
		if pw, ok := u.User.Password(); ok {
			add(pw)
		}
	}
	for _, seg := range strings.Split(u.Path, "/") {
		add(seg)
	}
	for _, vals := range u.Query() {
		for _, v := range vals {
			add(v)
		}
	}
	sort.Slice(parts, func(i, j int) bool { return len(parts[i]) > len(parts[j]) })
	return parts
}

const (
	// minSecretLength is the shortest piece of an address that is treated as secret when messages are cleaned.
	minSecretLength = 4
	// maxWordLength is the longest piece of letters alone that counts as an ordinary word; anything longer looks
	// like a token.
	maxWordLength = 15
	mask          = "•••"
)

// Redact removes the secret parts of the address from text, for example an error message of the library that
// quotes the request address with a token inside. A piece that is an ordinary word, such as the user name "mail", is
// removed where it stands alone, so that "mailbox" stays readable; every other piece is removed wherever it appears.
func Redact(text, rawURL string) string {
	for _, p := range secrets(rawURL) {
		if isWord(p) {
			text = replaceWord(text, p)
		} else {
			text = strings.ReplaceAll(text, p, mask)
		}
	}
	return text
}

func isWord(p string) bool {
	return len(p) <= maxWordLength && strings.IndexFunc(p, func(r rune) bool { return !unicode.IsLetter(r) }) < 0
}

// replaceWord masks word where no letter or digit touches it.
func replaceWord(text, word string) string {
	var b strings.Builder
	touches := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	for {
		i := strings.Index(text, word)
		if i < 0 {
			b.WriteString(text)
			return b.String()
		}
		end := i + len(word)
		before, _ := utf8.DecodeLastRuneInString(b.String() + text[:i])
		after, _ := utf8.DecodeRuneInString(text[end:])
		b.WriteString(text[:i])
		if (i > 0 || b.Len() > 0) && touches(before) || end < len(text) && touches(after) {
			b.WriteString(word)
		} else {
			b.WriteString(mask)
		}
		text = text[end:]
	}
}
