//go:build linux && !android && !openwrt

package datapath

import (
	"context"
	"fmt"
	"log"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun"
)

// startUserspaceWireGuardTUN brings up wireguard-go on a kernel TUN device
// (no kmod-wireguard required). The GETCONF endpoint in the config is used
// as-is (typically a local listen address that the dispatcher relays).
func startUserspaceWireGuardTUN(ctx context.Context, name, conf string) error {
	cfg, err := parseWgQuick(conf)
	if err != nil {
		return fmt.Errorf("parse WG config: %w", err)
	}
	if name == "" {
		name = "qwdtt0"
	}
	mtu := cfg.mtu
	if mtu == 0 {
		mtu = 1280
	}
	tunDev, err := tun.CreateTUN(name, mtu)
	if err != nil {
		return fmt.Errorf("create TUN %s: %w", name, err)
	}
	dev := device.NewDevice(tunDev, conn.NewDefaultBind(), device.NewLogger(device.LogLevelError, "[WG-TUN] "))
	if err := dev.IpcSet(cfg.ipcRequest()); err != nil {
		dev.Close()
		return fmt.Errorf("IpcSet: %w", err)
	}
	if err := dev.Up(); err != nil {
		dev.Close()
		return fmt.Errorf("WG up: %w", err)
	}
	for _, addr := range cfg.addresses {
		prefix := "32"
		if addr.BitLen() == 128 {
			prefix = "128"
		}
		_ = runNativeCommand("ip", "addr", "replace", addr.String()+"/"+prefix, "dev", name)
	}
	_ = runNativeCommand("ip", "link", "set", "dev", name, "mtu", fmt.Sprintf("%d", mtu), "up")
	context.AfterFunc(ctx, func() {
		dev.Close()
		_ = runNativeCommand("ip", "link", "del", name)
	})
	log.Printf("[WG-TUN] userspace WireGuard up on %s", name)
	return nil
}
