package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/brightcolor/spng/internal/apperr"
	"github.com/brightcolor/spng/internal/auth"
	"github.com/brightcolor/spng/internal/config"
	"github.com/brightcolor/spng/internal/store"
)

// auditActions names the action behind every address that changes something. The wrapper of signed-in requests writes
// it to the activity log once the request succeeded.
var auditActions = map[string]string{
	"POST /api/v1/account/password":             "password_changed",
	"POST /api/v1/account/totp/enable":          "totp_on",
	"POST /api/v1/account/totp/disable":         "totp_off",
	"POST /api/v1/account/totp/recovery-codes":  "recovery_codes",
	"POST /api/v1/targets":                      "target_created",
	"PATCH /api/v1/targets/{id}":                "target_changed",
	"DELETE /api/v1/targets/{id}":               "target_deleted",
	"POST /api/v1/targets/{id}/clone":           "target_created",
	"POST /api/v1/targets/{id}/checks":          "check_created",
	"PATCH /api/v1/checks/{id}":                 "check_changed",
	"DELETE /api/v1/checks/{id}":                "check_deleted",
	"POST /api/v1/imports":                      "hosts_imported",
	"POST /api/v1/imports/rrd":                  "measurements_imported",
	"DELETE /api/v1/trash":                      "trash_emptied",
	"POST /api/v1/trash/targets/{id}/restore":   "trash_restored",
	"DELETE /api/v1/trash/targets/{id}":         "trash_purged",
	"POST /api/v1/trash/checks/{id}/restore":    "trash_restored",
	"DELETE /api/v1/trash/checks/{id}":          "trash_purged",
	"PUT /api/v1/settings/{key}":                "setting_changed",
	"DELETE /api/v1/settings/{key}":             "setting_reset",
	"POST /api/v1/alert-rules":                  "rule_created",
	"PATCH /api/v1/alert-rules/{id}":            "rule_changed",
	"DELETE /api/v1/alert-rules/{id}":           "rule_deleted",
	"POST /api/v1/notification-channels":        "channel_created",
	"PATCH /api/v1/notification-channels/{id}":  "channel_changed",
	"DELETE /api/v1/notification-channels/{id}": "channel_deleted",
	"POST /api/v1/paths":                        "place_created",
	"PATCH /api/v1/paths/{id}":                  "place_changed",
	"DELETE /api/v1/paths/{id}":                 "place_deleted",
	"POST /api/v1/paths/{id}/token":             "token_issued",
	"DELETE /api/v1/paths/{id}/token":           "token_revoked",
	"POST /api/v1/path-groups":                  "group_created",
	"PATCH /api/v1/path-groups/{id}":            "group_changed",
	"DELETE /api/v1/path-groups/{id}":           "group_deleted",
}

// auditTitles says each action in words.
var auditTitles = map[string]string{
	"setup":                 "First administrator created",
	"sign_in":               "Signed in",
	"sign_in_failed":        "Sign-in failed",
	"account_locked":        "Account locked after failed sign-ins",
	"address_blocked":       "Address blocked after failed sign-ins",
	"sign_out":              "Signed out",
	"password_changed":      "Password changed",
	"password_reset":        "Password reset on the server",
	"totp_on":               "Two-step sign-in turned on",
	"totp_off":              "Two-step sign-in turned off",
	"totp_reset":            "Two-step sign-in turned off on the server",
	"recovery_codes":        "New recovery codes created",
	"target_created":        "Host or folder added",
	"target_changed":        "Host or folder changed",
	"target_deleted":        "Host or folder moved to the trash",
	"check_created":         "Check added",
	"check_changed":         "Check changed",
	"check_deleted":         "Check moved to the trash",
	"hosts_imported":        "Hosts imported",
	"measurements_imported": "Measurements imported",
	"trash_emptied":         "Trash emptied",
	"trash_restored":        "Item restored from the trash",
	"trash_purged":          "Item deleted for good",
	"setting_changed":       "Setting changed",
	"setting_reset":         "Setting reset to its default",
	"rule_created":          "Alert rule added",
	"rule_changed":          "Alert rule changed",
	"rule_deleted":          "Alert rule deleted",
	"channel_created":       "Notification channel added",
	"channel_changed":       "Notification channel changed",
	"channel_deleted":       "Notification channel deleted",
	"place_created":         "Place added",
	"place_changed":         "Place changed",
	"place_deleted":         "Place deleted",
	"token_issued":          "Token of a satellite created",
	"token_revoked":         "Token of a satellite revoked",
	"group_created":         "Group of places added",
	"group_changed":         "Group of places changed",
	"group_deleted":         "Group of places deleted",
}

type auditKey struct{}
type clientKey struct{}

// auditNote is what a handler says about its change: the thing and how it changed.
type auditNote struct{ subject, detail string }

// note tells the activity log what a request was about. Secrets never belong into it.
func note(r *http.Request, subject, detail string) {
	if n, ok := r.Context().Value(auditKey{}).(*auditNote); ok {
		n.subject, n.detail = subject, detail
	}
}

func withClient(ctx context.Context, client netip.Addr) context.Context {
	return context.WithValue(ctx, clientKey{}, client)
}

