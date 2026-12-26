package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const apiURL = "https://cloud.hostup.se/api/v2/"

var errMissing = errors.New("HostUp object does not exist")
var sshID = regexp.MustCompile("^ssh_[A-Za-z0-9]+$")
var vpsID = regexp.MustCompile("^vps_[A-Za-z0-9]+$")

type client struct {
	http  *http.Client
	token string
}

func newClient(token string) *client {
	return &client{token: strings.TrimSpace(token), http: &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Do not include API bodies, credentials or echoed input in Terraform diagnostics.
func (c *client) call(ctx context.Context, method, path string, input, output any) error {
	if c.token == "" && path != "products/vps" {
		return errors.New("set HOSTUP_API_KEY to use the account API")
	}
	var body io.Reader
	if input != nil {
		b, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, apiURL+path, body)
	if err != nil {
		return errors.New("invalid HostUp request")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "terraform-provider-hostup")
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("HostUp request failed. Check connectivity and verify the remote state before retrying a write")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 404:
		return errMissing
	case 401, 403:
		return fmt.Errorf("HostUp HTTP %d: verify the API key and its permissions", res.StatusCode)
	case 429:
		return errors.New("HostUp rate limit reached. Retry later")
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("HostUp returned HTTP %d", res.StatusCode)
	}
	if output == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(output); err != nil {
		return errors.New("HostUp returned an invalid response")
	}
	return nil
}

type publicKey struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	PublicKey   string  `json:"publicKey"`
	Fingerprint *string `json:"fingerprint"`
}

// Account keys are exposed as a paginated collection.
func (c *client) key(ctx context.Context, id string) (publicKey, error) {
	if !sshID.MatchString(id) {
		return publicKey{}, errors.New("expected an ssh_ identifier")
	}
	path := "ssh-keys"
	seen := map[string]bool{}
	for {
		var page struct {
			Data       []publicKey
			HasMore    bool
			NextCursor string
		}
		if err := c.call(ctx, "GET", path, nil, &page); err != nil {
			if errors.Is(err, errMissing) {
				err = errors.New("HostUp SSH key collection unavailable")
			}
			return publicKey{}, err
		}
		if page.Data == nil {
			return publicKey{}, errors.New("missing key collection in HostUp response")
		}
		for _, k := range page.Data {
			if k.ID == id {
				return k, nil
			}
		}
		if !page.HasMore {
			return publicKey{}, errMissing
		}
		if page.NextCursor == "" || seen[page.NextCursor] {
			return publicKey{}, errors.New("invalid HostUp pagination cursor")
		}
		seen[page.NextCursor] = true
		path = "ssh-keys?cursor=" + url.QueryEscape(page.NextCursor)
	}
}
