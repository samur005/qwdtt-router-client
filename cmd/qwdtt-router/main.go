package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/samur005/qwdtt-router-client/internal/api"
	"github.com/samur005/qwdtt-router-client/internal/connection"
	"github.com/samur005/qwdtt-router-client/internal/core"
	"github.com/samur005/qwdtt-router-client/internal/logs"
	"github.com/samur005/qwdtt-router-client/internal/platform/keenetic"
	"github.com/samur005/qwdtt-router-client/internal/stats"
	"github.com/samur005/qwdtt-router-client/internal/store"
)

func main() {
	defDir := os.Getenv("QWDTT_DATA_DIR")
	if defDir == "" {
		defDir = "/opt/etc/qwdtt-router"
	}
	defBind := os.Getenv("QWDTT_BIND")
	if defBind == "" {
		defBind = "127.0.0.1:8787"
	}

	dataDir := flag.String("data-dir", defDir, "data directory (env QWDTT_DATA_DIR)")
	bind := flag.String("bind", defBind, "API bind address (env QWDTT_BIND)")
	flag.Parse()

	st, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	lg, err := logs.New(st.Path("logs"), 4000)
	if err != nil {
		log.Fatalf("logs: %v", err)
	}
	defer lg.Close()

	counters := &stats.Counters{}
	netb := keenetic.NewBackend(keenetic.ExecRunner{})
	netb.SetLogger(func(m string) { lg.Log(logs.LevelInfo, m) })

	mgr := connection.New(connection.Options{
		Tunnel: core.DatapathTunnel{},
		Net:    netb,
		Stats:  counters,
		Log:    func(m string) { lg.Log(logs.LevelInfo, m) },
	})

	srv := api.New(st, mgr, lg, counters)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		_ = mgr.Disconnect()
		_ = srv.Shutdown(context.Background())
	}()

	fmt.Fprintf(os.Stderr, "qwdtt-router listening on %s, data-dir %s\n", *bind, *dataDir)
	if err := srv.Start(*bind); err != nil && err.Error() != "http: Server closed" {
		log.Fatal(err)
	}
}
