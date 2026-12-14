package cli

import (
	"strings"
	"testing"
	"time"
)

func TestInputNow(t *testing.T) {
	t.Run("it returns the clock's time in UTC truncated to the second", func(t *testing.T) {
		got := Input{Clock: testClock}.Now()

		if !got.Equal(testStamp) {
			t.Errorf("Now() = %v, want %v", got, testStamp)
		}
		if got.Location() != time.UTC {
			t.Errorf("Now() location = %v, want UTC", got.Location())
		}
	})
}

func TestInputAsJSON(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"list"}, "tick list --json"},
		{[]string{"--pretty", "ready", "--tag", "ui,api", "--toon"}, "tick ready --tag ui,api --json"},
		{[]string{"-v", "dep", "tree", "tick-a1b2c3"}, "tick -v dep tree tick-a1b2c3 --json"},
		{[]string{"list", "--parent", "it's here"}, `tick list --parent 'it'\''s here' --json`},
		{[]string{"show", "--", "--pretty"}, "tick show --json -- --pretty"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			if got := (Input{Args: tt.args}).asJSON(); got != tt.want {
				t.Errorf("Input{Args: %q}.asJSON() = %q, want %q", tt.args, got, tt.want)
			}
		})
	}
}
