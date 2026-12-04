package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var httpClient = &http.Client{Timeout: 30 * time.Second}

// Codes returned by GetUploadAccess. The frontend turns them into localized messages.
const (
	ErrInvalidURL   = "invalid_url"
	ErrUnreachable  = "unreachable"
	ErrAccessDenied = "access_denied"
	ErrInvalidToken = "invalid_token"
	ErrReplaced     = "replaced"
)

// UploadAccessError's message is a code the frontend can localize. Err is the detail, for logs only.
type UploadAccessError struct {
	Code string
	Err  error
}

func (e *UploadAccessError) Error() string { return e.Code }
func (e *UploadAccessError) Unwrap() error { return e.Err }

func accessError(code string, err error) error {
	log.Printf("upload access failed (%s): %v", code, err)
	return &UploadAccessError{Code: code, Err: err}
}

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
		return accessError(ErrInvalidURL, err)
	}
	secure := u.Scheme == "https" || (u.Scheme == "http" && isLoopback(u))
	id, ok := strings.CutPrefix(u.Path, "/support-data/")
	if !secure || u.Host == "" || !ok || id == "" || strings.Contains(id, "/") {
		return accessError(ErrInvalidURL, fmt.Errorf("%q is not a valid upload location", uploadURL))
	}
	tokenURL := u.Scheme + "://" + u.Host + "/support-data/" + url.PathEscape(id) + "/token"

	req, err := http.NewRequest(http.MethodPost, tokenURL, nil)
	if err != nil {
		return accessError(ErrInvalidURL, err)
	}
	req.Header.Set("Use", "Upload")

	res, err := httpClient.Do(req)
	if err != nil {
		return accessError(ErrUnreachable, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return accessError(ErrAccessDenied, fmt.Errorf("token request returned %s", res.Status))
	}

	var token UploadToken
	if err := json.NewDecoder(res.Body).Decode(&token); err != nil {
		return accessError(ErrInvalidToken, err)
	}
	if err := token.validate(); err != nil {
		return accessError(ErrInvalidToken, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if gen != s.gen {
		return accessError(ErrReplaced, errors.New("a newer upload access request replaced this one"))
	}
	s.token = &token
	return nil
}
