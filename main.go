package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

const githubBaseURL = "https://api.github.com"
const notifyURL = "https://ntfy.sh"

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

}

func run() error {
	reposFlag := flag.String("repo", "", "comma-separated names of github repos in owner/name format(required)")
	topic := flag.String("topic", "", "ntfy.sh topic name(required)")
	statePath := flag.String("path", "state.json", "path to json file containing the state of the repos")
	timeout := flag.Duration("timeout", 30*time.Second, "overall timeout for the run")
	flag.Parse()
	repos := parseRepos(*reposFlag)

	if len(repos) == 0 {
		return fmt.Errorf("-repos is required (e.g. -repos owner/repo1,owner/repo2)")
	}
	if strings.TrimSpace(*topic) == "" {
		return fmt.Errorf("-topic is required")
	}
	token := os.Getenv("GITHUB_TOKEN")

	state, err := loadState(*statePath)
	if err != nil {
		return fmt.Errorf("load state: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	client := &http.Client{Timeout: 15 * time.Second}
	results := fetchAllIssues(ctx, repos, client, githubBaseURL, token)

	var hadErr bool
	for _, res := range results {
		if res.Err != nil {
			hadErr = true
			fmt.Fprintf(os.Stderr, "Failed to fetch %s: %v", res.Repo, res.Err)
			continue
		}
		newIssues := diffCheck(state, res.Repo, res.Issues)
		if len(newIssues) == 0 {
			fmt.Fprintf(os.Stderr, "%s: No new issues found (latest seen: #%d)", res.Repo, state[res.Repo])
			continue
		}
		for _, item := range newIssues {
			if err := sendNotification(ctx, client, notifyURL, res.Repo, *topic, item); err != nil {
				fmt.Fprintf(os.Stderr, "failed to notify %s#%d: %v\n", res.Repo, item.Number, err)
				hadErr = true
				continue
			}
			fmt.Printf("notified: %s#%d — %s\n", res.Repo, item.Number, item.Title)
		}
	}

	if err := saveState(*statePath, state); err != nil {
		return fmt.Errorf("save state: %w", err)
	}

	if hadErr {
		return fmt.Errorf("completed with errors (see stderr)")
	}
	return nil

}

func parseRepos(repos string) []string {
	parts := strings.Split(repos, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			result = append(result, p)
		}
	}
	return result
}
