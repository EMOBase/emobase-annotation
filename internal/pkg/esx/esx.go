// Package esx is a thin JSON layer over the go-elasticsearch low-level client:
// the calls the repositories need, with errors that carry Elasticsearch's own
// reason.
package esx

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/go-elasticsearch/v8/esapi"
)

type Client struct {
	ES *elasticsearch.Client
}

func New(addresses []string) (*Client, error) {
	es, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: addresses})
	if err != nil {
		return nil, err
	}
	return &Client{ES: es}, nil
}

// Error is a non-2xx answer from Elasticsearch.
type Error struct {
	Status int
	Body   string
}

func (e *Error) Error() string {
	return fmt.Sprintf("elasticsearch: status %d: %s", e.Status, e.Body)
}

func (c *Client) do(ctx context.Context, req esapi.Request) (*esapi.Response, error) {
	res, err := req.Do(ctx, c.ES)
	if err != nil {
		return nil, err
	}
	return res, nil
}

// check turns a non-2xx response into an *Error and closes the body. On
// success the caller owns res.Body.
func check(res *esapi.Response) error {
	if !res.IsError() {
		return nil
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	return &Error{Status: res.StatusCode, Body: strings.TrimSpace(string(b))}
}

func jsonBody(v any) (io.Reader, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(b), nil
}

func decode(res *esapi.Response, out any) error {
	defer res.Body.Close()
	if out == nil {
		_, _ = io.Copy(io.Discard, res.Body)
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// Hit is one search hit.
type Hit[T any] struct {
	ID        string               `json:"_id"`
	Source    T                    `json:"_source"`
	InnerHits map[string]InnerHits `json:"inner_hits"`
}

type InnerHits struct {
	Hits struct {
		Hits []struct {
			Source json.RawMessage `json:"_source"`
		} `json:"hits"`
	} `json:"hits"`
}

type SearchResponse[T any] struct {
	Hits struct {
		Total struct {
			Value int64 `json:"value"`
		} `json:"total"`
		Hits []Hit[T] `json:"hits"`
	} `json:"hits"`
}

// Search runs a search over the given indices. Missing indices are not an
// error: they simply contribute no hits.
func Search[T any](ctx context.Context, c *Client, indices []string, body map[string]any) (*SearchResponse[T], error) {
	rb, err := jsonBody(body)
	if err != nil {
		return nil, err
	}
	res, err := c.do(ctx, esapi.SearchRequest{
		Index:             indices,
		Body:              rb,
		IgnoreUnavailable: esapi.BoolPtr(true),
		AllowNoIndices:    esapi.BoolPtr(true),
	})
	if err != nil {
		return nil, err
	}
	if err := check(res); err != nil {
		return nil, err
	}
	var out SearchResponse[T]
	if err := decode(res, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get fetches one document. found is false if the document or the index does
// not exist.
func (c *Client) Get(ctx context.Context, index, id string, out any) (found bool, err error) {
	res, err := c.do(ctx, esapi.GetRequest{Index: index, DocumentID: id})
	if err != nil {
		return false, err
	}
	if res.StatusCode == http.StatusNotFound {
		_ = res.Body.Close()
		return false, nil
	}
	if err := check(res); err != nil {
		return false, err
	}
	var envelope struct {
		Source json.RawMessage `json:"_source"`
	}
	if err := decode(res, &envelope); err != nil {
		return false, err
	}
	if out != nil {
		if err := json.Unmarshal(envelope.Source, out); err != nil {
			return false, err
		}
	}
	return true, nil
}

// Index writes a document and returns its id. An empty id lets Elasticsearch
// generate one.
func (c *Client) Index(ctx context.Context, index, id string, doc any, refresh bool) (string, error) {
	rb, err := jsonBody(doc)
	if err != nil {
		return "", err
	}
	req := esapi.IndexRequest{Index: index, DocumentID: id, Body: rb}
	if refresh {
		req.Refresh = "true"
	}
	res, err := c.do(ctx, req)
	if err != nil {
		return "", err
	}
	if err := check(res); err != nil {
		return "", err
	}
	var out struct {
		ID string `json:"_id"`
	}
	if err := decode(res, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

// Update runs a partial or scripted update (body is the _update request body).
func (c *Client) Update(ctx context.Context, index, id string, body any) error {
	rb, err := jsonBody(body)
	if err != nil {
		return err
	}
	retries := 5
	res, err := c.do(ctx, esapi.UpdateRequest{
		Index: index, DocumentID: id, Body: rb, Refresh: "true", RetryOnConflict: &retries,
	})
	if err != nil {
		return err
	}
	if err := check(res); err != nil {
		return err
	}
	return decode(res, nil)
}

// Delete removes a document, ignoring one that does not exist.
func (c *Client) Delete(ctx context.Context, index, id string) error {
	res, err := c.do(ctx, esapi.DeleteRequest{Index: index, DocumentID: id, Refresh: "true"})
	if err != nil {
		return err
	}
	if res.StatusCode == http.StatusNotFound {
		_ = res.Body.Close()
		return nil
	}
	if err := check(res); err != nil {
		return err
	}
	return decode(res, nil)
}

func (c *Client) Exists(ctx context.Context, index string) (bool, error) {
	res, err := c.do(ctx, esapi.IndicesExistsRequest{Index: []string{index}})
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("elasticsearch: exists %s: status %d", index, res.StatusCode)
}

// EnsureIndex creates the index with the given settings/mappings body if it
// does not exist. Safe to call concurrently.
func (c *Client) EnsureIndex(ctx context.Context, index string, body map[string]any) error {
	exists, err := c.Exists(ctx, index)
	if err != nil || exists {
		return err
	}
	rb, err := jsonBody(body)
	if err != nil {
		return err
	}
	res, err := c.do(ctx, esapi.IndicesCreateRequest{Index: index, Body: rb})
	if err != nil {
		return err
	}
	if err := check(res); err != nil {
		var ee *Error
		if asError(err, &ee) && strings.Contains(ee.Body, "resource_already_exists_exception") {
			return nil
		}
		return err
	}
	return decode(res, nil)
}

func asError(err error, target **Error) bool {
	e, ok := err.(*Error)
	if ok {
		*target = e
	}
	return ok
}

func (c *Client) Refresh(ctx context.Context, index string) error {
	res, err := c.do(ctx, esapi.IndicesRefreshRequest{Index: []string{index}, IgnoreUnavailable: esapi.BoolPtr(true)})
	if err != nil {
		return err
	}
	if err := check(res); err != nil {
		return err
	}
	return decode(res, nil)
}

// Count returns the number of top-level documents matching the query (nil
// query: all). A missing index counts 0.
func (c *Client) Count(ctx context.Context, index string, query map[string]any) (int64, error) {
	req := esapi.CountRequest{Index: []string{index}, IgnoreUnavailable: esapi.BoolPtr(true), AllowNoIndices: esapi.BoolPtr(true)}
	if query != nil {
		rb, err := jsonBody(map[string]any{"query": query})
		if err != nil {
			return 0, err
		}
		req.Body = rb
	}
	res, err := c.do(ctx, req)
	if err != nil {
		return 0, err
	}
	if err := check(res); err != nil {
		return 0, err
	}
	var out struct {
		Count int64 `json:"count"`
	}
	if err := decode(res, &out); err != nil {
		return 0, err
	}
	return out.Count, nil
}

// UpdateByQuery runs a scripted update over the matching documents of an
// index. A missing index is a no-op.
func (c *Client) UpdateByQuery(ctx context.Context, index string, body map[string]any) error {
	rb, err := jsonBody(body)
	if err != nil {
		return err
	}
	res, err := c.do(ctx, esapi.UpdateByQueryRequest{
		Index: []string{index}, Body: rb, Refresh: esapi.BoolPtr(true),
		IgnoreUnavailable: esapi.BoolPtr(true), Conflicts: "proceed",
	})
	if err != nil {
		return err
	}
	if err := check(res); err != nil {
		return err
	}
	return decode(res, nil)
}

// DeleteByQuery deletes the matching documents. A missing index is a no-op.
func (c *Client) DeleteByQuery(ctx context.Context, index string, query map[string]any) error {
	rb, err := jsonBody(map[string]any{"query": query})
	if err != nil {
		return err
	}
	res, err := c.do(ctx, esapi.DeleteByQueryRequest{
		Index: []string{index}, Body: rb, Refresh: esapi.BoolPtr(true),
		IgnoreUnavailable: esapi.BoolPtr(true), Conflicts: "proceed",
	})
	if err != nil {
		return err
	}
	if err := check(res); err != nil {
		return err
	}
	return decode(res, nil)
}

// Reindex copies source into dest inside the cluster and returns how many
// documents it wrote. script may be empty.
func (c *Client) Reindex(ctx context.Context, source, dest, script string, params map[string]any) (int64, error) {
	body := map[string]any{
		"source": map[string]any{"index": source},
		"dest":   map[string]any{"index": dest},
	}
	if script != "" {
		body["script"] = map[string]any{"lang": "painless", "source": script, "params": params}
	}
	rb, err := jsonBody(body)
	if err != nil {
		return 0, err
	}
	res, err := c.do(ctx, esapi.ReindexRequest{
		Body: rb, Refresh: esapi.BoolPtr(true), WaitForCompletion: esapi.BoolPtr(true),
	})
	if err != nil {
		return 0, err
	}
	if err := check(res); err != nil {
		return 0, err
	}
	var out struct {
		Total    int64             `json:"total"`
		Failures []json.RawMessage `json:"failures"`
	}
	if err := decode(res, &out); err != nil {
		return 0, err
	}
	if len(out.Failures) > 0 {
		return out.Total, fmt.Errorf("reindex %s -> %s: %d failure(s), first: %s", source, dest, len(out.Failures), out.Failures[0])
	}
	return out.Total, nil
}

// IndexNames lists the names of the indices matching a wildcard pattern.
func (c *Client) IndexNames(ctx context.Context, pattern string) ([]string, error) {
	res, err := c.do(ctx, esapi.CatIndicesRequest{Index: []string{pattern}, Format: "json", H: []string{"index"}})
	if err != nil {
		return nil, err
	}
	if err := check(res); err != nil {
		return nil, err
	}
	var rows []struct {
		Index string `json:"index"`
	}
	if err := decode(res, &rows); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(rows))
	for _, r := range rows {
		names = append(names, r.Index)
	}
	return names, nil
}
