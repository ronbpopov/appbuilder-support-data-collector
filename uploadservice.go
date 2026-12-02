package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var httpClient = &http.Client{Timeout: 30 * time.Second}

// UploadToken is the temporary AWS access that Scriptoria gives for uploading support data.
type UploadToken struct {
	AccessKeyID     string    `json:"AccessKeyId"`
	SecretAccessKey string    `json:"SecretAccessKey"`
	SessionToken    string    `json:"SessionToken"`
	Expiration      time.Time `json:"Expiration"`
	Region          string    `json:"Region"`
	// URL is the s3://bucket/folder that the token can upload to.
	URL string `json:"Url"`
}

func (t *UploadToken) validate() error {
	if t.AccessKeyID == "" || t.SecretAccessKey == "" || t.SessionToken == "" || !strings.HasPrefix(t.URL, "s3://") {
		return errors.New("the support system sent an incomplete upload token")
	}
	if !t.Expiration.After(time.Now()) {
		return errors.New("the support system sent an expired upload token")
	}
	return nil
}

// UploadService gets access to upload support data to the support system.
type UploadService struct {
	mu    sync.Mutex
	token *UploadToken
	gen   int
}

func isLoopback(u *url.URL) bool {
	host := u.Hostname()
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// GetUploadAccess asks Scriptoria for a token to upload to the support request
// that uploadURL links to, e.g. https://app.scriptoria.io/support-data/<id>.
func (s *UploadService) GetUploadAccess(uploadURL string) error {
	s.mu.Lock()
	s.gen++
	gen := s.gen
	s.token = nil
	s.mu.Unlock()

	u, err := url.Parse(strings.TrimSpace(uploadURL))
	if err != nil {
		return fmt.Errorf("%q is not a valid upload location", uploadURL)
	}
	secure := u.Scheme == "https" || (u.Scheme == "http" && isLoopback(u))
	id, ok := strings.CutPrefix(u.Path, "/support-data/")
	if !secure || u.Host == "" || !ok || id == "" || strings.Contains(id, "/") {
		return fmt.Errorf("%q is not a valid upload location", uploadURL)
	}
	tokenURL := u.Scheme + "://" + u.Host + "/support-data/" + url.PathEscape(id) + "/token"

	req, err := http.NewRequest(http.MethodPost, tokenURL, nil)
	if err != nil {
		return fmt.Errorf("could not create the token request: %w", err)
	}
	req.Header.Set("Use", "Upload")

	res, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach the support system: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the support system did not give access to upload (%s)", res.Status)
	}

	var token UploadToken
	if err := json.NewDecoder(res.Body).Decode(&token); err != nil {
		return fmt.Errorf("the support system sent an invalid upload token: %w", err)
	}
	if err := token.validate(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if gen != s.gen {
		return errors.New("a newer upload access request replaced this one")
	}
	s.token = &token
	return nil
}
