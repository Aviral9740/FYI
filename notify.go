package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

func sendNotification(ctx context.Context, client *http.Client, baseURL, repo, topic string, item issue) error {
	url := fmt.Sprintf("%s/%s", strings.TrimRight(baseURL, "/"), strings.TrimRight(topic, "/"))
	link := item.URL
	title := item.Title
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(title))
	if err != nil {
		return err
	}
	req.Header.Set("Title", fmt.Sprintf("New issue in %s (#%d)", repo, item.Number))
	req.Header.Set("Click", link)
	resp, err := client.Do(req)

	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		switch resp.StatusCode {
		case http.StatusTooManyRequests:
			return fmt.Errorf("too many requests")
		case http.StatusInternalServerError:
			return fmt.Errorf("internal server error")
		default:
			return fmt.Errorf("post notification %s: unexpected status %d", fmt.Sprintf("%s (#%d)", repo, item.Number), resp.StatusCode)
		}
	}
	return nil
}
