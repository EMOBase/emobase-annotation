package esx

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/elastic/go-elasticsearch/v8/esapi"
)

// BulkWriter buffers index operations for one index and sends them in
// batches. Not safe for concurrent use.
type BulkWriter struct {
	c     *Client
	index string
	size  int
	buf   bytes.Buffer
	n     int
	total int64
}

func (c *Client) NewBulkWriter(index string, batchSize int) *BulkWriter {
	if batchSize <= 0 {
		batchSize = 1000
	}
	return &BulkWriter{c: c, index: index, size: batchSize}
}

// Add queues a document. An empty id lets Elasticsearch generate one.
func (w *BulkWriter) Add(ctx context.Context, id string, doc any) error {
	meta := map[string]any{"index": map[string]any{"_index": w.index}}
	if id != "" {
		meta["index"].(map[string]any)["_id"] = id
	}
	mb, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	db, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	w.buf.Write(mb)
	w.buf.WriteByte('\n')
	w.buf.Write(db)
	w.buf.WriteByte('\n')
	w.n++
	if w.n >= w.size {
		return w.Flush(ctx)
	}
	return nil
}

// Flush sends the queued operations.
func (w *BulkWriter) Flush(ctx context.Context) error {
	if w.n == 0 {
		return nil
	}
	body := bytes.NewReader(w.buf.Bytes())
	res, err := w.c.do(ctx, esapi.BulkRequest{Body: body})
	if err != nil {
		return err
	}
	if err := check(res); err != nil {
		return err
	}
	var out struct {
		Errors bool `json:"errors"`
		Items  []struct {
			Index struct {
				ID    string `json:"_id"`
				Error *struct {
					Type   string `json:"type"`
					Reason string `json:"reason"`
				} `json:"error"`
			} `json:"index"`
		} `json:"items"`
	}
	if err := decode(res, &out); err != nil {
		return err
	}
	if out.Errors {
		failed := 0
		var first string
		for _, it := range out.Items {
			if it.Index.Error != nil {
				if failed == 0 {
					first = fmt.Sprintf("%s: %s (id %s)", it.Index.Error.Type, it.Index.Error.Reason, it.Index.ID)
				}
				failed++
			}
		}
		return fmt.Errorf("elasticsearch bulk: %d/%d item failure(s) for %s, first: %s",
			failed, w.n, w.index, strings.TrimSpace(first))
	}
	w.total += int64(w.n)
	w.buf.Reset()
	w.n = 0
	return nil
}

// Close flushes, refreshes the index and returns how many documents were
// written.
func (w *BulkWriter) Close(ctx context.Context) (int64, error) {
	if err := w.Flush(ctx); err != nil {
		return w.total, err
	}
	return w.total, w.c.Refresh(ctx, w.index)
}
