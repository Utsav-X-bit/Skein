package services

import (
	"context"
	"encoding/json"
	"github.com/Utsav-X-bit/skein/internal/hotspot"
	"github.com/Utsav-X-bit/skein/internal/subnet"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestHotspotSaveReconnectAndFailureRecovery(t *testing.T) {
	for _, tc := range []struct {
		name, state string
		fail        bool
		actions     []string
	}{
		{"active", "connected", false, []string{"disconnect", "save", "connect"}},
		{"failed save restores old connection", "connected", true, []string{"disconnect", "save", "connect"}},
		{"paused stays paused", "paused", false, []string{"save"}},
		{"changing is rejected", "connecting", true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := defaultClient
			t.Cleanup(func() { defaultClient = old })
			var actions []string
			defaultClient = &Client{base: "http://skein", hc: &http.Client{Transport: recoveryTransport(func(r *http.Request) (*http.Response, error) {
				body := `{}`
				status := http.StatusOK
				switch r.URL.Path {
				case "/api/v1/status":
					body = `{"connection":{"state":"` + tc.state + `"}}`
				case "/api/v1/connection":
					var action map[string]string
					if err := json.NewDecoder(r.Body).Decode(&action); err != nil {
						t.Fatal(err)
					}
					actions = append(actions, action["action"])
				case "/api/v1/subnet":
					actions = append(actions, "save")
					if tc.fail {
						status = http.StatusBadRequest
						body = `{"code":"validation_failed","message":"overlapping network"}`
					}
				default:
					t.Fatalf("unexpected endpoint %s", r.URL.Path)
				}
				return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
			})}}
			err := (&HotspotService{}).Save(context.Background(), subnet.Config{})
			if (err != nil) != tc.fail {
				t.Fatalf("error = %v", err)
			}
			if !reflect.DeepEqual(actions, tc.actions) {
				t.Fatalf("actions=%v want=%v", actions, tc.actions)
			}
		})
	}
}

type fakeHotspotDevice struct {
	stopped, closed bool
	status          *hotspot.Status
}

func (f *fakeHotspotDevice) Read(context.Context) (hotspot.Status, error) {
	if f.status != nil {
		return *f.status, nil
	}
	return hotspot.Status{State: "on", Managed: true}, nil
}
func (f *fakeHotspotDevice) Start(context.Context, hotspot.StartRequest) (hotspot.Status, error) {
	return hotspot.Status{State: "on", Managed: true}, nil
}
func (f *fakeHotspotDevice) Stop(ctx context.Context) (hotspot.Status, error) {
	if ctx.Err() != nil {
		return hotspot.Status{}, ctx.Err()
	}
	f.stopped = true
	return hotspot.Status{State: "off"}, nil
}
func (f *fakeHotspotDevice) Close(context.Context) error { f.closed = true; return nil }

