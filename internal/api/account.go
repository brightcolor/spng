package api

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/netip"
	"strings"

	"rsc.io/qr"

	"github.com/brightcolor/spng/internal/auth"
)

// ---- two-step sign-in of the own account ----

type confirmRequest struct {
	Password string `json:"password"`
	Code     string `json:"code"` // a code of the authenticator app or a recovery code
}

// guardAccount applies the limit per address to a change of the own sign-in, which checks the password.
// It returns the function that counts a failure of the request, and false when the address must wait.
func (s *server) guardAccount(w http.ResponseWriter, r *http.Request) (func(error), bool) {
	client := s.clientAddress(r)
	if err := s.Auth.CheckAddress(client); err != nil {
		writeError(w, r, err)
		return nil, false
	}
	return func(err error) {
		if auth.IsSignInFailure(err) {
			s.countFailure(r, client)
		}
	}, true
}

// countFailure counts a failed sign-in or code of an address and writes down when the address is blocked by it.
func (s *server) countFailure(r *http.Request, client netip.Addr) {
	if s.Auth.RecordFailure(client) {
		s.record(r, "address_blocked", "", client.String(), "")
	}
}

// passwordRequest changes the password of the own account.
type passwordRequest struct {
	Password    string `json:"password"`    // the current one
	Code        string `json:"code"`        // needed when two-step sign-in is on
	NewPassword string `json:"newPassword"` // the one from now on
}

func (s *server) changePassword(w http.ResponseWriter, r *http.Request, u auth.User) {
	var req passwordRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	count, ok := s.guardAccount(w, r)
	if !ok {
		return
	}
	if err := s.Auth.ChangePassword(r.Context(), u.ID, req.Password, req.Code, req.NewPassword, s.sessionID(r)); err != nil {
		count(err)
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// sessionID returns the session of the request, to keep it signed in while others end.
func (s *server) sessionID(r *http.Request) string {
	if c, err := r.Cookie(s.Auth.CookieName()); err == nil {
		return c.Value
	}
	return ""
}

func (s *server) twoFactorState(w http.ResponseWriter, r *http.Request, u auth.User) {
	st, err := s.Auth.TwoFactorState(r.Context(), u.ID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"totp": st})
}

// enrollmentView is a new app as the interface shows it: the key, its address and the QR code of the address.
type enrollmentView struct {
	auth.Enrollment
	QR string `json:"qr"` // data: URL of an SVG image
}

func (s *server) beginTwoFactor(w http.ResponseWriter, r *http.Request, u auth.User) {
	var req confirmRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	count, ok := s.guardAccount(w, r)
	if !ok {
		return
	}
	e, err := s.Auth.BeginTwoFactor(r.Context(), u.ID, req.Password)
	if err != nil {
		count(err)
		writeError(w, r, err)
		return
	}
	img, err := qrSVG(e.URI)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"setup": enrollmentView{Enrollment: e, QR: img}})
}

func (s *server) enableTwoFactor(w http.ResponseWriter, r *http.Request, u auth.User) {
	var req confirmRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	codes, err := s.Auth.EnableTwoFactor(r.Context(), u.ID, req.Code, s.sessionID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes})
}

func (s *server) disableTwoFactor(w http.ResponseWriter, r *http.Request, u auth.User) {
	var req confirmRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	count, ok := s.guardAccount(w, r)
	if !ok {
		return
	}
	if err := s.Auth.DisableTwoFactor(r.Context(), u.ID, req.Password, req.Code); err != nil {
		count(err)
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) newRecoveryCodes(w http.ResponseWriter, r *http.Request, u auth.User) {
	var req confirmRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	count, ok := s.guardAccount(w, r)
	if !ok {
		return
	}
	codes, err := s.Auth.NewRecoveryCodes(r.Context(), u.ID, req.Password, req.Code)
	if err != nil {
		count(err)
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes})
}

// qrSVG draws text as QR code (error correction level M) with the quiet zone of four modules the standard asks for,
// and returns it as data: URL, so the interface can show it without loading anything from elsewhere.
func qrSVG(text string) (string, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return "", fmt.Errorf("the QR code could not be drawn: %w", err)
	}
	const quiet = 4
	side := code.Size + 2*quiet
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, side, side)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, side, side)
	for y := range code.Size {
		for x := 0; x < code.Size; x++ {
			if !code.Black(x, y) {
				continue
			}
			run := 1
			for x+run < code.Size && code.Black(x+run, y) {
				run++
			}
			fmt.Fprintf(&b, "M%d %dh%dv1h-%dz", x+quiet, y+quiet, run, run)
			x += run - 1
		}
	}
	b.WriteString(`"/></svg>`)
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(b.String())), nil
}
