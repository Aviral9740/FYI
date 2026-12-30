package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidateRepo(t *testing.T) {
	tests := []struct {
		name      string
		repo      string
		wantOwner string
		wantName  string
		wantErr   bool
	}{
		{name: "valid repo", repo: "meshery/meshery", wantOwner: "meshery", wantName: "meshery"},
		{name: "missing slash", repo: "meshery", wantErr: true},
		{name: "empty owner", repo: "/meshery", wantErr: true},
		{name: "empty name", repo: "meshery/", wantErr: true},
		{name: "extra slash", repo: "a/b/c", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			owner, name, err := validateRepo(tc.repo)
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateRepo(%q) err = %v, wantErr = %v", tc.repo, err, tc.wantErr)
			}
			if !tc.wantErr && (owner != tc.wantOwner || name != tc.wantName) {
				t.Errorf("got (%q, %q), want (%q, %q)", owner, name, tc.wantOwner, tc.wantName)
			}
		})
	}
}

func TestParseIssues(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantNumbers []int
		wantErr     bool
	}{
		{
			name: "filters out pull requests",
			body: `[
				{"number": 10, "title": "Real issue", "html_url": "https://github.com/a/b/issues/10"},
				{"number": 11, "title": "A pull request", "html_url": "https://github.com/a/b/pull/11", "pull_request": {}},
				{"number": 12, "title": "Another issue", "html_url": "https://github.com/a/b/issues/12"}
			]`,
			wantNumbers: []int{10, 12},
		},
		{
			name:        "empty array",
			body:        `[]`,
			wantNumbers: nil,
		},
		{
			name:    "invalid json",
			body:    `{not-an-array`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseIssues(strings.NewReader(tc.body))
			if (err != nil) != tc.wantErr {
				t.Fatalf("parseIssues() err = %v, wantErr = %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if len(got) != len(tc.wantNumbers) {
				t.Fatalf("got %d issues, want %d", len(got), len(tc.wantNumbers))
			}
			for i, num := range tc.wantNumbers {
				if got[i].Number != num {
					t.Errorf("got[%d].Number = %d, want %d", i, got[i].Number, num)
				}
			}
		})
	}
}

func TestFetchIssues(t *testing.T) {
	tests := []struct {
		name       string
		repo       string
		token      string
		statusCode int
		body       string
		wantCount  int
		wantAuth   string
		wantErr    bool
	}{
		{
			name:       "success with token and PR filtering",
			repo:       "meshery/meshery",
			token:      "secret-tok",
			statusCode: http.StatusOK,
			body: `[
				{"number": 5, "title": "Bug", "html_url": "https://github.com/meshery/meshery/issues/5"},
				{"number": 6, "title": "PR", "html_url": "https://github.com/meshery/meshery/pull/6", "pull_request": {}}
			]`,
			wantCount: 1,
			wantAuth:  "Bearer secret-tok",
		},
		{
			name:       "unauthorized 401",
			repo:       "meshery/meshery",
			statusCode: http.StatusUnauthorized,
			wantErr:    true,
		},
		{
			name:       "rate limited 403",
			repo:       "meshery/meshery",
			statusCode: http.StatusForbidden,
			wantErr:    true,
		},
		{
			name:       "not found 404",
			repo:       "meshery/does-not-exist",
			statusCode: http.StatusNotFound,
			wantErr:    true,
		},
		{
			name:       "server error 500",
			repo:       "meshery/meshery",
			statusCode: http.StatusInternalServerError,
			wantErr:    true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotAuth string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotAuth = r.Header.Get("Authorization")
				w.WriteHeader(tc.statusCode)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			got, err := fetchIssues(context.Background(), srv.Client(), srv.URL, tc.repo, tc.token)
			if (err != nil) != tc.wantErr {
				t.Fatalf("fetchIssues() err = %v, wantErr = %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if len(got) != tc.wantCount {
				t.Errorf("got %d issues, want %d", len(got), tc.wantCount)
			}
			if gotAuth != tc.wantAuth {
				t.Errorf("Authorization header = %q, want %q", gotAuth, tc.wantAuth)
			}
		})
	}
}

func TestFetchAllIssues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/org/good1/issues":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`[{"number": 1, "title": "One", "html_url": "https://example.com/1"}]`))
		case "/repos/org/good2/issues":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`[
				{"number": 2, "title": "Two", "html_url": "https://example.com/2"},
				{"number": 3, "title": "PR", "html_url": "https://example.com/3", "pull_request": {}}
			]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	repos := []string{"org/good1", "org/good2", "org/missing"}
	results := fetchAllIssues(context.Background(), repos, srv.Client(), srv.URL, "tok")

	if len(results) != len(repos) {
		t.Fatalf("got %d results, want %d", len(results), len(repos))
	}

	byRepo := make(map[string]fetchResult, len(results))
	for _, res := range results {
		byRepo[res.Repo] = res
	}

	if r := byRepo["org/good1"]; r.Err != nil || len(r.Issues) != 1 {
		t.Errorf("org/good1: got issues=%d err=%v, want 1 issue and nil err", len(r.Issues), r.Err)
	}
	if r := byRepo["org/good2"]; r.Err != nil || len(r.Issues) != 1 {
		t.Errorf("org/good2: got issues=%d err=%v, want 1 issue (PR filtered) and nil err", len(r.Issues), r.Err)
	}
	if r := byRepo["org/missing"]; r.Err == nil {
		t.Errorf("org/missing: expected error for 404, got nil")
	}
}
