package datapath

import (
	"context"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// RunConfig starts the real qWDTT datapath. There is no simulated tunnel:
// Start talks to a live qWDTT server over VK TURN and requires /dev/net/tun
// for RAW and system-TUN WireGuard modes.
type RunConfig struct {
	Peer         string
	Password     string
	DeviceID     string
	Hashes       []string
	Workers      int
	Mode         string // raw / rawtun / wireguard / vpn / socks
	Listen       string
	TunName      string
	LANInterface string
	DNS          string
	Obfs         string
	CaptchaMode  string
	VKAuth       string
	VKAnonPath   string
	NoDTLS       bool
	TurnTCP      bool
	// ApplyOpenWrtPolicyRoutes, if true, installs upstream table 51820.
	// Keenetic must leave this false.
	ApplyOpenWrtPolicyRoutes bool
	OnStatus                 func(StatusEvent)
}

// StatusEvent is emitted when the server returns a tunnel config.
type StatusEvent struct {
	Kind      string // "rawconf" or "wgconf"
	Address   string
	DNS       string
	MTU       int
	WGConfig  string
	TunName   string
	Message   string
}

const defaultListen = "127.0.0.1:9000"

// Start runs the qWDTT client until ctx is cancelled or the workers exit.
func Start(ctx context.Context, cfg RunConfig) error {
	if strings.TrimSpace(cfg.Peer) == "" {
		return fmt.Errorf("peer is required")
	}
	if strings.TrimSpace(cfg.Password) == "" {
		return fmt.Errorf("password is required")
	}
	hashes := cfg.Hashes
	if len(hashes) == 0 {
		return fmt.Errorf("at least one VK hash is required")
	}
	deviceID := cfg.DeviceID
	if deviceID == "" {
		deviceID = "qwdtt-router"
	}
	listen := cfg.Listen
	if listen == "" {
		listen = defaultListen
	}
	tunName := cfg.TunName
	if tunName == "" {
		tunName = "qwdtt0"
	}
	lan := cfg.LANInterface
	if lan == "" {
		lan = "br0"
	}
	dns := cfg.DNS
	if dns == "" {
		dns = "yandex"
	}
	obfs := cfg.Obfs
	if obfs == "" {
		obfs = "audio"
	}
	workers := cfg.Workers
	if workers <= 0 {
		workers = workersPerGroup
	}

	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	switch mode {
	case "raw", "rawtun":
		mode = "rawtun"
	case "wireguard", "vpn":
		mode = "vpn"
	case "socks":
		// kept for completeness of the upstream datapath
	default:
		mode = "rawtun"
	}

	nativeTUNApplyPolicyRoutes = cfg.ApplyOpenWrtPolicyRoutes

	setupGlobalResolver(dns)
	setCaptchaMode(cfg.CaptchaMode)
	vkAuth := cfg.VKAuth
	if vkAuth == "" {
		vkAuth = "anonymous"
	}
	setVkAuthMode(vkAuth)
	anon := cfg.VKAnonPath
	if anon == "" {
		anon = "vkcalls"
	}
	setVkAnonPath(anon)

	peer, err := net.ResolveUDPAddr("udp", cfg.Peer)
	if err != nil {
		return fmt.Errorf("resolve peer %q: %w", cfg.Peer, err)
	}

	wrapKey, err := deriveWrapKey(cfg.Password)
	if err != nil {
		return fmt.Errorf("WRAP key derive: %w", err)
	}

	maxWorkers := 108
	if workers > maxWorkers {
		workers = maxWorkers
	}
	if getVkAuthMode() == "account" {
		const accountMaxWorkers = 4
		if workers > accountMaxWorkers {
			workers = accountMaxWorkers
		}
		if workers < 1 {
			workers = 1
		}
	} else {
		if workers < workersPerGroup {
			workers = workersPerGroup
		}
		workers = (workers / workersPerGroup) * workersPerGroup
	}

	tp := &TurnParams{
		Hashes:       hashes,
		WrapKey:      wrapKey,
		ObfsMode:     normalizeObfsMode(obfs),
		NoDTLS:       cfg.NoDTLS,
		RawMode:      mode == "rawtun",
		TCPTransport: cfg.TurnTCP,
	}

	localConn, err := listenUDP(listen)
	if err != nil {
		return fmt.Errorf("listen %s: %w", listen, err)
	}
	if uc, ok := localConn.(*net.UDPConn); ok {
		_ = uc.SetReadBuffer(socketBufSize)
		_ = uc.SetWriteBuffer(socketBufSize)
	}
	stopLocalConn := context.AfterFunc(ctx, func() { _ = localConn.Close() })
	defer stopLocalConn()

	_, localPort, _ := net.SplitHostPort(listen)
	if localPort == "" {
		localPort = "9000"
	}

	stats := NewStats()
	shutdownCh := make(chan struct{})
	go func() {
		<-ctx.Done()
		close(shutdownCh)
	}()
	go stats.RunLoop(shutdownCh)

	var disp *Dispatcher
	if mode == "rawtun" {
		disp = NewDispatcherPendingTUN(ctx, stats)
	} else {
		disp = NewDispatcher(ctx, localConn, stats)
	}
	defer disp.Shutdown()

	configCh := make(chan string, 1)
	configDone := make(chan struct{})
	go func() {
		defer close(configDone)
		select {
		case rawConf, ok := <-configCh:
			if !ok || rawConf == "" {
				return
			}
			if strings.HasPrefix(rawConf, "RAWCONF:") {
				parts := strings.Split(strings.TrimPrefix(rawConf, "RAWCONF:"), "|")
				if len(parts) != 3 {
					log.Printf("[RAW] invalid RAWCONF")
					return
				}
				ip, dnsCSV, mtuStr := parts[0], parts[1], parts[2]
				mtu, mtuErr := strconv.Atoi(strings.TrimSpace(mtuStr))
				if mtuErr != nil {
					log.Printf("[RAW] invalid MTU")
					return
				}
				nativeTun, nativeErr := createNativeRawTUN(tunName, lan, ip, mtu)
				if nativeErr != nil {
					log.Printf("[RAW] TUN: %v", nativeErr)
					if cfg.OnStatus != nil {
						cfg.OnStatus(StatusEvent{Kind: "error", Message: nativeErr.Error()})
					}
					return
				}
				context.AfterFunc(ctx, nativeTun.cleanup)
				disp.AttachTUN(nativeTun.file)
				if cfg.OnStatus != nil {
					cfg.OnStatus(StatusEvent{
						Kind:    "rawconf",
						Address: strings.TrimSpace(ip),
						DNS:     strings.TrimSpace(dnsCSV),
						MTU:     mtu,
						TunName: nativeTun.name,
					})
				}
				log.Printf("[RAW] TUN %s attached, traffic flowing", nativeTun.name)
				return
			}
			finalConf := rawConf
			if !strings.Contains(finalConf, "MTU =") {
				lines := strings.Split(finalConf, "\n")
				var newLines []string
				for _, line := range lines {
					newLines = append(newLines, line)
					if strings.TrimSpace(line) == "[Interface]" {
						newLines = append(newLines, "MTU = 1280")
					}
				}
				finalConf = strings.Join(newLines, "\n")
			}
			if mode == "vpn" {
				if err := startUserspaceWireGuardTUN(ctx, tunName, finalConf); err != nil {
					log.Printf("[WG] userspace TUN: %v", err)
					if cfg.OnStatus != nil {
						cfg.OnStatus(StatusEvent{Kind: "error", Message: err.Error()})
					}
					return
				}
			}
			if cfg.OnStatus != nil {
				cfg.OnStatus(StatusEvent{Kind: "wgconf", WGConfig: finalConf, TunName: tunName})
			}
		case <-ctx.Done():
		}
	}()

	var pauseFlag int32
	_ = atomic.LoadInt32(&pauseFlag)

	var wg sync.WaitGroup
	workerIDCounter := 1
	numGroups := (workers + workersPerGroup - 1) / workersPerGroup
	var prevWaitReady <-chan struct{}

	for g := 0; g < numGroups; g++ {
		isFirst := (g == 0)
		var myWaitReady <-chan struct{}
		var mySignalReady chan<- struct{}
		if g > 0 {
			myWaitReady = prevWaitReady
		}
		if g < numGroups-1 {
			ch := make(chan struct{})
			mySignalReady = ch
			prevWaitReady = ch
		}
		startIdx := g * workersPerGroup
		endIdx := startIdx + workersPerGroup
		if endIdx > workers {
			endIdx = workers
		}
		groupSize := endIdx - startIdx
		if groupSize <= 0 {
			continue
		}
		ids := make([]int, groupSize)
		for i := range ids {
			ids[i] = workerIDCounter
			workerIDCounter++
		}
		gID := g + 1
		var cc chan<- string
		if isFirst {
			cc = configCh
		}
		wg.Add(1)
		go func(groupID int, isFirstGroup bool, configChan chan<- string, workerIds []int, startHashIndex int, waitR <-chan struct{}, sigR chan<- struct{}) {
			defer wg.Done()
			WorkerGroup(ctx, groupID, startHashIndex, tp, peer, disp, localPort,
				isFirstGroup, configChan, workerIds, &pauseFlag, deviceID, cfg.Password, stats, waitR, sigR)
		}(gID, isFirst, cc, ids, g, myWaitReady, mySignalReady)
	}

	waitDone := make(chan struct{})
	go func() {
		wg.Wait()
		close(waitDone)
	}()
	select {
	case <-ctx.Done():
	case <-waitDone:
	}
	// Give workers a moment after cancel.
	select {
	case <-waitDone:
	case <-time.After(2 * time.Second):
	}
	close(configCh)
	select {
	case <-configDone:
	case <-time.After(2 * time.Second):
	}
	return ctx.Err()
}