// statusWriter remembers the status of an answer.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the connection.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// audited writes a successful change to the activity log. A handler can say more with note; without it the name of
// the thing in the address stands there.
func (s *server) audited(h func(http.ResponseWriter, *http.Request, auth.User)) func(http.ResponseWriter, *http.Request, auth.User) {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) {
		action := auditActions[r.Pattern]
		if action == "" {
			h(w, r, u)
			return
		}
		said := &auditNote{subject: s.subjectOf(r)}
		r = r.WithContext(withClient(context.WithValue(r.Context(), auditKey{}, said), s.clientAddress(r)))
		sw := &statusWriter{ResponseWriter: w}
		h(sw, r, u)
		if sw.status >= 200 && sw.status < 300 {
			s.record(r, action, u.Name, said.subject, said.detail)
		}
	}
}

// subjectOf names the thing a request addresses, before the request changes or removes it.
func (s *server) subjectOf(r *http.Request) string {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return ""
	}
	ctx := r.Context()
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/")
	switch {
	case strings.HasPrefix(path, "targets/"):
		if t, err := s.Store.GetTarget(ctx, id); err == nil {
			return t.Name
		}
	case strings.HasPrefix(path, "checks/"):
		c, err := s.Store.GetCheck(ctx, id)
		if err != nil {
			return ""
		}
		if t, err := s.Store.GetTarget(ctx, c.TargetID); err == nil {
			return t.Name + " / " + config.CheckLabel(c.Kind, c.Settings, t.Address)
		}
	case strings.HasPrefix(path, "alert-rules/"):
		if rule, err := s.Store.GetAlertRule(ctx, id); err == nil {
			return rule.Name
		}
	case strings.HasPrefix(path, "notification-channels/"):
		if c, err := s.Store.GetChannel(ctx, id); err == nil {
			return c.Name
		}
	case strings.HasPrefix(path, "paths/"):
		if p, err := s.Store.GetPath(ctx, id); err == nil {
			return p.Name
		}
	case strings.HasPrefix(path, "path-groups/"):
		groups, err := s.Store.ListPathGroups(ctx)
		if err != nil {
			return ""
		}
		for _, g := range groups {
			if g.ID == id {
				return g.Name
			}
		}
	}
	return ""
}

// record writes one entry of the activity log, to the database and to the log of the server. A failure to save is
// logged and never fails the request.
func (s *server) record(r *http.Request, action, user, subject, detail string) {
	s.recordAt(r.Context(), s.clientAddress(r), action, user, subject, detail)
}

func (s *server) recordAt(ctx context.Context, client netip.Addr, action, user, subject, detail string) {
	e := store.AuditEvent{At: s.Now().UTC(), Action: action, User: user, Subject: subject, Detail: detail}
	if client.IsValid() {
		e.Client = client.String()
	}
	slog.Info("Activity: "+auditTitles[action], "action", action, "user", user, "client", e.Client, "subject", subject, "detail", detail)
	if err := s.Store.AddAudit(context.WithoutCancel(ctx), e); err != nil {
		slog.Error("An entry of the activity log could not be saved. Check the disk space of the data folder.", "action", action, "problem", err.Error())
	}
}

// recordLock is told by the sign-in when an account is locked.
func (s *server) recordLock(ctx context.Context, u auth.User, until time.Time) {
	client, _ := ctx.Value(clientKey{}).(netip.Addr)
	s.recordAt(ctx, client, "account_locked", u.Name, "", "until "+until.UTC().Format(time.RFC3339))
}

// settingValue returns the value of a setting for the activity log.
func (s *server) settingValue(key string) string {
	if _, ok := config.Lookup(key); !ok {
		return ""
	}
	return shown(s.Settings.Current().String(key))
}

func shown(value string) string {
	if strings.TrimSpace(value) == "" {
		return "(empty)"
	}
	return value
}

// auditView is an entry with its action in words.
type auditView struct {
	store.AuditEvent
	Title string `json:"title"`
}

// listAudit returns the activity log, newest first. before continues after the entry with that number.
func (s *server) listAudit(w http.ResponseWriter, r *http.Request, _ auth.User) {
	most := s.Settings.Current().Int("audit.page_size")
	limit, before := most, int64(0)
	if q := r.URL.Query().Get("limit"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || n < 1 || n > most {
			writeError(w, r, apperr.New("invalid_limit", fmt.Sprintf("The value %q for limit is not allowed.", q),
				fmt.Sprintf("Use a whole number from 1 to %d. The highest number is the setting audit.page_size.", most)))
			return
		}
		limit = n
	}
	if q := r.URL.Query().Get("before"); q != "" {
		n, err := strconv.ParseInt(q, 10, 64)
		if err != nil || n < 1 {
			writeError(w, r, apperr.New("invalid_before", fmt.Sprintf("The value %q for before is not the number of an entry.", q), "Pass the id of the last entry you have."))
			return
		}
		before = n
	}
	events, err := s.Store.ListAudit(r.Context(), before, limit+1)
	if err != nil {
		writeError(w, r, err)
		return
	}
	more := len(events) > limit
	if more {
		events = events[:limit]
	}
	out := make([]auditView, 0, len(events))
	for _, e := range events {
		title := auditTitles[e.Action]
		if title == "" {
			title = e.Action
		}
		out = append(out, auditView{AuditEvent: e, Title: title})
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": out, "more": more})
}
