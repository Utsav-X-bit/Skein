//go:build windows

package hotspot

import (
	"context"
	_ "embed"
	"errors"
	"time"
)

//go:embed nativehost.ps1
var nativeProgram string

//go:embed nativeap.cs
var nativeSource string

//go:embed network.ps1
var networkScript string

var nativeGate = make(chan struct{}, 1)
var currentHost *nativeProcess

func run(ctx context.Context, action string, r StartRequest) (Status, error) {
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	select {
	case nativeGate <- struct{}{}:
		defer func() { <-nativeGate }()
	case <-ctx.Done():
		return Status{}, ctx.Err()
	}
	if currentHost == nil {
		if action == "stop" {
			return Status{Supported: true, State: "off", Clients: []Client{}}, nil
		}
		var err error
		currentHost, err = startNativeProcess(ctx, nativeProgram, nativeSource)
		if err != nil {
			return Status{}, err
		}
	}
	response, err := currentHost.exchange(ctx, struct {
		Action   string `json:"action"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}{action, r.Name, r.Password})
	if err != nil {
		var applicationError *nativeApplicationError
		if !errors.As(err, &applicationError) {
			currentHost.abort()
			currentHost = nil
		}
		return Status{}, err
	}
	if response.Status == nil {
		currentHost.abort()
		currentHost = nil
		return Status{}, errors.New("invalid native hotspot response")
	}
	return *response.Status, nil
}

func closeHost(ctx context.Context) error {
	select {
	case nativeGate <- struct{}{}:
		defer func() { <-nativeGate }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if currentHost == nil {
		return nil
	}
	p := currentHost
	currentHost = nil
	p.input.Close()
	select {
	case <-p.done:
	case <-ctx.Done():
		p.abort()
		return ctx.Err()
	case <-time.After(3 * time.Second):
	}
	p.abort()
	return nil
}
