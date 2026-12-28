package config

import (
	"fmt"
	"strings"
)

// Groups are the parts of the settings page, in their order. Every setting belongs to exactly one.
var Groups = []string{GroupMeasuring, GroupChecks, GroupAlarms, GroupHosts, GroupAccess, GroupServer}

const (
	GroupMeasuring = "measuring" // how often and how much is measured
	GroupChecks    = "checks"    // the defaults of each kind of check
	GroupAlarms    = "alarms"    // alarms and notifications
	GroupHosts     = "hosts"     // hosts, imports and how long measurements are kept
	GroupAccess    = "access"    // accounts, sign-in and who may ask for what
	GroupServer    = "server"    // the server itself, its copies, satellites and the interface
)

// groupOf names the group of the settings whose key starts with a prefix; the longest prefix wins.
var groupOf = map[string]string{
	"check.": GroupMeasuring, "health.": GroupMeasuring, "status.": GroupMeasuring, "trace.": GroupMeasuring,
	"target.": GroupMeasuring, "uplink.": GroupMeasuring, "graph.": GroupMeasuring,
	"probe.":  GroupChecks,
	"alerts.": GroupAlarms, "notify.": GroupAlarms, "health.notify_after_minutes": GroupAlarms,
	"trace.on_alarm": GroupAlarms, "trace.notification_wait_seconds": GroupAlarms,
	"detect.": GroupHosts, "import.": GroupHosts, "retention.": GroupHosts, "trash.": GroupHosts,
	"target.allowed_networks": GroupHosts, "target.denied_networks": GroupHosts,
	"auth.": GroupAccess, "session.": GroupAccess, "api.": GroupAccess, "security.": GroupAccess, "audit.": GroupAccess,
	"server.trusted_proxies": GroupAccess, "server.content_security_policy": GroupAccess, "server.frame_options": GroupAccess, "server.referrer_policy": GroupAccess,
	"server.": GroupServer, "data.": GroupServer, "store.": GroupServer, "backup.": GroupServer, "satellite.": GroupServer, "ui.": GroupServer,
}

// GroupOf returns the group of a setting.
func GroupOf(key string) string {
	best, group := "", GroupServer
	for prefix, g := range groupOf {
		if strings.HasPrefix(key, prefix) && len(prefix) > len(best) {
			best, group = prefix, g
		}
	}
	return group
}

