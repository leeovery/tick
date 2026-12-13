package cli

import (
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
