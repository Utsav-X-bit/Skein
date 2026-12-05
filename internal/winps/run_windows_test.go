//go:build windows

package winps

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestJSONInputIsDataAndPreservesUnicode(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	in := map[string]string{"value": "Wi-Fi café ' ` $([Environment]::Exit(99))"}
	var out map[string]string
	if err := Run(ctx, `$inputData | ConvertTo-Json -Compress`, in, &out); err != nil {
		t.Fatal(err)
	}
	if out["value"] != in["value"] {
		t.Fatal("data was not preserved")
	}
}

func TestFailureReturnsMessageWithoutPowerShellXML(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := Run(ctx, `throw 'Internet Connection Sharing (SharedAccess) stopped.'`, nil, nil)
	if err == nil {
		t.Fatal("expected a failed operation")
	}
	message := err.Error()
	if !strings.Contains(message, "Internet Connection Sharing (SharedAccess) stopped.") {
		t.Fatalf("message lost: %s", message)
	}
	for _, markup := range []string{"CLIXML", "<Objs", "_x000D_", "CategoryInfo", "At line:"} {
		if strings.Contains(message, markup) {
			t.Fatalf("PowerShell formatting leaked: %s", message)
		}
	}
}
