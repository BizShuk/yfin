package facade

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"sort"
	"sync"

	cacheutil "github.com/bizshuk/yfin/utils/cache"
)

type exchangeDispatcher interface {
	Dispatch(context.Context, string, string, url.Values) (any, error)
}

// exchangeCache is the read-through cache shared by the exchange clients. It
// stores one file per request under <rawRoot>/<provider>/<endpoint>/.
type exchangeCache struct {
	provider string
	upstream exchangeDispatcher
	store    *cacheutil.JSONStore
	mu       sync.Mutex
}

// CachedTwseClient adds persistent read-through caching to TWSE dispatches.
type CachedTwseClient struct{ *exchangeCache }

// CachedTpexClient adds persistent read-through caching to TPEx dispatches.
type CachedTpexClient struct{ *exchangeCache }

// NewCachedTwseClient builds a cache-backed TWSE client.
func NewCachedTwseClient(rawRoot string) (*CachedTwseClient, error) {
	return newCachedTwseClient(rawRoot, NewTwseClient())
}

// NewCachedTpexClient builds a cache-backed TPEx client.
func NewCachedTpexClient(rawRoot string) (*CachedTpexClient, error) {
	cache, err := newExchangeCache(rawRoot, "tpex", NewTpexClient())
	if err != nil {
		return nil, err
	}
	return &CachedTpexClient{cache}, nil
}

func newCachedTwseClient(rawRoot string, upstream exchangeDispatcher) (*CachedTwseClient, error) {
	cache, err := newExchangeCache(rawRoot, "twse", upstream)
	if err != nil {
		return nil, err
	}
	return &CachedTwseClient{cache}, nil
}

func newExchangeCache(rawRoot, provider string, upstream exchangeDispatcher) (*exchangeCache, error) {
	store, err := cacheutil.NewJSONStore(rawRoot)
	if err != nil {
		return nil, err
	}
	return &exchangeCache{provider: provider, upstream: upstream, store: store}, nil
}

// Dispatch returns an exact cached request or fetches and persists it.
func (c *exchangeCache) Dispatch(
	ctx context.Context,
	endpoint string,
	date string,
	options url.Values,
) (any, error) {
	path, err := exchangeCachePath(c.provider, endpoint, date, options)
	if err != nil {
		return nil, err
	}
	if value, err := c.read(path); err == nil {
		return value, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if value, err := c.read(path); err == nil {
		return value, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	value, err := c.upstream.Dispatch(ctx, endpoint, date, options)
	if err != nil {
		return nil, err
	}
	if err := c.store.Write(path, value); err != nil {
		return nil, err
	}
	return value, nil
}

func (c *exchangeCache) read(path string) (any, error) {
	var value any
	if err := c.store.Read(path, &value); err != nil {
		return nil, err
	}
	return value, nil
}

func exchangeCachePath(provider, endpoint, date string, options url.Values) (string, error) {
	endpointComponent, err := safeCacheComponent(endpoint)
	if err != nil {
		return "", err
	}
	dateComponent, err := safeCacheComponent(date)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(canonicalValues(options)))
	return filepath.Join(
		provider,
		endpointComponent,
		fmt.Sprintf("%s_%s.json", dateComponent, hex.EncodeToString(digest[:])),
	), nil
}

func canonicalValues(values url.Values) string {
	canonical := make(url.Values, len(values))
	for key, items := range values {
		canonical[key] = append([]string(nil), items...)
		sort.Strings(canonical[key])
	}
	return canonical.Encode()
}