// titles names every setting the way the settings page and the messages call it.
var titles = map[string]string{
	"server.listen":                      "Address and port of the web server",
	"server.trusted_proxies":             "Trusted reverse proxies",
	"server.read_header_timeout_seconds": "Time limit for the head of a request",
	"server.read_timeout_seconds":        "Time limit for reading a request",
	"server.write_timeout_seconds":       "Time limit for sending an answer",
	"server.idle_timeout_seconds":        "Time an idle connection stays open",
	"server.shutdown_timeout_seconds":    "Time for open requests at the stop",
	"server.compress_min_bytes":          "Smallest answer that is compressed",
	"server.content_security_policy":     "Content security policy",
	"server.frame_options":               "Showing the interface in a frame",
	"server.referrer_policy":             "Referrer policy",
	"server.asset_cache_days":            "Time browsers keep files of the interface",
	"data.dir":                           "Data folder",

	"check.step_seconds":                 "Time between two rounds",
	"check.max_parallel":                 "Checks that measure at the same moment",
	"check.max_checks":                   "Most checks in total",
	"check.max_checks_per_address":       "Most checks of one address",
	"health.late_start_seconds":          "Delay from which a round counts as late",
	"health.window_minutes":              "Time a missed round is reported",
	"health.utilization_warning_percent": "Load from which a warning shows",
	"health.notify_after_minutes":        "Time before a problem of the server is announced",
	"status.recent_rounds":               "Rounds that decide the state of a host",
	"status.degraded_loss_percent":       "Loss from which a host is degraded",
	"status.down_loss_percent":           "Loss from which a host is down",
	"status.slow_median_ms":              "Median from which a host is degraded",
	"status.stale_steps":                 "Missing rounds until a host has no data",
	"target.dns_cache_seconds":           "Time a resolved name is remembered",
	"target.max_packets_per_second":      "Most pings per second to one address",
	"target.max_connections_per_second":  "Most connections per second to one address",
	"target.rate_window_seconds":         "Time span the limits per address average over",
	"target.allowed_networks":            "Networks that may be monitored",
	"target.denied_networks":             "Networks that are never monitored",
	"uplink.test_address":                "Address for the test of a place",
	"graph.default_range_hours":          "Time range a graph opens with",
	"graph.default_points":               "Points a graph asks for",
	"graph.top_percentile":               "Percentile that sets the top of a graph",
	"graph.top_factor_percent":           "Room above that percentile",
	"graph.loss_color_steps":             "Colours for loss",

	"trace.enabled":                   "Traces",
	"trace.on_alarm":                  "Trace when an alarm starts",
	"trace.max_hops":                  "Most routers of a trace",
	"trace.probes_per_hop":            "Test packets per router",
	"trace.timeout_ms":                "Time to wait for a router",
	"trace.give_up_after_silent_hops": "Silent routers until a trace ends",
	"trace.resolve_names":             "Names of the routers",
	"trace.queue_max_seconds":         "Longest wait of a trace for a free slot",
	"trace.min_interval_seconds":      "Shortest time between two traces of a host",
	"trace.max_concurrent":            "Traces that run at the same moment",
	"trace.keep_days":                 "Time traces are kept",
	"trace.notification_wait_seconds": "Time a message waits for the trace",
	"trace.highlight_loss_percent":    "Loss from which a router stands out",
	"trace.highlight_jump_ms":         "Jump in time from which a router stands out",

	"alerts.default_raise_rounds":   "Rounds until an alarm starts",
	"alerts.default_clear_rounds":   "Rounds until an alarm ends",
	"alerts.default_check_kind":     "Kind of check of a new rule",
	"alerts.max_rounds":             "Most rounds a rule may ask for",
	"alerts.history_days":           "Time the alarm history is kept",
	"alerts.history_page_size":      "Entries of the alarm history per page",
	"alerts.place_settle_seconds":   "Time an alarm waits for the other places",
	"alerts.median_without_answers": "Latency rules when nothing answers",

	"notify.send_timeout_seconds":      "Time limit for one delivery",
	"notify.retries":                   "Further tries after a failure",
	"notify.retry_wait_seconds":        "Wait before the next try",
	"notify.denied_networks":           "Networks no message is sent into",
	"notify.group_window_seconds":      "Time alarms are collected",
	"notify.group_threshold":           "Alarms that are sent one by one",
	"notify.group_list_max":            "Hosts a summary names",
	"notify.shutdown_wait_seconds":     "Time for waiting messages at the stop",
	"notify.queue_size":                "Alarms that may wait",
	"notify.waiting_retry_seconds":     "Wait before a waiting message is tried again",
	"notify.waiting_retry_max_seconds": "Longest wait of a waiting message",
	"notify.waiting_keep_hours":        "Time a message is tried",
	"notify.waiting_check_seconds":     "Time between two looks at waiting messages",

	"detect.ping_count":      "Test pings for a new host",
	"detect.ports":           "Ports that are tried on a new host",
	"detect.https_ports":     "Ports that suggest an HTTPS check",
	"detect.http_ports":      "Ports that suggest an HTTP check",
	"detect.port_timeout_ms": "Time to wait for a port",

	"import.max_entries":           "Most lines of an import",
	"import.smokeping_ping_probes": "SmokePing probes that count as ping",
	"import.rrd_max_file_mb":       "Largest measurement file",
	"import.rrd_function":          "Consolidation function of a measurement file",
	"import.rrd_ping_prefix":       "Names of the ping values in a measurement file",
	"import.rrd_loss_source":       "Name of the loss in a measurement file",
	"import.rrd_median_source":     "Name of the median in a measurement file",

	"retention.raw_days":                     "Time single rounds are kept",
	"retention.rollups":                      "Condensed levels",
	"retention.stage_days":                   "Time the breakdown of the time is kept",
	"retention.late_rounds_minutes":          "Time late rounds are still added",
	"retention.consolidate_interval_minutes": "Time between two clean-ups of the database",
	"trash.keep_days":                        "Time deleted items stay in the trash",

	"auth.password_min_length":      "Shortest password",
	"auth.session_ttl_hours":        "Time a sign-in lasts",
	"auth.max_failed_logins":        "Failed sign-ins until the account is locked",
	"auth.lockout_minutes":          "Time an account stays locked",
	"auth.max_concurrent_logins":    "Sign-ins that are checked at the same moment",
	"auth.max_failures_per_address": "Failed sign-ins of one address",
	"auth.address_window_minutes":   "Time failed sign-ins of an address count",
	"auth.address_ipv6_prefix":      "Size of an IPv6 network that counts as one address",
	"auth.totp_issuer":              "Name shown in the authenticator app",
	"auth.totp_algorithm":           "Algorithm of the codes",
	"auth.totp_digits":              "Digits of a code",
	"auth.totp_period_seconds":      "Time a code is valid",
	"auth.totp_drift_steps":         "Tolerance for the clock of the phone",
	"auth.totp_setup_minutes":       "Time to finish setting up an app",
	"auth.totp_recovery_codes":      "Number of recovery codes",
	"session.cookie_name":           "Name of the session cookie",
	"api.max_series_checks":         "Most graphs in one request",
	"api.max_series_points":         "Most points in one request",
	"api.max_tests_per_minute":      "Most tests per minute and account",
	"security.key_file":             "Key file",
	"audit.keep_days":               "Time the activity log is kept",
	"audit.max_entries":             "Most entries of the activity log",
	"audit.page_size":               "Entries of the activity log per page",

	"store.connections":         "Connections to the database",
	"store.write_queue_rounds":  "Rounds that may wait to be saved",
	"store.write_batch_rounds":  "Rounds saved at once",
	"store.write_retries":       "Further tries to save a round",
	"store.write_retry_wait_ms": "Wait before saving is tried again",
	"backup.dir":                "Folder for the copies",
	"backup.interval_hours":     "Time between two copies",
	"backup.keep":               "Copies that are kept",
	"backup.retry_minutes":      "Wait after a failed copy",

	"satellite.offline_after_seconds":  "Silence until a satellite is offline",
	"satellite.poll_seconds":           "Time between two questions for new checks",
	"satellite.push_seconds":           "Time between two deliveries",
	"satellite.buffer_hours":           "Time a satellite keeps rounds without the server",
	"satellite.credentials_need_tls":   "Checks with credentials only over TLS",
	"satellite.max_clock_skew_seconds": "Largest difference of the clocks",
	"satellite.max_problem_characters": "Longest problem text of a satellite",
	"satellite.history":                "Older measurements from satellites",
	"satellite.history_max_days":       "How far back older measurements reach",
	"satellite.local_config":           "Satellite configuration on this machine",
	"satellite.download_url":           "Address of the satellite program",
	"satellite.image":                  "Container image of the satellite",
	"ui.default_language":              "Language of the interface",

	"probe.mail.pause_after_refusal_minutes":  "Pause after a refused sign-in",
	"probe.login.reject_with":                 "Credentials of a wrong sign-in",
	"probe.login.invalid_username":            "User name of a wrong sign-in",
	"probe.login.reject_count":                "Wrong sign-ins per round",
	"probe.login.reject_min_interval_seconds": "Shortest time between wrong sign-ins",
}

