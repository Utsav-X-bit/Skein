//go:build !windows

package services

import (
	"context"
	"fmt"
)

func openHotspotSettings(context.Context) error {
	return fmt.Errorf("Windows hotspot settings are unavailable on this platform")
}
