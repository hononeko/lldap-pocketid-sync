package pocketid

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	ldapSyncPath      = "/api/admin/application-configuration/sync-ldap"
	expirySafetySlack = 30 * time.Second
	maxErrBodyBytes   = 512
)

// Client calls the Pocket ID v3 admin LDAP sync endpoint using OAuth2 client_credentials.
type Client struct {
	baseURL      string
	tokenURL     string
	clientID     string
	clientSecret string
	scope        string
	resource     string
	httpClient   *http.Client
	now          func() time.Time

	mu        sync.Mutex
	token     string
	expiresAt time.Time
}

// NewClient constructs a Pocket ID API client.
func NewClient(baseURL, tokenURL, clientID, clientSecret, scope, resource string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{
		baseURL:      strings.TrimRight(baseURL, "/"),
		tokenURL:     tokenURL,
		clientID:     clientID,
		clientSecret: clientSecret,
		scope:        scope,
		resource:     resource,
		httpClient:   httpClient,
		now:          time.Now,
	}
}

// TriggerLDAPSync invokes POST /api/admin/application-configuration/sync-ldap.
// If the cached bearer token is rejected with 401, it clears the cache and retries once.
func (c *Client) TriggerLDAPSync(ctx context.Context) error {
	token, err := c.getToken(ctx)
	if err != nil {
		return fmt.Errorf("fetch access token: %w", err)
	}

	status, body, err := c.postSync(ctx, token)
	if err != nil {
		return err
	}
	if status == http.StatusUnauthorized {
		c.invalidateToken()
		token, err = c.getToken(ctx)
		if err != nil {
			return fmt.Errorf("refresh access token after 401: %w", err)
		}
		status, body, err = c.postSync(ctx, token)
		if err != nil {
			return err
		}
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("pocket-id ldap sync returned HTTP %d: %s", status, body)
	}
	return nil
}

func (c *Client) postSync(ctx context.Context, token string) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+ldapSyncPath, http.NoBody)
	if err != nil {
		return 0, "", fmt.Errorf("build sync request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req) // #nosec G704 -- URL is validated static operator config
	if err != nil {
		return 0, "", fmt.Errorf("send ldap sync request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	snippet := readSnippet(resp.Body)
	return resp.StatusCode, snippet, nil
}

func (c *Client) getToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.token != "" && c.now().Before(c.expiresAt) {
		tok := c.token
		c.mu.Unlock()
		return tok, nil
	}
	c.mu.Unlock()

	form := url.Values{
		"grant_type": {"client_credentials"},
	}
	if c.scope != "" {
		form.Set("scope", c.scope)
	}
	if c.resource != "" {
		form.Set("resource", c.resource)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("build token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(c.clientID, c.clientSecret)

	resp, err := c.httpClient.Do(req) // #nosec G704 -- URL is validated static operator config
	if err != nil {
		return "", fmt.Errorf("request token: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("token endpoint returned HTTP %d: %s", resp.StatusCode, readSnippet(resp.Body))
	}

	var parsed struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&parsed); err != nil {
		return "", fmt.Errorf("decode token response: %w", err)
	}
	if parsed.AccessToken == "" {
		return "", fmt.Errorf("token endpoint returned empty access_token")
	}

	ttl := time.Duration(parsed.ExpiresIn) * time.Second
	if ttl > expirySafetySlack {
		ttl -= expirySafetySlack
	} else {
		ttl = 0
	}

	c.mu.Lock()
	c.token = parsed.AccessToken
	c.expiresAt = c.now().Add(ttl)
	c.mu.Unlock()
	return parsed.AccessToken, nil
}

func (c *Client) invalidateToken() {
	c.mu.Lock()
	c.token = ""
	c.expiresAt = time.Time{}
	c.mu.Unlock()
}

func readSnippet(r io.Reader) string {
	b, _ := io.ReadAll(io.LimitReader(r, maxErrBodyBytes))
	return strings.TrimSpace(string(b))
}
