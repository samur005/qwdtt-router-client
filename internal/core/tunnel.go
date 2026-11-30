package core

import (
	"context"
	"strings"

	"github.com/samur005/qwdtt-router-client/internal/core/datapath"
	"github.com/samur005/qwdtt-router-client/internal/profiles"
)

// Config is the adapter view of a tunnel start request.
type Config struct {
	Peer         string
	Password     string
	DeviceID     string
	Hashes       []string
	Workers      int
	Mode         string // raw / rawtun / wireguard / vpn
	Listen       string
	TunName      string
	LANInterface string
	DNS          string
	Obfs         string
	OnStatus     func(Status)
}

// Status is a datapath event with secrets already stripped from Message.
type Status struct {
	Kind     string
	Address  string
	DNS      string
	MTU      int
	TunName  string
	Message  string
	HasWGConf bool
}

// Tunnel is the real datapath contract. Implementations must not fake a live tunnel.
type Tunnel interface {
	Start(ctx context.Context, cfg Config) error
}

// DatapathTunnel starts the GPL qWDTT datapath (VK TURN + TUN). It requires a
// reachable qWDTT server and, for RAW/WG TUN modes, /dev/net/tun on the host.
type DatapathTunnel struct{}

func (DatapathTunnel) Start(ctx context.Context, cfg Config) error {
	rc := datapath.RunConfig{
		Peer:         cfg.Peer,
		Password:     cfg.Password,
		DeviceID:     cfg.DeviceID,
		Hashes:       cfg.Hashes,
		Workers:      cfg.Workers,
		Mode:         cfg.Mode,
		Listen:       cfg.Listen,
		TunName:      cfg.TunName,
		LANInterface: cfg.LANInterface,
		DNS:          cfg.DNS,
		Obfs:         cfg.Obfs,
		// Keenetic installs its own table/mark set; never let upstream 51820 land.
		ApplyOpenWrtPolicyRoutes: false,
	}
	if cfg.OnStatus != nil {
		rc.OnStatus = func(ev datapath.StatusEvent) {
			cfg.OnStatus(Status{
				Kind:      ev.Kind,
				Address:   ev.Address,
				DNS:       ev.DNS,
				MTU:       ev.MTU,
				TunName:   ev.TunName,
				Message:   profiles.MaskText(ev.Message),
				HasWGConf: strings.TrimSpace(ev.WGConfig) != "",
			})
		}
	}
	return datapath.Start(ctx, rc)
}
