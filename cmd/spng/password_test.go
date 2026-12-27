package main

import (
	"bytes"
	"context"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/brightcolor/spng/internal/auth"
	"github.com/brightcolor/spng/internal/config"
	"github.com/brightcolor/spng/internal/store"
)

func TestPasswordResetGivesANewPassword(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SPNG_DATA_DIR", dir)
	st, err := store.Open(filepath.Join(dir, "spng.db"))
	if err != nil {
		t.Fatal(err)
	}
	vals, _ := config.Load("", func(string) string { return "" }, nil)
	svc := auth.New(st, vals, time.Now)
	code, _ := svc.SetupCode(t.Context())
	sess, err := svc.CreateFirstAdmin(t.Context(), code, "admin", "the first password")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if got := run(context.Background(), []string{"password-reset", "nobody"}, &out); got != 1 || !strings.Contains(out.String(), "account") {
		t.Errorf("an unknown account = %d %q", got, out.String())
	}
	out.Reset()
	if got := run(context.Background(), []string{"password-reset", "admin"}, &out); got != 0 {
		t.Fatalf("= %d %q", got, out.String())
	}
	m := regexp.MustCompile(`is: ([a-z2-7-]{20,})`).FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("no password in %q", out.String())
	}
	if _, err := svc.Session(t.Context(), sess.ID); err == nil {
		t.Error("the old session must end")
	}
	if _, err := svc.Login(t.Context(), "admin", "the first password"); err == nil {
		t.Error("the old password must stop working")
	}
	if _, err := svc.Login(t.Context(), "admin", m[1]); err != nil {
		t.Errorf("the new password must work: %v", err)
	}
	events, _ := st.ListAudit(t.Context(), 0, 5)
	if len(events) != 1 || events[0].Action != "password_reset" || events[0].User != "operator" || events[0].Subject != "admin" {
		t.Errorf("activity log = %+v", events)
	}
	st.Close()
}
