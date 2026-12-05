package hotspot

import "testing"

func TestStartMustReportRunning(t *testing.T) {
	for _, state := range []string{"off", "intransition", "unknown", ""} {
		if confirmStarted(Status{Supported: true, State: state}) == nil {
			t.Fatalf("accepted false success: %q", state)
		}
	}
	if err := confirmStarted(Status{Supported: true, State: "on"}); err != nil {
		t.Fatal(err)
	}
}

func TestCredentials(t *testing.T) {
	for _, r := range []StartRequest{{"Skein", "password1"}, {"My Wi-Fi", "p'`$; word"}} {
		if err := Validate(r); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range []StartRequest{{"", "password1"}, {"Skein", "short"}, {"bad\nname", "password1"}, {"Skein", "password\n"}, {"Skein", "pässword"}} {
		if Validate(r) == nil {
			t.Fatalf("invalid credentials accepted (name length %d)", len(r.Name))
		}
	}
}
