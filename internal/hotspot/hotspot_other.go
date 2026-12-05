//go:build !windows

package hotspot

import "context"

func run(context.Context, string, StartRequest) (Status, error) {
	return Status{State: "unsupported", Reason: "Hotspot control is currently available on Windows only.", Clients: []Client{}}, nil
}
func closeHost(context.Context) error { return nil }
