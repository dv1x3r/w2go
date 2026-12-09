package w2_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/dv1x3r/w2go/w2"
)

func TestUnixTimeJSON(t *testing.T) {
	tests := []struct {
		Input    w2.UnixTime
		Expected string
	}{
		{w2.UnixTime{}, `null`},
		{w2.UnixTime{Time: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}, `"2026-01-02T03:04:05Z"`},
	}

	for _, test := range tests {
		data, err := json.Marshal(test.Input)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != test.Expected {
			t.Fatalf("got %s, want %s", data, test.Expected)
		}

		var back w2.UnixTime
		if err := json.Unmarshal(data, &back); err != nil {
			t.Fatal(err)
		}
		if !back.Equal(test.Input.Time) {
			t.Fatalf("round trip: got %v, want %v", back.Time, test.Input.Time)
		}
	}
}
