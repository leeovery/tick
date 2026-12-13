package cli

import (
	"testing"
	"time"
)

// testClock is the clock every test App reads. Its instant lies off UTC and
// off the second, so a stamped timestamp shows both the conversion and the
// truncation, and after every seeded timestamp, as a real stamp would be.
func testClock() time.Time {
	return time.Date(2030, 6, 15, 11, 30, 45, 987654321, time.FixedZone("UTC+2", 2*60*60))
}

// testStamp is the timestamp a command stamps under testClock.
var testStamp = time.Date(2030, 6, 15, 9, 30, 45, 0, time.UTC)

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
