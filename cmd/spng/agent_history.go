package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/brightcolor/spng/internal/agent"
	"github.com/brightcolor/spng/internal/apperr"
	"github.com/brightcolor/spng/internal/backup"
	"github.com/brightcolor/spng/internal/config"
	"github.com/brightcolor/spng/internal/privilege"
	"github.com/brightcolor/spng/internal/store"
	"github.com/brightcolor/spng/internal/svc"
)

// localServerData returns the data folder of a Smokeping-ng server installed on this machine, or "" without one:
// the folder its configuration names, else the usual one, when a database lies there. Tests replace it.
var localServerData = func() string {
	o := svc.DefaultOptions(goos, "")
	dir := o.DataDir
	if v, err := config.Load(o.ConfigPath, func(string) string { return "" }, nil); err == nil {
		dir = v.String("data.dir")
	}
	if _, err := os.Stat(filepath.Join(dir, backup.DatabaseName)); err != nil {
		return ""
	}
	return dir
}

// openMeasured opens the database in the data folder of the server on this machine for reading.
func openMeasured(dir string) (*store.Store, error) {
	path := filepath.Join(dir, backup.DatabaseName)
	if _, err := os.Stat(path); err != nil {
		return nil, apperr.New("history_source_missing",
			fmt.Sprintf("The folder %s holds no Smokeping-ng database (%s): %v.", dir, backup.DatabaseName, err),
			"Give the data folder of the Smokeping-ng server on this machine with --data-dir, and run the command as the account of that server or with administrator rights.")
	}
	return store.OpenReadOnly(path)
}

// historyHand is what a running satellite calls for checks it sees for the first time: it hands the measurements
// of the server on this machine over and writes the result to the log. One run at a time.
func historyHand(client *agent.Client, dir string) func(context.Context, map[int64]bool) {
	var one sync.Mutex
	return func(ctx context.Context, only map[int64]bool) {
		one.Lock()
		defer one.Unlock()
		local, err := openMeasured(dir)
		if err != nil {
			slog.Warn("The satellite could not read the measurements of the Smokeping-ng server on this machine, so the server starts without them. Run spng satellite history once the reason is gone.", "folder", dir, "problem", err.Error())
			return
		}
		defer local.Close()
		rep, err := agent.TransferHistory(ctx, client, local, agent.HistoryOptions{Only: only, Version: version})
		rounds, buckets := rep.Added()
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("Handing the measurements of this machine to the server stopped early. Run spng satellite history to send the rest.", "rounds", rounds, "condensed", buckets, "problem", err.Error())
			}
			return
		}
		if rounds+buckets > 0 {
			slog.Info("The satellite handed measurements this machine took before to the server.", "rounds", rounds, "condensed", buckets)
		}
	}
}

// agentHistory hands the measurements a Smokeping-ng server on this machine took to the server of the satellite.
func agentHistory(ctx context.Context, args []string, out io.Writer) int {
	fs := flag.NewFlagSet("satellite history", flag.ContinueOnError)
	fs.SetOutput(out)
	configFile := fs.String("config", "", "configuration file of the satellite; without it and without --server the one of the installed service is read")
	dataDir := fs.String("data-dir", "", "data folder of the Smokeping-ng server on this machine; empty takes history from the configuration, then the installed server")
	dry := fs.Bool("dry-run", false, "only show what would be handed over")
	flags, allow := agentFlags(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	file := *configFile
	if installed := installedAgentConfig(); file == "" && flags.Server == "" && installed != "" {
		file = installed
	}
	text, err := readAgentConfig(file)
	if err != nil {
		fmt.Fprintln(out, err)
		return 1
	}
	cfg, err := agent.Parse(text, os.Getenv, withAllow(*flags, *allow))
	if err != nil {
		fmt.Fprintln(out, "No measurements were handed over:", err)
		return 1
	}
	dir := *dataDir
	if dir == "" {
		dir = cfg.History
	}
	if dir == "" {
		dir = localServerData()
	}
	if dir == "" {
		fmt.Fprintln(out, "No measurements were handed over: no Smokeping-ng server was found on this machine. Give its data folder with --data-dir.")
		return 1
	}
	// A command started as root continues as the owner of the data folder: files SQLite makes next to the
	// database would otherwise belong to root and stop the server from writing.
	if err := privilege.BecomeOwnerOf(dir); err != nil {
		fmt.Fprintf(out, "No measurements were handed over: the command could not switch to the owner of %s: %v. Run it as the account of the Smokeping-ng server.\n", dir, err)
		return 1
	}
	local, err := openMeasured(dir)
	if err != nil {
		fmt.Fprintln(out, "No measurements were handed over:", err)
		return 1
	}
	defer local.Close()
	rep, err := agent.TransferHistory(ctx, agent.NewClient(cfg, version, agentRequestTimeout), local, agent.HistoryOptions{DryRun: *dry, Version: version})
	fmt.Fprintf(out, "Measurements of %s for the server %s:\n", dir, cfg.Server)
	for _, l := range rep.Lines {
		name := fmt.Sprintf("%s %s", l.Job.Label, l.Job.Address)
		switch {
		case l.Skipped != "":
			fmt.Fprintf(out, "SKIP %s: %s\n", name, l.Skipped)
		case *dry:
			fmt.Fprintf(out, "PLAN %s (%s): %d rounds and %d condensed values lie in the time the server takes.\n", name, l.Host, l.FoundRounds, l.FoundBuckets)
		default:
			fmt.Fprintf(out, "OK   %s (%s): %d rounds and %d condensed values are new on the server.\n", name, l.Host, l.AddedRounds, l.AddedBuckets)
		}
	}
	if err != nil {
		fmt.Fprintln(out, "The run stopped early:", err)
		fmt.Fprintln(out, "Run the command again to send the rest; what arrived stays.")
		return 1
	}
	switch rounds, buckets := rep.Added(); {
	case len(rep.Lines) == 0:
		fmt.Fprintln(out, "The server gave this satellite no checks yet. Choose hosts or folders for it on the page Satellites of the server, then run the command again.")
	case *dry:
		fmt.Fprintln(out, "Dry run: nothing was sent.")
	default:
		fmt.Fprintf(out, "Done: %d rounds and %d condensed values are new on the server. The server takes only what is older than its own measurements of a check, so a second run changes nothing.\n", rounds, buckets)
	}
	return 0
}
