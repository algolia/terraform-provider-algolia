// Package collection implements Terraform support for Algolia Collections.
package collection

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// APIError represents a non-2xx response from the Collections API.
type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("API error (HTTP %d): %s", e.StatusCode, e.Body)
}

// Client is a lightweight HTTP client for the Algolia Collections API.
type Client struct {
	appID     string
	apiKey    string
	userAgent string
	baseURL   string
	http      *http.Client
}

// NewClient creates a new Collections API client.
func NewClient(appID, apiKey, userAgent string) *Client {
	return &Client{
		appID:     appID,
		apiKey:    apiKey,
		userAgent: userAgent,
		baseURL:   "https://experiences.algolia.com",
		http: &http.Client{
			Timeout:       30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *Client) newRequest(ctx context.Context, method, path string, body any) (*http.Request, error) {
	// Collections uses a shared endpoint rather than an application subdomain.
	target := c.baseURL + path

	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshaling request body: %w", err)
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, target, bodyReader)
	if err != nil {
		return nil, err
	}

	req.Header.Set("X-Algolia-API-Key", c.apiKey)
	req.Header.Set("X-Algolia-Application-Id", c.appID)
	req.Header.Set("User-Agent", c.userAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return req, nil
}

func (c *Client) do(req *http.Request, result any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("executing request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// This body is displayed in Terraform's diagnostics.
		const maxErrorBytes = 4096
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxErrorBytes+1))
		if err != nil {
			return &APIError{StatusCode: resp.StatusCode, Body: "could not read error response: " + err.Error()}
		}
		detail := strconv.QuoteToGraphic(string(body[:min(len(body), maxErrorBytes)]))
		if len(body) > maxErrorBytes {
			detail += " [truncated]"
		}
		return &APIError{StatusCode: resp.StatusCode, Body: detail}
	}

	if result != nil {
		if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
			if err == io.EOF && req.Method == http.MethodDelete {
				return nil
			}
			return fmt.Errorf("unmarshaling response: %w", err)
		}
	}

	return nil
}

// Conditions mirrors the Conditions schema used in requests and responses.
// Each list contains AND clauses. An array within a clause is a disjunction.
type Conditions struct {
	FacetFilters   []any `json:"facetFilters,omitempty"`
	NumericFilters []any `json:"numericFilters,omitempty"`
}

// UpsertRequest is the request body for POST /1/collections.
type UpsertRequest struct {
	ID          *string     `json:"id,omitempty"`
	Name        *string     `json:"name,omitempty"`
	IndexName   *string     `json:"indexName,omitempty"`
	Description *string     `json:"description,omitempty"`
	Add         []string    `json:"add,omitempty"`
	Remove      []string    `json:"remove,omitempty"`
	Conditions  *Conditions `json:"conditions,omitempty"`
	Commit      *bool       `json:"commit,omitempty"`
}

// DeleteRequest is the request body for DELETE /1/collections/{id}.
type DeleteRequest struct {
	Commit *bool `json:"commit,omitempty"`
}

// CollectionRecord holds the object ID returned as a string by GET or as {"objectId":"…"} by POST.
type CollectionRecord struct {
	ObjectID string `json:"objectId"`
}

func (r *CollectionRecord) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return fmt.Errorf("record (string form): %w", err)
		}
		r.ObjectID = s
		return nil
	}
	var obj struct {
		ObjectID string `json:"objectId"`
	}
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return fmt.Errorf("record (object form): %w", err)
	}
	r.ObjectID = obj.ObjectID
	return nil
}

// CollectionResponse mirrors the Collection schema returned by the API.
type CollectionResponse struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	IndexName   string             `json:"indexName"`
	Description *string            `json:"description,omitempty"`
	CreatedAt   string             `json:"createdAt"`
	UpdatedAt   *string            `json:"updatedAt,omitempty"`
	Conditions  *Conditions        `json:"conditions,omitempty"`
	Records     []CollectionRecord `json:"records,omitempty"`
}

// RecordIDs extracts just the objectIDs from a response's records, in order.
func (r *CollectionResponse) RecordIDs() []string {
	if len(r.Records) == 0 {
		return nil
	}
	ids := make([]string, len(r.Records))
	for i, rec := range r.Records {
		ids[i] = rec.ObjectID
	}
	return ids
}

// UpsertCollection creates a Collection without an ID, or updates one after
// confirming its ID belongs to the configured app. The request sends record
// additions and removals; the response contains the full manual selection.
func (c *Client) UpsertCollection(ctx context.Context, req *UpsertRequest) (*CollectionResponse, error) {
	if req.ID != nil {
		if _, err := c.GetCollection(ctx, *req.ID); err != nil {
			return nil, fmt.Errorf("checking collection in application %q before update: %w", c.appID, err)
		}
	}
	httpReq, err := c.newRequest(ctx, http.MethodPost, "/1/collections", req)
	if err != nil {
		return nil, err
	}

	var resp CollectionResponse
	if err := c.do(httpReq, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetCollection retrieves a collection by ID.
func (c *Client) GetCollection(ctx context.Context, id string) (*CollectionResponse, error) {
	httpReq, err := c.newRequest(ctx, http.MethodGet, "/1/collections/"+url.PathEscape(id), nil)
	if err != nil {
		return nil, err
	}

	var resp CollectionResponse
	if err := c.do(httpReq, &resp); err != nil {
		return nil, err
	}
	// Preserve the ID from the URL path if the server doesn't echo it in
	// the body — the GET endpoint is known to omit it.
	if resp.ID == "" {
		resp.ID = id
	}
	return &resp, nil
}

func (c *Client) verifyIndex(ctx context.Context, indexName string, record *CollectionResponse) error {
	if record.IndexName == indexName {
		return nil
	}
	// GET by UUID normally omits indexName. Verify it against the index-scoped
	// list before allowing an import to bind this UUID to the supplied index.
	if record.IndexName == "" {
		query := url.Values{"indexName": {indexName}, "query": {record.Name}, "limit": {"50"}}
		for offset := 0; ; {
			query.Set("offset", strconv.Itoa(offset))
			req, err := c.newRequest(ctx, http.MethodGet, "/1/collections?"+query.Encode(), nil)
			if err != nil {
				return err
			}
			type entry struct {
				ID string `json:"id"`
			}
			var page struct {
				TotalCount  *int    `json:"totalCount"`
				Collections []entry `json:"collections"`
				Total       *int    `json:"total"`
				Items       []entry `json:"items"`
			}
			if err := c.do(req, &page); err != nil {
				return err
			}
			entries, total := page.Collections, page.TotalCount
			if entries == nil {
				entries, total = page.Items, page.Total
			}
			if total == nil || entries == nil {
				return fmt.Errorf("cannot verify index %q: incomplete Collections list response", indexName)
			}
			for _, entry := range entries {
				if entry.ID == record.ID {
					return nil
				}
			}
			offset += len(entries)
			if len(entries) == 0 || offset >= *total {
				break
			}
		}
	}
	return fmt.Errorf("could not verify that collection %q belongs to index %q", record.ID, indexName)
}

// DeleteCollection deletes a collection by ID.
func (c *Client) DeleteCollection(ctx context.Context, id string, req *DeleteRequest) (string, error) {
	httpReq, err := c.newRequest(ctx, http.MethodDelete, "/1/collections/"+url.PathEscape(id), req)
	if err != nil {
		return "", err
	}
	var resp struct {
		Message string `json:"message"`
	}
	err = c.do(httpReq, &resp)
	return resp.Message, err
}
