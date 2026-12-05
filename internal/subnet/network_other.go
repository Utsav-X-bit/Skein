//go:build !windows

package subnet

import (
	"context"
	"fmt"
	"net/netip"
	"runtime"
)

func ConfigureHost(_ context.Context, c Config, _ string, _ netip.Prefix, _ string) (func() error, error) {
	if runtime.GOOS == "android" && len(c.Accepted) > 0 {
		return nil, fmt.Errorf("Android subnet reception is not supported in this milestone")
	}
	if c.LocalPrefix != "" {
		return nil, fmt.Errorf("managed hotspot forwarding is currently Windows-only")
	}
	return func() error { return nil }, nil
}
