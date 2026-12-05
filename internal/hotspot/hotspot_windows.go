//go:build windows

package hotspot

import (
	"context"
	_ "embed"
	"github.com/Utsav-X-bit/skein/internal/winps"
	"time"
)

//go:embed hotspot.ps1
var script string

//go:embed network.ps1
var networkScript string

func run(ctx context.Context, action string, r StartRequest) (Status, error) {
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	var out Status
	err := winps.Run(ctx, networkScript+"\n"+script, struct {
		Action   string `json:"action"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}{action, r.Name, r.Password}, &out)
	return out, err
}
