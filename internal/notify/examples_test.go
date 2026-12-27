package notify

import "testing"

// The examples shown in the interface and in docs/notifications.md must be accepted by the library.
func TestDocumentedExamplesAreAccepted(t *testing.T) {
	examples := map[string]string{
		"ntfy":       "ntfy://ntfy.sh/my-topic",
		"ntfy auth":  "ntfy://user:password@ntfy.example.org/my-topic",
		"telegram":   "telegram://123456789:AAbbCCddEEffGGhhIIjjKKllMMnnOOppQQr@telegram?chats=-1001234567890",
		"mattermost": "mattermost://mattermost.example.org/abcdefghijklmnopqrstuvwxyz",
		"mail":       "smtp://user:password@mail.example.org:587/?from=spng@example.org&to=me@example.org",
		"webhook":    "generic+https://example.org/hook",
		"gotify":     "gotify://gotify.example.org/AbCdEfGhIjKlMnO",
		// as the guided form of the interface writes them (web/src/channels.test.ts)
		"ntfy form":     "ntfy://me:p%40ss%3A%2F%3F%23@10.0.0.5:8080/a_b?disabletls=yes",
		"telegram form": "telegram://110201543:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw@telegram?chats=-100123,%40news",
		"mail form":     "smtp://spng%40example.org:a%26b@mail.example.org:587/?from=spng@example.org&to=me@example.org,you%2Bx@example.org",
		"gotify form":   "gotify://example.org/gotify/AbCdEfGhIjKlMnO?disabletls=yes",
		"webhook form":  "generic+http://example.org/hook?key=1",
		"discord":       "discord://abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyzabcdefghijklmno@123456789012345678",
		"pushover":      "pushover://shoutrrr:apitoken1234567890123456789012@userkey123456789012345678901234",
	}
	for name, u := range examples {
		if err := (Shoutrrr{}).Validate(u); err != nil {
			t.Errorf("%s: %q is refused: %v", name, u, err)
		}
	}
}
