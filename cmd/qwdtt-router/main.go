package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/samur005/qwdtt-router-client/internal/api"
	"github.com/samur005/qwdtt-router-client/internal/connection"
	"github.com/samur005/qwdtt-router-client/internal/core"
	"github.com/samur005/qwdtt-router-client/internal/devices"
	"github.com/samur005/qwdtt-router-client/internal/dns"
	"github.com/samur005/qwdtt-router-client/internal/logs"
	"github.com/samur005/qwdtt-router-client/internal/platform/keenetic"
	"github.com/samur005/qwdtt-router-client/internal/stats"
	"github.com/samur005/qwdtt-router-client/internal/store"
)

const version = "0.3.1"

func main() {
	defDir := os.Getenv("QWDTT_DATA_DIR")
	if defDir == "" {
		defDir = "/opt/etc/qwdtt-router"
	}
	defBind := os.Getenv("QWDTT_BIND")
	if defBind == "" {
		defBind = "127.0.0.1:8787"
	}

	fs := flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
	dataDir := fs.String("data-dir", defDir, "data directory (env QWDTT_DATA_DIR)")
	bind := fs.String("bind", defBind, "API bind address (env QWDTT_BIND)")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, `qwdtt-router %s — клиент qWDTT для KeeneticOS / Entware

Использование:
  qwdtt-router [serve] [flags]
  qwdtt-router netfilter-restore [flags]
  qwdtt-router rollback [flags]
  qwdtt-router version

Флаги:
`, version)
		fs.PrintDefaults()
	}

	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd = args[0]
		args = args[1:]
	}
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}

	switch cmd {
	case "serve", "run":
		if err := runServe(*dataDir, *bind); err != nil {
			log.Fatal(err)
		}
	case "netfilter-restore":
		if err := runRestore(*dataDir); err != nil {
			log.Fatal(err)
		}
	case "rollback":
		if err := runRollback(*dataDir); err != nil {
			log.Fatal(err)
		}
	case "version", "-version", "--version":
		fmt.Println(version)
	case "help", "-h", "--help":
		fs.Usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", cmd)
		fs.Usage()
		os.Exit(2)
	}
}

func runServe(dataDir, bind string) error {
	st, err := store.New(dataDir)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	lg, err := logs.New(st.Path("logs"), 4000)
	if err != nil {
		return fmt.Errorf("logs: %w", err)
	}
	defer lg.Close()

	runner := keenetic.ExecRunner{}
	netb := keenetic.NewBackend(runner)
	netb.StateFile = keenetic.StatePath(dataDir)
	netb.SetLogger(func(m string) { lg.Log(logs.LevelInfo, m) })
	col := stats.NewCollector("qwdtt0")
	mgr := connection.New(connection.Options{
		Tunnel: core.DatapathTunnel{},
		Net:    netb,
		Stats:  col.Counters,
		Log:    func(m string) { lg.Log(logs.LevelInfo, m) },
	})

	sets := dns.SetSync(dns.NewMemorySets())
	ipset := keenetic.IPSetSync{Runner: runner}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	ok := ipset.Available(ctx)
	cancel()
	if ok {
		sets = ipset
	}
	dnsMgr := dns.NewManager(st, dns.SystemResolver{}, sets)
	dnsMgr.SetIPSetAvailable(ok)

	devMgr := devices.NewManager(st, runner, []string{"br0", "br1"})

	srv := api.New(st, mgr, lg, col.Counters)
	srv.SetDNS(dnsMgr)
	srv.SetDevices(devMgr)
	srv.SetCollector(col)
	srv.SetBackend(netb)

	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-sigCtx.Done()
		_ = mgr.Disconnect()
		_ = keenetic.MarkStateInactive(keenetic.StatePath(dataDir))
		_ = netb.RollbackAll(context.Background())
		_ = srv.Shutdown(context.Background())
	}()

	fmt.Fprintf(os.Stderr, "qwdtt-router %s listening on %s, data-dir %s\n", version, bind, dataDir)
	// Also try LAN addresses so the UI is reachable from br0/br1, never from a wildcard WAN bind by default.

	if err := srv.Start(bind); err != nil && err.Error() != "http: Server closed" {
		return err
	}
	return nil
}

func runRestore(dataDir string) error {
	b := keenetic.NewBackend(keenetic.ExecRunner{})
	st, err := keenetic.LoadState(keenetic.StatePath(dataDir))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return b.Restore(context.Background(), st)
}

func runRollback(dataDir string) error {
	b := keenetic.NewBackend(keenetic.ExecRunner{})
	if err := b.RollbackAll(context.Background()); err != nil {
		return err
	}
	return keenetic.MarkStateInactive(keenetic.StatePath(dataDir))
}
