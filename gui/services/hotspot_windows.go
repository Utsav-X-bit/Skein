//go:build windows

package services

import (
	"context"
	"github.com/Utsav-X-bit/skein/internal/winps"
	"time"
)

func openHotspotSettings(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return winps.Run(ctx, `Start-Process 'ms-settings:network-mobilehotspot'`, nil, nil)
}
