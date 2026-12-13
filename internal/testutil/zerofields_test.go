package testutil_test

import (
	"slices"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/testutil"
)

type leaf struct {
	Name string
	On   bool
}

type record struct {
	Title  string
	At     time.Time
	Leaves []leaf
	Best   *leaf
}

func TestZeroFields(t *testing.T) {
	full := func() record {
		return record{
			Title:  "set",
			At:     time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC),
			Leaves: []leaf{{Name: "a", On: true}},
			Best:   &leaf{Name: "b", On: true},
		}
	}
	tests := []struct {
		name  string
		input func() record
		want  []string
	}{
		{"reports nothing when every exported field is set", full, nil},
		{"names a zero top-level field", func() record {
			r := full()
			r.At = time.Time{}
			return r
		}, []string{"record.At"}},
		{"names a nil slice and a nil pointer", func() record {
			r := full()
			r.Leaves, r.Best = nil, nil
			return r
		}, []string{"record.Leaves", "record.Best"}},
		{"walks into each slice element", func() record {
			r := full()
			r.Leaves = append(r.Leaves, leaf{Name: "c"})
			return r
		}, []string{"record.Leaves[1].On"}},
		{"walks through a pointer", func() record {
			r := full()
			r.Best.Name = ""
			return r
		}, []string{"record.Best.Name"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := tt.input()

			got := testutil.ZeroFields(in)

			if !slices.Equal(got, tt.want) {
				t.Errorf("ZeroFields(%+v) = %q, want %q", in, got, tt.want)
			}
		})
	}
}
