package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const testRequestID = "0f8fad5b-d9cb-469f-a165-70867728950e"

func newTokenServer(t *testing.T, body string) *httptest.Server {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/support-data/"+testRequestID+"/token" ||
			r.Header.Get("Use") != "Upload" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}

func tokenBody(expiration time.Time) string {
	return fmt.Sprintf(`{"AccessKeyId": "ASIAEXAMPLE", "SecretAccessKey": "secret", "SessionToken": "session",
		"Expiration": %q, "Region": "us-east-1", "Url": "s3://bucket/folder"}`,
		expiration.UTC().Format(time.RFC3339))
}

func TestGetUploadAccess(t *testing.T) {
	server := newTokenServer(t, tokenBody(time.Now().Add(time.Hour)))
	location := server.URL + "/support-data/" + testRequestID

	service := &UploadService{}
	for _, input := range []string{location, " " + location, location + "\n", "\t" + location + " "} {
		service.token = nil
		if err := service.GetUploadAccess(input); err != nil {
			t.Fatalf("%q: %v", input, err)
		}
		if service.token == nil || service.token.SecretAccessKey != "secret" {
			t.Errorf("%q: the upload token was not kept for the upload", input)
		}
	}

	if err := service.GetUploadAccess(server.URL + "/support-data/unknown"); err == nil {
		t.Error("expected an error for an unknown support request")
	}
	if service.token != nil {
		t.Error("a failed call must not leave the old token behind")
	}
}

func TestGetUploadAccessRejectsBadLocations(t *testing.T) {
	server := newTokenServer(t, tokenBody(time.Now().Add(time.Hour)))
	for _, input := range []string{
		"",
		"https://app.scriptoria.io",
		"https://app.scriptoria.io/",
		"https://app.scriptoria.io/anything/else/x",
		"https://app.scriptoria.io/support-data/",
		"https://app.scriptoria.io/support-data/a/b",
		"ftp://host/support-data/x",
		"http://example.com/support-data/" + testRequestID,
		server.URL,
		server.URL + "/anything/else/x",
	} {
		service := &UploadService{}
		if err := service.GetUploadAccess(input); err == nil {
			t.Errorf("%q: expected an error", input)
		}
	}
}

func TestGetUploadAccessRejectsBadTokens(t *testing.T) {
	for name, body := range map[string]string{
		"empty":   `{}`,
		"null":    `null`,
		"error":   `{"error": "not found"}`,
		"expired": tokenBody(time.Now().Add(-time.Hour)),
	} {
		server := newTokenServer(t, body)
		service := &UploadService{}
		if err := service.GetUploadAccess(server.URL + "/support-data/" + testRequestID); err == nil {
			t.Errorf("%s: expected an error", name)
		}
		if service.token != nil {
			t.Errorf("%s: the token must not be kept", name)
		}
	}
}
