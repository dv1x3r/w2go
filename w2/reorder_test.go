package w2_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/dv1x3r/w2go/w2"
)

func TestGridReorderRequest(t *testing.T) {
	t.Run("JSONRoundTrip", func(t *testing.T) {
		tests := []struct {
			InputJSON    string
			Expected     w2.ReorderGridRequest
			ExpectedJSON string
		}{
			{
				InputJSON:    `{"recid": 1, "moveBefore": 42}`,
				Expected:     w2.ReorderGridRequest{RecID: 1, MoveBefore: 42, Bottom: false},
				ExpectedJSON: `{"recid":1,"moveBefore":42}`,
			},
			{
				InputJSON:    `{"recid": 2, "moveBefore": "bottom"}`,
				Expected:     w2.ReorderGridRequest{RecID: 2, Bottom: true},
				ExpectedJSON: `{"recid":2,"moveBefore":"bottom"}`,
			},
		}

		for _, test := range tests {
			var req w2.ReorderGridRequest
			err := json.Unmarshal([]byte(test.InputJSON), &req)
			if err != nil {
				t.Errorf("❌ Unmarshal error for input %s: %v", test.InputJSON, err)
				continue
			}

			if req != test.Expected {
				t.Errorf("❌ Unexpected struct for input %s:\n  got:  %+v\n  want: %+v", test.InputJSON, req, test.Expected)
				continue
			}

			output, err := json.Marshal(req)
			if err != nil {
				t.Errorf("❌ Marshal error for input %s: %v", test.InputJSON, err)
				continue
			}

			if string(output) != test.ExpectedJSON {
				t.Errorf("❌ Unexpected output JSON:\n  got:  %s\n  want: %s", output, test.ExpectedJSON)
			}
		}
	})
}

func TestReorderGridRequestApply(t *testing.T) {
	t.Run("Apply", func(t *testing.T) {
		tests := []struct {
			Input         []int
			Request       w2.ReorderGridRequest
			Expected      []int
			ExpectedError bool
		}{
			{
				Input:    []int{1, 2, 3, 4, 5},
				Request:  w2.ReorderGridRequest{RecID: 2, MoveBefore: 4},
				Expected: []int{1, 3, 2, 4, 5},
			},
			{
				Input:    []int{1, 2, 3, 4, 5},
				Request:  w2.ReorderGridRequest{RecID: 4, MoveBefore: 1},
				Expected: []int{4, 1, 2, 3, 5},
			},
			{
				Input:    []int{1, 2, 3, 4, 5},
				Request:  w2.ReorderGridRequest{RecID: 3, Bottom: true},
				Expected: []int{1, 2, 4, 5, 3},
			},
			{
				Input:         []int{1, 2, 3},
				Request:       w2.ReorderGridRequest{RecID: 9, MoveBefore: 1},
				ExpectedError: true,
			},
			{
				Input:         []int{1, 2, 3},
				Request:       w2.ReorderGridRequest{RecID: 2, MoveBefore: 9},
				ExpectedError: true,
			},
			{
				Input:         []int{},
				Request:       w2.ReorderGridRequest{RecID: 1, MoveBefore: 2},
				ExpectedError: true,
			},
		}

		for _, test := range tests {
			sortedArray := make([]int, len(test.Input))
			copy(sortedArray, test.Input)

			err := test.Request.Apply(sortedArray)
			if err != nil {
				if !test.ExpectedError {
					t.Errorf("❌ Unexpected error for:\n  input: %v, %+v\n  error: %v",
						test.Input, test.Request, err)
				}
				continue
			}

			if test.ExpectedError {
				t.Errorf("❌ Expected error, but got none for:\n  input: %v, %+v",
					test.Input, test.Request)
				continue
			}

			if !slices.Equal(sortedArray, test.Expected) {
				t.Errorf("❌ Unexpected result for:\n  input: %v, %+v\n  got:   %v\n  want:  %v",
					test.Input, test.Request, sortedArray, test.Expected)
			}
		}
	})
}