// probeTitles names the settings that several kinds of check have, after the kind.
var probeTitles = map[string]string{
	"count":              "Measurements per round",
	"interval_ms":        "Pause between two measurements",
	"packet_interval_ms": "Pause between two pings",
	"timeout_ms":         "Time to wait for an answer",
	"packet_size":        "Size of a ping",
	"ip_version":         "IP version",
	"source_address":     "Source address",
	"dns_cache_seconds":  "Time a resolved name is remembered",
	"dns_timeout_ms":     "Time to wait for the name server",
	"dns_outage_hours":   "Time the last address is used without a name server",
	"receive_buffer_kb":  "Receive buffer",
	"ok_status":          "Status codes that count as an answer",
	"follow_redirects":   "Follow redirects",
	"verify_certificate": "Check the certificate",
	"max_body_kb":        "Most of an answer that is read",
	"version":            "HTTP version",
	"user_agent":         "User agent",
	"cert_warn_days":     "Warning before a certificate expires",
	"resolver":           "Name server",
	"port":               "Port",
	"path":               "Path",
	"tls":                "Encryption",
	"lookup":             "Name lookup in the measured time",
	"auth":               "Sign-in method",
	"database":           "Database",
	"legacy_login":       "Outdated sign-in method",
	"min_version":        "Oldest TLS version",
	"max_stratum":        "Highest stratum",
	"max_read_kb":        "Most of an answer that is read",
	"ehlo_name":          "Name in the greeting",
}

// TitleOf returns the readable name of a setting. The settings of one kind of check share their titles; SectionOf
// tells them apart.
func TitleOf(key string) string {
	if title, ok := titles[key]; ok {
		return title
	}
	if _, name, ok := probeParts(key); ok {
		return probeTitles[name]
	}
	return ""
}

// SectionOf returns the kind of check a setting is a default of, for example http, "sign-in" for the settings all
// checks with a sign-in share, and "" for every setting of another group.
func SectionOf(key string) string {
	kind, _, ok := probeParts(key)
	if !ok {
		return ""
	}
	if kind == "mail" || kind == "login" {
		return "sign-in"
	}
	return kind
}

func probeParts(key string) (kind, name string, ok bool) {
	rest, ok := strings.CutPrefix(key, "probe.")
	if !ok {
		return "", "", false
	}
	return strings.Cut(rest, ".")
}

// named writes a setting for a message: its title, the kind of check it belongs to, and its key.
func named(key string) string {
	title := TitleOf(key)
	if title == "" {
		return key
	}
	if section := SectionOf(key); section != "" && titles[key] == "" {
		return fmt.Sprintf("%q of %s checks (%s)", title, strings.ToUpper(section), key)
	}
	return fmt.Sprintf("%q (%s)", title, key)
}
