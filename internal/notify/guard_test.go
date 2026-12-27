package notify

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"syscall"
	"testing"

	"github.com/brightcolor/spng/internal/config"
)

func webhook(server *httptest.Server) string {
	return "generic+http://" + strings.TrimPrefix(server.URL, "http://") + "/hook"
}

func TestAChannelIntoADeniedNetworkIsRefused(t *testing.T) {
	f := newFixture(t, nil)
	for _, raw := range []string{"ntfy://127.0.0.1:8080/hook", "ntfy://169.254.169.254/latest", "smtp://u:p@[::1]:25/?from=a@example.org&to=b@example.org"} {
		_, err := f.svc.Save(context.Background(), 0, ChannelInput{URL: str(raw)})
		if err == nil || !strings.Contains(err.Error(), "notify.denied_networks") {
			t.Errorf("Save(%s) = %v, want a refusal that names the setting", raw, err)
		}
		if _, err := f.svc.Test(context.Background(), 0, raw); err == nil || !strings.Contains(err.Error(), "notify.denied_networks") {
			t.Errorf("Test(%s) = %v, want a refusal", raw, err)
		}
	}
	if f.fs.count() != 0 {
		t.Error("nothing may be sent into a denied network")
	}
	open := newFixture(t, map[string]string{"notify.denied_networks": "192.0.2.0/24"})
	if _, err := open.svc.Save(context.Background(), 0, ChannelInput{URL: str("ntfy://127.0.0.1/topic")}); err != nil {
		t.Errorf("a network that the setting leaves out is allowed: %v", err)
	}
}

func TestTheSenderRefusesADeniedNetworkWhenItConnects(t *testing.T) {
	asked := 0
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked++ }))
	defer target.Close()
	denied := []string{"127.0.0.0/8", "::1/128"}
	sender := Shoutrrr{Denied: func() []string { return denied }}
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(target.URL, "http://"))
	for _, raw := range []string{webhook(target), "generic+http://localhost:" + port + "/hook", "smtp://127.0.0.1:" + port + "/?from=a@example.org&to=b@example.org&encryption=None&auth=None"} {
		err := sender.Send(context.Background(), raw, "t", "m")
		if err == nil || !strings.Contains(Explain(raw, err), "notify.denied_networks") {
			t.Errorf("Send(%s) = %v, want a refusal", raw, err)
		}
	}
	if asked != 0 {
		t.Errorf("the server was asked %d times", asked)
	}
	denied = nil
	if err := sender.Send(context.Background(), webhook(target), "t", "m"); err != nil || asked != 1 {
		t.Errorf("without the network in the list the message arrives: %v, asked %d", err, asked)
	}
}

func TestARedirectIntoADeniedNetworkIsRefused(t *testing.T) {
	asked := false
	inner := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked = true }))
	defer inner.Close()
	ln, err := net.Listen("tcp", "127.0.0.2:0")
	if err != nil {
		t.Skip("this system has only one loopback address")
	}
	outer := httptest.NewUnstartedServer(http.RedirectHandler(inner.URL, http.StatusTemporaryRedirect))
	outer.Listener.Close()
	outer.Listener = ln
	outer.Start()
	defer outer.Close()
	sender := Shoutrrr{Denied: func() []string { return []string{"127.0.0.1/32"} }}
	if err := sender.Send(context.Background(), webhook(outer), "t", "m"); err == nil || asked {
		t.Errorf("a redirect must not lead into a denied network: %v, asked %v", err, asked)
	}
}

func TestDefaultsForNotificationsDenyWhatChecksDeny(t *testing.T) {
	target, _ := config.Lookup("target.denied_networks")
	own, ok := config.Lookup("notify.denied_networks")
	if !ok || own.Default != target.Default {
		t.Errorf("notify.denied_networks = %q, want the default of target.denied_networks", own.Default)
	}
}

func TestExplainNamesTheCauseAndTheNextStep(t *testing.T) {
	raw := "ntfy://user:hunter22secret@ntfy.example.org/topicname"
	refused := &url.Error{Op: "Post", URL: "https://ntfy.example.org/topicname", Err: &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}}
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"refused":     {fmt.Errorf("sending message: %w", refused), "refused the connection"},
		"name":        {&net.DNSError{Name: "ntfy.example.org", IsNotFound: true, Err: "no such host"}, "could not be found"},
		"slow":        {context.DeadlineExceeded, "did not answer in time"},
		"sign-in":     {errors.New("got unexpected HTTP status: 401 Unauthorized"), "refused the sign-in"},
		"missing":     {errors.New("server returned unexpected response status code: 404"), "does not know this address"},
		"limit":       {errors.New("got unexpected HTTP status: 429 Too Many Requests"), "too many messages"},
		"broken":      {errors.New("got unexpected HTTP status: 503"), "has a problem of its own (status 503)"},
		"certificate": {errors.New("tls: failed to verify certificate: x509: certificate has expired"), "certificate"},
		"plain http":  {errors.New("http: server gave HTTP response to HTTPS client"), "without encryption"},
		"else":        {errors.New("sending message: something odd"), "could not be delivered"},
	} {
		got := Explain(raw, tc.err)
		if !strings.Contains(got, tc.want) || !strings.Contains(strings.ToLower(got), "ntfy") || !strings.HasSuffix(got, ".") {
			t.Errorf("%s: %q, want %q in it", name, got, tc.want)
		}
		if strings.Contains(got, "sending message") || strings.Contains(got, "Post ") {
			t.Errorf("%s: the chain of technical errors belongs into the details: %q", name, got)
		}
	}
	if d := Detail(raw, errors.New("status 401 for hunter22secret")); strings.Contains(d, "hunter22secret") || !strings.Contains(d, "401") {
		t.Errorf("Detail = %q", d)
	}
}

func TestMaskingLeavesOtherWordsWhole(t *testing.T) {
	raw := "smtp://mail:post@mail.example.org:587/?from=spng@example.org&to=test@example.org&subject=test"
	got := Redact("the mailbox rejected the tested postage: test", raw)
	if got != "the mailbox rejected the tested postage: •••" {
		t.Errorf("Redact = %q", got)
	}
	if got := Redact("bot12345:tok9tok9x", "telegram://12345:tok9tok9@telegram?chats=1"); strings.Contains(got, "tok9tok9") {
		t.Errorf("a token must go wherever it stands: %q", got)
	}
}

func TestTheChannelKeepsTheReasonAndTheDetails(t *testing.T) {
	f := newFixture(t, map[string]string{"notify.retries": "0"})
	ch := f.channel("Phone", "ntfy://ntfy.sh/topic")
	f.fs.mu.Lock()
	f.fs.failures = map[string]int{"ntfy://ntfy.sh/topic": 1}
	f.fs.mu.Unlock()
	res, err := f.svc.Test(context.Background(), ch.ID, "")
	if err != nil || res.OK || res.Detail == "" || strings.Contains(res.Message, res.Detail) {
		t.Fatalf("Test = %+v, %v: want a plain sentence and the technical text apart", res, err)
	}
	list, _ := f.svc.List(context.Background())
	if list[0].LastError != res.Message || list[0].LastErrorDetail != res.Detail {
		t.Errorf("the list shows %q / %q", list[0].LastError, list[0].LastErrorDetail)
	}
}
