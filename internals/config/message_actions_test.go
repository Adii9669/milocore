package config

import "testing"

func TestMessageActionsRequiresOptIn(t *testing.T) {
	for _, value := range []string{"", "false", "1", "TRUE", "true"} {
		t.Setenv("FEATURE_MESSAGE_ACTIONS", value)
		if got := MessageActionsEnabled(); got != (value == "true") {
			t.Errorf("FEATURE_MESSAGE_ACTIONS=%q produced %t", value, got)
		}
	}
}
