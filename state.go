package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

func loadState(path string) (map[string]int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]int{}, nil
		}
		return nil, fmt.Errorf("read state %s: %w", path, err)
	}
	var stream map[string]int
	if err := json.Unmarshal(data, &stream); err != nil {
		return nil, fmt.Errorf("parse state %s: %w", path, err)
	}
	if stream == nil {
		stream = map[string]int{}
	}
	return stream, nil
}

func saveState(path string, stream map[string]int) error {
	data, err := json.MarshalIndent(stream, "", " ")
	if err != nil {
		return fmt.Errorf("save state %s: %w", path, err)
	}
	if err = os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("save state %s: %w", path, err)
	}
	return nil
}

func diffCheck(state map[string]int, repo string, issues []issue) []issue {
	lastSeen, seen := state[repo]

	maxNum := lastSeen
	var newIssues []issue
	for _, item := range issues {
		if item.Number > maxNum {
			maxNum = item.Number
		}
		if seen && item.Number > lastSeen {
			newIssues = append(newIssues, item)
		}
	}
	if len(issues) > 0 && !seen {
		state[repo] = maxNum
	}
	return newIssues
}
