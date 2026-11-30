//go:build !linux || android || openwrt

package datapath

import (
	"context"
	"fmt"
)

func startUserspaceWireGuardTUN(context.Context, string, string) error {
	return fmt.Errorf("userspace WireGuard TUN is only available on Linux")
}
