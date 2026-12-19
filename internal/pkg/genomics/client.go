// Package genomics asks the genomics service which data versions exist and
// which is the default. A "version" here is the genomics Version (the database
// release), never an assembly version.
package genomics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	configs "github.com/EMOBase/emobase-annotation/internal/pkg/config"
	"github.com/EMOBase/emobase-annotation/internal/pkg/indexname"
)

var (
	// ErrUnknownVersion: the requested version name does not exist in genomics.
	ErrUnknownVersion = errors.New("unknown version")
	// ErrNoDefaultVersion: genomics is reachable but has no default version.
	ErrNoDefaultVersion = errors.New("genomics service has no default version")
	// ErrUnavailable: genomics could not be reached and nothing is cached.
	ErrUnavailable = errors.New("genomics service is not available")
)

type Version struct {
	Name      string `json:"name"`
	IsDefault bool   `json:"isDefault"`
}

// Resolved is a version name together with its index slug.
type Resolved struct {
	Name string
	Slug string
}

type Client struct {
	baseURL  string
	override string
	ttl      time.Duration
	http     *http.Client

	mu        sync.Mutex
	versions  []Version
	fetchedAt time.Time
}

func New(cfg configs.GenomicsConfig) *Client {
	ttl := cfg.CacheTTL
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &Client{
		baseURL:  strings.TrimRight(cfg.URL, "/"),
		override: cfg.DefaultVersionOverride,
		ttl:      ttl,
		http:     &http.Client{Timeout: timeout},
	}
}

// Resolve maps a version name to its slug. An empty name means the default
// version. A non-empty name must exist in genomics, unless the lookup is
// disabled (no genomics URL), in which case any name is accepted.
func (c *Client) Resolve(ctx context.Context, name string) (Resolved, error) {
	if c.baseURL == "" {
		if name == "" {
			name = c.override
		}
		return resolved(name), nil
	}

	if name == "" && c.override != "" {
		return resolved(c.override), nil
	}

	versions, err := c.list(ctx)
	if err != nil {
		return Resolved{}, err
	}
	if name == "" {
		for _, v := range versions {
			if v.IsDefault {
				return resolved(v.Name), nil
			}
		}
		return Resolved{}, ErrNoDefaultVersion
	}
	for _, v := range versions {
		if v.Name == name {
			return resolved(v.Name), nil
		}
	}
	return Resolved{}, fmt.Errorf("%w: %q", ErrUnknownVersion, name)
}

func resolved(name string) Resolved {
	return Resolved{Name: name, Slug: indexname.FromVersionName(name)}
}

// list returns every version, cached for the TTL. If a refresh fails the last
// known list is used, however old.
func (c *Client) list(ctx context.Context) ([]Version, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.versions != nil && time.Since(c.fetchedAt) < c.ttl {
		return c.versions, nil
	}
	versions, err := c.fetchAll(ctx)
	if err != nil {
		if c.versions != nil {
			return c.versions, nil
		}
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	c.versions = versions
	c.fetchedAt = time.Now()
	return versions, nil
}

type listResponse struct {
	Data struct {
		Versions []Version `json:"versions"`
		Total    int       `json:"total"`
		Page     int       `json:"page"`
		PageSize int       `json:"pageSize"`
	} `json:"data"`
}

func (c *Client) fetchAll(ctx context.Context) ([]Version, error) {
	const pageSize = 100
	all := []Version{}
	for page := 1; ; page++ {
		url := fmt.Sprintf("%s/versions?page=%d&page_size=%d", c.baseURL, page, pageSize)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return nil, err
		}
		var body listResponse
		err = json.NewDecoder(resp.Body).Decode(&body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("GET %s: status %d", url, resp.StatusCode)
		}
		if err != nil {
			return nil, fmt.Errorf("GET %s: %w", url, err)
		}
		all = append(all, body.Data.Versions...)
		if len(body.Data.Versions) == 0 || len(all) >= body.Data.Total {
			return all, nil
		}
	}
}