func TestHotspotStopStillReleasesAPWhenDaemonUnavailable(t *testing.T) {
	old := defaultClient
	t.Cleanup(func() { defaultClient = old })
	defaultClient = &Client{base: "http://skein", hc: &http.Client{Transport: recoveryTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("daemon unavailable")), Header: make(http.Header)}, nil
	})}}
	fake := &fakeHotspotDevice{}
	service := &HotspotService{device: fake, owned: true}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	state, err := service.Stop(ctx)
	if err == nil || !fake.stopped || state.State != "off" || service.owned {
		t.Fatalf("failed to release AP after daemon/caller failure: %+v %v", state, err)
	}
}
func TestHotspotShutdownOnlyClearsSharingIfOwned(t *testing.T) {
	old := defaultClient
	t.Cleanup(func() { defaultClient = old })
	for _, owned := range []bool{false, true} {
		calls := 0
		defaultClient = &Client{base: "http://skein", hc: &http.Client{Transport: recoveryTransport(func(*http.Request) (*http.Response, error) {
			calls++
			return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("unavailable")), Header: make(http.Header)}, nil
		})}}
		fake := &fakeHotspotDevice{}
		service := &HotspotService{device: fake, owned: owned}
		err := service.ServiceShutdown()
		if !fake.closed || (owned && (err == nil || calls != 1)) || (!owned && (err != nil || calls != 0)) {
			t.Fatalf("ownership %v: calls=%d closed=%v error=%v", owned, calls, fake.closed, err)
		}
	}
}
func TestHotspotStopPreservesRemoteApprovals(t *testing.T) {
	old := defaultClient
	t.Cleanup(func() { defaultClient = old })
	var saved subnet.Config
	defaultClient = &Client{base: "http://skein", hc: &http.Client{Transport: recoveryTransport(func(r *http.Request) (*http.Response, error) {
		body := `{}`
		if r.URL.Path == "/api/v1/subnet" && r.Method == "GET" {
			body = `{"local_prefix":"192.168.137.0/24","interface":"hotspot","accepted":[{"peer":"0000000000000002","prefix":"192.168.50.0/24"}]}`
		}
		if r.URL.Path == "/api/v1/status" {
			body = `{"connection":{"state":"paused"}}`
		}
		if r.URL.Path == "/api/v1/subnet" && r.Method == "PUT" {
			if err := json.NewDecoder(r.Body).Decode(&saved); err != nil {
				t.Fatal(err)
			}
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	fake := &fakeHotspotDevice{}
	service := &HotspotService{device: fake, owned: true}
	if _, err := service.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !fake.stopped || saved.LocalPrefix != "" || saved.Interface != "" || len(saved.Accepted) != 1 || saved.Accepted[0].Peer != "0000000000000002" {
		t.Fatalf("lost approval or local cleanup: %+v", saved)
	}
}

func TestHotspotConfigExplainsOldDaemon(t *testing.T) {
	old := defaultClient
	t.Cleanup(func() { defaultClient = old })
	defaultClient = &Client{base: "http://skein", hc: &http.Client{Transport: recoveryTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 404, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("404 page not found\n"))}, nil
	})}}
	_, err := (&HotspotService{}).Config(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Update the installed daemon") {
		t.Fatalf("missing daemon update guidance: %v", err)
	}
}

func TestHotspotReappliesOnlyPreviouslyApprovedNetworkOnce(t *testing.T) {
	for _, state := range []string{"connected", "paused", "not-approved", "different-interface"} {
		t.Run(state, func(t *testing.T) {
			old := defaultClient
			t.Cleanup(func() { defaultClient = old })
			var actions []string
			defaultClient = &Client{base: "http://skein", hc: &http.Client{Transport: recoveryTransport(func(r *http.Request) (*http.Response, error) {
				body := `{}`
				switch r.URL.Path {
				case "/api/v1/subnet":
					if r.Method == "GET" {
						body = `{"local_prefix":"192.168.137.0/24","interface":"hotspot","accepted":[]}`
						if state == "not-approved" {
							body = `{"local_prefix":"","interface":"","accepted":[]}`
						}
						if state == "different-interface" {
							body = `{"local_prefix":"192.168.137.0/24","interface":"other LAN","accepted":[]}`
						}
					} else {
						actions = append(actions, "save")
					}
				case "/api/v1/status":
					body = `{"connection":{"state":"` + state + `"}}`
				case "/api/v1/connection":
					var command map[string]string
					json.NewDecoder(r.Body).Decode(&command)
					actions = append(actions, command["action"])
				default:
					t.Fatalf("unexpected API call %s", r.URL.Path)
				}
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
			})}}
			fake := &fakeHotspotDevice{status: &hotspot.Status{State: "on", Managed: true, Prefix: "192.168.137.0/24", Interface: "hotspot"}}
			service := &HotspotService{device: fake, owned: true, prepare: true}
			for i := 0; i < 2; i++ {
				if _, err := service.Status(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			want := []string{"save"}
			if state == "not-approved" || state == "different-interface" {
				want = nil
			}
			if state == "connected" {
				want = []string{"disconnect", "save", "connect"}
			}
			if !reflect.DeepEqual(actions, want) {
				t.Fatalf("actions %v, want %v", actions, want)
			}
		})
	}
}
