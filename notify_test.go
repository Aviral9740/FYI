package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSendNotification(t *testing.T) {
	sample := issue{
		Number: 42,
		Title:  "Fix logger flag",
		URL:    "https://github.com/meshery/meshery/issues/42",
	}

	tests := []struct {
		name       string
		repo       string
		topic      string
		statusCode int
		wantErr    bool
	}{
		{
			name:       "success 200",
			repo:       "meshery/meshery",
			topic:      "fyi-test-topic",
			statusCode: http.StatusOK,
			wantErr:    false,
		},
		{
			name:       "rate limited 429",
			repo:       "meshery/meshery",
			topic:      "fyi-test-topic",
			statusCode: http.StatusTooManyRequests,
			wantErr:    true,
		},
		{
			name:       "internal server error 500",
			repo:       "meshery/meshery",
			topic:      "fyi-test-topic",
			statusCode: http.StatusInternalServerError,
			wantErr:    true,
		},
		{
			name:       "unexpected status 502",
			repo:       "meshery/meshery",
			topic:      "fyi-test-topic",
			statusCode: http.StatusBadGateway,
			wantErr:    true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotMethod, gotPath, gotTitle, gotClick, gotBody string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotMethod = r.Method
				gotPath = r.URL.Path
				gotTitle = r.Header.Get("Title")
				gotClick = r.Header.Get("Click")
				b, _ := io.ReadAll(r.Body)
				gotBody = string(b)
				w.WriteHeader(tc.statusCode)
			}))
			defer srv.Close()

			err := sendNotification(context.Background(), srv.Client(), srv.URL, tc.repo, tc.topic, sample)
			if (err != nil) != tc.wantErr {
				t.Fatalf("sendNotification() err = %v, wantErr = %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}

			if gotMethod != http.MethodPost {
				t.Errorf("method = %q, want POST", gotMethod)
			}
			if gotPath != "/"+tc.topic {
				t.Errorf("path = %q, want %q", gotPath, "/"+tc.topic)
			}
			if !strings.Contains(gotTitle, tc.repo) || !strings.Contains(gotTitle, "#42") {
				t.Errorf("Title header = %q, want it to contain %q and #42", gotTitle, tc.repo)
			}
			if gotClick != sample.URL {
				t.Errorf("Click header = %q, want %q", gotClick, sample.URL)
			}
			if gotBody != sample.Title {
				t.Errorf("body = %q, want %q", gotBody, sample.Title)
			}
		})
	}
}
