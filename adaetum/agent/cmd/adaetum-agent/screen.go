package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/consolebanner"
	"github.com/Adaetum/Adaetum/agent/internal/hostfiles"
	"github.com/Adaetum/Adaetum/agent/internal/inspect"
	"github.com/Adaetum/Adaetum/agent/internal/procedures/bootstate"
	"github.com/Adaetum/Adaetum/agent/internal/runs"
	"github.com/Adaetum/Adaetum/agent/internal/screen"
)

// startScreen serves the page for this machine's attached screen on its own loopback port,
// and returns the function that stops it. A screen that cannot be served is reported and
// nothing more: the agent and first boot matter more than the picture of them.
func startScreen(address, listen string, inspector *inspect.Inspector, cfg *runsConfig) func() {
	noop := func() {}
	if address == "" {
		return noop
	}
	// It has no login, so it must never be reachable from another machine.
	if exposed, err := listensBeyondLoopback(address); err != nil || exposed {
		fmt.Fprintf(os.Stderr, "-screen must be a loopback address such as 127.0.0.1:28480, not %q; the screen is off\n", address)
		return noop
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		fmt.Fprintln(os.Stderr, "the machine's screen is off:", err)
		return noop
	}
	_, port, _ := net.SplitHostPort(listen)
	host := consolebanner.NewHost()
	load := &inspect.LoadMeter{ReadFile: os.ReadFile, Now: time.Now}
	page := &screen.Screen{Source: screen.Source{
		Hostname: func() string { name, _ := inspector.Hostname(); return name },
		Addresses: func() []string {
			out := []string{}
			for _, ip := range []string{host.LANAddress(), host.TailscaleAddress()} {
				if ip != "" {
					out = append(out, "https://"+net.JoinHostPort(ip, port))
				}
			}
			return out
		},
		Installing: func() bool { return cfg.firstBoot && !bootstate.Finished(hostfiles.FS{}) },
		Finished:   func() time.Time { return bootstate.FinishedAt(hostfiles.FS{}) },
		Run: func() (runs.Snapshot, bool) {
			if cfg.firstBootRun == nil {
				return runs.Snapshot{}, false
			}
			return cfg.firstBootRun()
		},
		Workloads: inspector.Workloads,
		Collect:   inspector.Collect,
		Refresh:   inspector.Refresh,
		Load:      load.Read,
		Now:       time.Now,
	}}
	server := &http.Server{Handler: page.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			fmt.Fprintln(os.Stderr, "the machine's screen stopped:", err)
		}
	}()
	return func() { _ = server.Close() }
}
