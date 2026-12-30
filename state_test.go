package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDiffCheck(t *testing.T) {
	tests := []struct {
		name          string
		initialState  map[string]int
		repo          string
		issues        []issue
		wantNewNums   []int
		wantFinalSeen int
	}{
		{
			name:          "first run seeds silently",
			initialState:  map[string]int{},
			repo:          "meshery/meshery",
			issues:        []issue{{Number: 12}, {Number: 15}, {Number: 10}},
			wantNewNums:   nil,
			wantFinalSeen: 15,
		},
		{
			name:          "first run with zero issues",
			initialState:  map[string]int{},
			repo:          "meshery/meshery",
			issues:        []issue{},
			wantNewNums:   nil,
			wantFinalSeen: 0,
		},
		{
			name:          "already seen with newer issues",
			initialState:  map[string]int{"meshery/meshery": 10},
			repo:          "meshery/meshery",
			issues:        []issue{{Number: 12}, {Number: 11}, {Number: 10}, {Number: 8}},
			wantNewNums:   []int{12, 11},
			wantFinalSeen: 12,
		},
		{
			name:          "already seen with no new issues",
			initialState:  map[string]int{"meshery/meshery": 15},
			repo:          "meshery/meshery",
			issues:        []issue{{Number: 15}, {Number: 12}},
			wantNewNums:   nil,
			wantFinalSeen: 15,
		},
		{
			name:          "already seen with empty issues keeps state",
			initialState:  map[string]int{"meshery/meshery": 15},
			repo:          "meshery/meshery",
			issues:        []issue{},
			wantNewNums:   nil,
			wantFinalSeen: 15,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := diffCheck(tc.initialState, tc.repo, tc.issues)

			gotNums := make([]int, 0, len(got))
			for _, item := range got {
				gotNums = append(gotNums, item.Number)
			}

			if !slices.Equal(gotNums, tc.wantNewNums) {
				t.Errorf("new issues = %v, want %v", gotNums, tc.wantNewNums)
			}
			if tc.initialState[tc.repo] != tc.wantFinalSeen {
				t.Errorf("state[%q] = %d, want %d", tc.repo, tc.initialState[tc.repo], tc.wantFinalSeen)
			}
		})
	}
}

func TestLoadState(t *testing.T) {
	tests := []struct {
		name       string
		createFile bool
		content    string
		wantState  map[string]int
		wantErr    bool
	}{
		{
			name:       "missing file returns empty map",
			createFile: false,
			wantState:  map[string]int{},
			wantErr:    false,
		},
		{
			name:       "valid json",
			createFile: true,
			content:    `{"meshery/meshery": 42, "openSUSE/osc-mcp": 7}`,
			wantState:  map[string]int{"meshery/meshery": 42, "openSUSE/osc-mcp": 7},
			wantErr:    false,
		},
		{
			name:       "null json returns non-nil empty map",
			createFile: true,
			content:    `null`,
			wantState:  map[string]int{},
			wantErr:    false,
		},
		{
			name:       "corrupted json returns error",
			createFile: true,
			content:    `{bad json`,
			wantState:  nil,
			wantErr:    true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state.json")
			if tc.createFile {
				if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
			}

			got, err := loadState(path)
			if (err != nil) != tc.wantErr {
				t.Fatalf("loadState() err = %v, wantErr = %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if got == nil {
				t.Fatalf("loadState() returned nil map, want non-nil")
			}
			if !maps.Equal(got, tc.wantState) {
				t.Errorf("loadState() = %v, want %v", got, tc.wantState)
			}
		})
	}
}

func TestSaveState(t *testing.T) {
	tests := []struct {
		name    string
		badPath bool
		state   map[string]int
		wantErr bool
	}{
		{
			name:    "save populated state",
			badPath: false,
			state:   map[string]int{"meshery/meshery": 100, "openSUSE/osc-mcp": 12},
			wantErr: false,
		},
		{
			name:    "save empty state",
			badPath: false,
			state:   map[string]int{},
			wantErr: false,
		},
		{
			name:    "nonexistent directory returns error",
			badPath: true,
			state:   map[string]int{"meshery/meshery": 1},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state.json")
			if tc.badPath {
				path = filepath.Join(t.TempDir(), "does-not-exist", "state.json")
			}

			err := saveState(path, tc.state)
			if (err != nil) != tc.wantErr {
				t.Fatalf("saveState() err = %v, wantErr = %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}

			got, err := loadState(path)
			if err != nil {
				t.Fatalf("round-trip loadState() failed: %v", err)
			}
			if !maps.Equal(got, tc.state) {
				t.Errorf("round-trip state = %v, want %v", got, tc.state)
			}
		})
	}
}
