package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

type label struct {
	Name string `json:"name"`
}

type assignees struct {
	User string `json:"login"`
}

type issue struct {
	URL         string      `json:"html_url"`
	Number      int         `json:"number"`
	Title       string      `json:"title"`
	State       string      `json:"state"`
	Labels      []label     `json:"labels"`
	Assignee    []assignees `json:"assignees"`
	PullRequest *struct{}   `json:"pull_request"`
}

type fetchResult struct {
	Repo   string
	Issues []issue
	Err    error
}

func validateRepo(repo string) (owner, name string, err error) {
	parts := strings.Split(repo, "/")
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid repository name: %q, expected format: owner/repo", repo)
	}
	owner = strings.TrimSpace(parts[0])
	name = strings.TrimSpace(parts[1])
	if owner == "" || name == "" {
		return "", "", fmt.Errorf("invalid repository name: %q, expected format: owner/repo", repo)
	}
	if strings.ContainsAny(owner, " \t\n") || strings.ContainsAny(name, " \t\n") {
		return "", "", fmt.Errorf("invalid repository name: %q, expected format: owner/repo", repo)
	}
	return owner, name, nil
}

func parseIssues(r io.Reader) ([]issue, error) {
	var raw []issue
	if err := json.NewDecoder(r).Decode(&raw); err != nil {
		return nil, fmt.Errorf("repo issues: %w", err)
	}
	issues := make([]issue, 0, len(raw))
	for _, item := range raw {
		if item.PullRequest == nil {
			issues = append(issues, item)
		}
	}
	return issues, nil
}

func fetchIssues(ctx context.Context, client *http.Client, baseURL, repo, token string) ([]issue, error) {

	owner, name, err := validateRepo(repo)
	if err != nil {
		return nil, err
	}
	url := fmt.Sprintf("%s/repos/%s/%s/issues?state=open&sort=created&direction=desc", strings.TrimRight(baseURL, "/"), owner, name)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "fyi-cli")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get repo %s: %w", repo, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			return nil, fmt.Errorf("fetch repo %s: unauthorized (invalid or expired GITHUB_TOKEN)", repo)
		case http.StatusNotFound:
			return nil, fmt.Errorf("repository %q not found", repo)
		case http.StatusForbidden:
			return nil, fmt.Errorf("fetch repo %s: forbidden(possible Github API rate limiting)", repo)
		default:
			return nil, fmt.Errorf("fetch repo %s: unexpected status %d", repo, resp.StatusCode)
		}
	}
	issues, err := parseIssues(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("fetch repo %s: %w", repo, err)
	}
	return issues, nil
}

func fetchAllIssues(ctx context.Context, repos []string, client *http.Client, baseURL, repo, token string) []fetchResult {
	ch := make(chan fetchResult, len(repos))
	var wg sync.WaitGroup
	for _, repo := range repos {
		wg.Add(1)
		go func(r string) {
			defer wg.Done()
			temp, err := fetchIssues(ctx, client, baseURL, r, token)
			ch <- fetchResult{Repo: r, Issues: temp, Err: err}
		}(repo)
	}
	wg.Wait()
	close(ch)
	results := make([]fetchResult, 0, len(repos))
	for item := range ch {
		results = append(results, item)
	}
	return results
}
