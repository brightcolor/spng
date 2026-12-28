package api

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/brightcolor/spng/internal/svc"
)

// The values of the setting satellite.local_config besides a path.
const (
	localConfigAuto = "auto"
	localConfigOff  = "off"
)

// reportsTo says that this machine also measures as a satellite for another server.
type reportsTo struct {
	// Server is the address the satellite of this machine delivers to.
	Server string `json:"server,omitempty"`
	// Config is the file the address was read from.
	Config string `json:"config"`
	// Problem says why the file could not be used, with the next step.
	Problem string `json:"problem,omitempty"`
}

// installedSatelliteConfig is the usual place of the configuration spng satellite install writes on this machine;
// tests replace it.
var installedSatelliteConfig = func() string { return svc.DefaultAgentOptions(runtime.GOOS, "", "").ConfigPath }

// reportsTo reads which server the satellite installed on this machine delivers to, from the file the setting
// satellite.local_config names. It returns nil when there is no such file or the setting is off. Only the address
// leaves the file; the token stays where it is.
func (s *server) reportsTo() *reportsTo {
	path := strings.TrimSpace(s.Settings.Current().String("satellite.local_config"))
	switch path {
	case localConfigOff:
		return nil
	case "", localConfigAuto:
		path = installedSatelliteConfig()
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return &reportsTo{Config: path, Problem: fmt.Sprintf("A satellite is installed on this machine, but its configuration %s cannot be read: %v. Give the account of the server the right to read the file, or set satellite.local_config to off.", path, err)}
	}
	for _, line := range strings.Split(string(raw), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok && strings.TrimSpace(key) == "server" && strings.TrimSpace(value) != "" {
			return &reportsTo{Config: path, Server: strings.TrimSpace(value)}
		}
	}
	return &reportsTo{Config: path, Problem: fmt.Sprintf("The satellite configuration %s names no server. Run spng satellite install again with --server and --token.", path)}
}
