package twitch

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/example/twitch-top-clips/internal/cache"
)

const (
	tokenURL = "https://id.twitch.tv/oauth2/token"
	usersURL = "https://api.twitch.tv/helix/users"
	clipsURL = "https://api.twitch.tv/helix/clips"
)

type Client struct {
	clientID     string
	clientSecret string
	httpClient   *http.Client
	cache        token

	clipCache *cache.LRU[string, []Clip]
}

func NewClient(clientID, clientSecret string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}

	cacheLimit := 50
	if v := strings.TrimSpace(os.Getenv("CACHE_LIMIT")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cacheLimit = n
		}
	}

	var ttl time.Duration
	if v := strings.TrimSpace(os.Getenv("CACHE_TTL")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			ttl = time.Duration(n) * time.Second
		}
	}

	return &Client{
		clientID:     clientID,
		clientSecret: clientSecret,
		httpClient: &http.Client{
			Timeout: timeout,
		},
		clipCache: cache.NewLRU[string, []Clip](cacheLimit, ttl),
	}
}

func (c *Client) bearer(ctx context.Context) (string, error) {
	if c.cache.AccessToken != "" && time.Now().Before(c.cache.ObtainedAt.Add(time.Duration(c.cache.ExpiresIn-60)*time.Second)) {
		return c.cache.AccessToken, nil
	}

	form := url.Values{}
	form.Set("client_id", c.clientID)
	form.Set("client_secret", c.clientSecret)
	form.Set("grant_type", "client_credentials")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", errors.New("token request failed: " + resp.Status)
	}

	var t token
	if err := json.NewDecoder(resp.Body).Decode(&t); err != nil {
		return "", err
	}
	t.ObtainedAt = time.Now()
	c.cache = t
	return t.AccessToken, nil
}

func (c *Client) LookupUser(ctx context.Context, login string) (*User, error) {
	token, err := c.bearer(ctx)
	if err != nil {
		return nil, err
	}

	u, _ := url.Parse(usersURL)
	q := u.Query()
	q.Set("login", login)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Client-Id", c.clientID)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, errors.New("users lookup failed: " + resp.Status)
	}

	var hr helixUsersResp
	if err := json.NewDecoder(resp.Body).Decode(&hr); err != nil {
		return nil, err
	}
	if len(hr.Data) == 0 {
		return nil, errors.New("channel not found")
	}
	return &hr.Data[0], nil
}

type FetchClipsOpts struct {
	BroadcasterID string
	StartedAt     *time.Time
	EndedAt       *time.Time
	First         int
}

func (c *Client) FetchClips(ctx context.Context, opts FetchClipsOpts) ([]Clip, error) {
	token, err := c.bearer(ctx)
	if err != nil {
		return nil, err
	}

	if opts.First <= 0 {
		opts.First = 50
	}
	if opts.First > 1000 {
		opts.First = 1000
	}

	period := "all"
	if opts.StartedAt != nil || opts.EndedAt != nil {
		period = "30d"
	}
	cacheKey := opts.BroadcasterID + "|" + period + "|" + strconv.Itoa(opts.First)

	// Memory cache
	if v, ok := c.clipCache.Get(cacheKey); ok {
		return v, nil
	}

	var collected []Clip
	var cursor string
	total := 0

	for total < opts.First {
		u, _ := url.Parse(clipsURL)
		q := u.Query()
		q.Set("broadcaster_id", opts.BroadcasterID)
		if opts.StartedAt != nil {
			q.Set("started_at", opts.StartedAt.UTC().Format(time.RFC3339))
		}
		if opts.EndedAt != nil {
			q.Set("ended_at", opts.EndedAt.UTC().Format(time.RFC3339))
		}
		page := min(100, opts.First-total)
		q.Set("first", strconv.Itoa(page))
		if cursor != "" {
			q.Set("after", cursor)
		}
		u.RawQuery = q.Encode()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Client-Id", c.clientID)
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode >= 300 {
			resp.Body.Close()
			return nil, errors.New("clips fetch failed: " + resp.Status)
		}
		var cr helixClipsResp
		if err := json.NewDecoder(resp.Body).Decode(&cr); err != nil {
			resp.Body.Close()
			return nil, err
		}
		resp.Body.Close()

		collected = append(collected, cr.Data...)
		total += len(cr.Data)
		if cr.Pagination.Cursor == "" || len(cr.Data) == 0 {
			break
		}
		cursor = cr.Pagination.Cursor
	}

	for i := range collected {
		if strings.TrimSpace(collected[i].EmbedURL) == "" && collected[i].ID != "" {
			collected[i].EmbedURL = "https://clips.twitch.tv/embed?clip=" + url.QueryEscape(collected[i].ID)
		}
	}

	// Store in memory cache
	c.clipCache.Put(cacheKey, collected)
	return collected, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
