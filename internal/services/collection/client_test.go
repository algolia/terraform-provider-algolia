package collection

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/algolia/terraform-provider-algolia/internal/algoliawait"
)

// Query once on failure, before Terraform destroys the index.
func (c *Client) TestPublicationStatus(ctx context.Context, indexName string) string {
	req, err := c.newRequest(ctx, http.MethodGet, "/1/collections?"+url.Values{"indexName": {indexName}}.Encode(), nil)
	if err != nil {
		return "could not build publication status request"
	}
	var result struct {
		Collections []struct{ Name, Status string }
		Error       string
		PushTaskID  string
	}
	if err := c.do(req, &result); err != nil {
		return "could not read publication status: " + publicTestError(err).Error()
	}
	status := "not found"
	for _, entry := range result.Collections {
		if entry.Name == "Featured" {
			switch entry.Status {
			case "COMMITTED", "COMMITTING", "TO_COMMIT", "UNKNOWN":
				status = entry.Status
			default:
				status = "unrecognized"
			}
			break
		}
	}
	return fmt.Sprintf("Featured: %s, push task present: %t, publication error present: %t", status, result.PushTaskID != "", result.Error != "")
}

// API error bodies and transport errors can include private details in public CI logs.
func publicTestError(err error) error {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return fmt.Errorf("HTTP %d", apiErr.StatusCode)
	}
	return errors.New("request failed without an HTTP status")
}

func TestPublicationDiagnosticsOmitRemoteDetails(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   string
	}{
		{200, `{"collections":[{"name":"Featured","status":"private status"}],"error":"private detail","pushTaskId":"private ID"}`, "Featured: unrecognized, push task present: true, publication error present: true"},
		{403, `{"message":"private detail"}`, "could not read publication status: HTTP 403"},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, tc.body)
		}))
		client := NewClient("test", "test", "test")
		client.baseURL = server.URL
		got := client.TestPublicationStatus(t.Context(), "test")
		server.Close()
		if got != tc.want {
			t.Errorf("HTTP %d: unexpected publication diagnostic", tc.status)
		}
	}
}

// Publication provisions a connector that outlives the Collection and its index.
func (c *Client) RemoveTestConnector(ctx context.Context, indexName string) error {
	path := "/1/collections/" + url.PathEscape(indexName) + "/connector"
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		var body any
		if method == http.MethodPut {
			body = map[string]bool{"enabled": false}
		}
		var lastRetry error
		err := algoliawait.Within(ctx, "connector cleanup on "+indexName, 2*time.Minute, func(ctx context.Context) (bool, error) {
			req, err := c.newRequest(ctx, method, path, body)
			if err != nil {
				return false, publicTestError(err)
			}
			err = c.do(req, nil)
			var apiErr *APIError
			if errors.As(err, &apiErr) {
				switch status := apiErr.StatusCode; {
				case status == http.StatusNotFound:
					return true, nil
				case status == http.StatusConflict, status == http.StatusTooManyRequests, status >= 500 && status < 600:
					lastRetry = publicTestError(err)
					return false, nil
				}
			}
			if err != nil {
				return false, publicTestError(err)
			}
			return true, nil
		})
		if err != nil {
			if lastRetry != nil {
				return fmt.Errorf("%s connector: %w (last retry: %w)", method, err, lastRetry)
			}
			return fmt.Errorf("%s connector: %w", method, err)
		}
	}
	return nil
}

func TestGetCollectionPreservesStatusWhenBodyIsTruncated(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "partial")
	}))
	defer server.Close()
	client := NewClient("test", "test", "test")
	client.baseURL = server.URL
	_, err := client.GetCollection(t.Context(), "missing")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %v", err)
	}
}

func TestUpsertCollection(t *testing.T) {
	id := "448d21ab-5498-47b6-a67e-d284baee65ba"
	get := "GET /1/collections/" + id
	const post = "POST /1/collections"
	for _, tc := range []struct {
		name     string
		id       *string
		missing  bool
		requests []string
	}{
		{"create", nil, false, []string{post}},
		{"update", &id, false, []string{get, post}},
		{"missing", &id, true, []string{get}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests = append(requests, r.Method+" "+r.URL.Path)
				if tc.missing {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				_, _ = io.WriteString(w, `{"id":"`+id+`"}`)
			}))
			defer server.Close()
			client := NewClient("test", "test", "test")
			client.baseURL = server.URL
			result, err := client.UpsertCollection(t.Context(), &UpsertRequest{ID: tc.id})
			if !slices.Equal(requests, tc.requests) {
				t.Fatalf("requests: got %v, want %v", requests, tc.requests)
			}
			if tc.missing {
				var apiErr *APIError
				if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
					t.Fatalf("expected the lookup error, got %v", err)
				}
			} else if err != nil || result == nil || result.ID != id {
				t.Fatalf("unexpected upsert result: %v, %v", result, err)
			}
		})
	}
}

func TestVerifyIndexWhenGetOmitsIndexName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("indexName") == "incomplete" {
			_, _ = io.WriteString(w, `{}`)
			return
		}
		if r.Method != http.MethodGet || r.URL.Path != "/1/collections" ||
			q.Get("indexName") != "products" || q.Get("query") != "Featured & more" {
			t.Errorf("unexpected list request: %s %s", r.Method, r.URL)
		}
		switch q.Get("offset") {
		case "0":
			_, _ = io.WriteString(w, `{"totalCount":2,"collections":[{"id":"other"}]}`)
		case "1":
			_, _ = io.WriteString(w, `{"total":2,"items":[{"id":"target"}]}`)
		default:
			http.Error(w, "unexpected offset", http.StatusBadRequest)
		}
	}))
	defer server.Close()
	client := NewClient("test", "test", "test")
	client.baseURL = server.URL
	for _, id := range []string{"target", "missing"} {
		err := client.verifyIndex(t.Context(), "products", &CollectionResponse{ID: id, Name: "Featured & more"})
		if (err == nil) != (id == "target") {
			t.Errorf("verifyIndex(%q): %v", id, err)
		}
	}
	err := client.verifyIndex(t.Context(), "incomplete", &CollectionResponse{ID: "target"})
	if err == nil || !strings.Contains(err.Error(), "incomplete Collections list response") {
		t.Errorf("expected an incomplete-response error, got %v", err)
	}
}

func TestCollectionResponseRecordIDs(t *testing.T) {
	for _, body := range []string{
		`{"records":["a","b"]}`,
		`{"records":[{"objectId":"a","extra":"ignored"},{"objectId":"b"}]}`,
	} {
		var collection CollectionResponse
		if err := json.Unmarshal([]byte(body), &collection); err != nil {
			t.Fatal(err)
		}
		if ids := collection.RecordIDs(); !slices.Equal(ids, []string{"a", "b"}) {
			t.Errorf("%s: got IDs %v", body, ids)
		}
	}
}
