package testutil

import "time"

// Stamp is the timestamp a command stamps under the tests' clock, which reads
// this instant off UTC and off the second.
var Stamp = time.Date(2030, 6, 15, 9, 30, 45, 0, time.UTC)
