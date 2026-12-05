package services

import (
	"context"
	"encoding/json"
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
