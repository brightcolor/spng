package notify

import (
	"context"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"github.com/brightcolor/spng/internal/apperr"
)

// httpStatus finds the status a service answered with in an error of the library.
var httpStatus = regexp.MustCompile(`(?i)status(?: code)?[^0-9]{0,12}([1-5][0-9]{2})\b`)

// mailAuth finds the answers of a mail server to a wrong sign-in.
var mailAuth = regexp.MustCompile(`\b53[0458]\b`)

// Explain turns an error of the library into a sentence that names the service, the cause and the next step. The
// technical text is left to Detail.
func Explain(rawURL string, err error) string {
	service := SchemeOf(rawURL)
	if service == "" {
		service = "The service"
	}
	var own *apperr.Error
	if errors.As(err, &own) {
		return own.Error()
	}
	text := err.Error()
	lower := strings.ToLower(text)
	has := func(parts ...string) bool {
		for _, p := range parts {
			if strings.Contains(lower, p) {
				return true
			}
		}
		return false
	}
	var name *net.DNSError
	var slow net.Error
	switch {
	case errors.As(err, &name) && !name.IsTimeout, has("no such host"):
		return service + " could not be reached: the name of its server could not be found. Check the server name in the address, and that this machine can resolve names."
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &slow) && slow.Timeout(), has("i/o timeout", "deadline exceeded"):
		return service + " did not answer in time. Check the server name and port in the address, and that no firewall blocks the connection."
	case errors.Is(err, syscall.ECONNREFUSED), has("connection refused", "actively refused"):
		return service + " refused the connection: nothing listens at this address and port. Check the port in the address, and that the service runs."
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH), has("no route to host", "network is unreachable", "unreachable network", "unreachable host"):
		return service + " could not be reached: this machine has no route to its server. Check the network connection of this machine."
	case has("gave http response to https client", "first record does not look like a tls handshake"):
		return service + " answered without encryption, but the address asks for an encrypted connection. Check the port, or use the form of the address for plain HTTP."
	case has("x509:", "certificate"):
		return service + " has a certificate this machine does not trust. Check the server name in the address and that the certificate is valid."
	case service == "smtp" && (has("auth") && mailAuth.MatchString(text) || has("username and password not accepted")):
		return service + " refused the sign-in. Check the user name and the password in the address."
	}
	if m := httpStatus.FindStringSubmatch(text); m != nil {
		status, _ := strconv.Atoi(m[1])
		switch {
		case status == 401 || status == 403:
			return fmt.Sprintf("%s refused the sign-in (status %d). Check the token, or the user name and password, in the address.", service, status)
		case status == 404 || status == 410:
			return fmt.Sprintf("%s does not know this address (status %d). Check the topic, the token or the path in the address.", service, status)
		case status == 429:
			return service + " received too many messages in a short time (status 429). The message is tried again later."
		case status >= 500:
			return fmt.Sprintf("%s has a problem of its own (status %d). Try again later, or look at the log of the service.", service, status)
		case status >= 400:
			return fmt.Sprintf("%s refused the message (status %d). Check the address; the details hold the answer of the service.", service, status)
		}
	}
	return fmt.Sprintf("The message could not be delivered to %s. The details hold the answer of the service.", strings.TrimPrefix(service, "The "))
}

// Detail is the technical text of an error without the secret parts of the address, for the person who looks deeper.
func Detail(rawURL string, err error) string {
	return strings.TrimSpace(Redact(err.Error(), rawURL))
}
