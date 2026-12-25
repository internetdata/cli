package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// A refresh token is a credential of the deployment that issued it, so logging out sends it there,
// whichever session is in use and whatever the environment or --base-url names.
func TestLogoutRevokesAtTheSessionsOwnAPI(t *testing.T) {
	var mu sync.Mutex
	got := map[string]string{}
	deployment := func(name string) string {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			defer mu.Unlock()
			for _, token := range []string{"token-of-own", "token-of-none"} {
				if strings.Contains(string(body), token) {
					got[token] += name
				}
			}
		}))
		t.Cleanup(server.Close)
		return server.URL
	}
	own, other, environment := deployment("own"), deployment("other"), deployment("environment")

	savedConfig, savedBaseURL := gConfig, fBaseURL
	t.Cleanup(func() { gConfig, fBaseURL = savedConfig, savedBaseURL })
	// As in a new `login --base-url` over an old session, whose token is not that API's.
	gConfig, fBaseURL = NewConfig(), other
	gConfig.Sessions["active"] = &Session{Key: "k", BaseURL: other}
	gConfig.Active = "active"
	t.Setenv("INTERNETDATA_API_KEY", "another")
	t.Setenv("INTERNETDATA_SESSION", "")
	t.Setenv("INTERNETDATA_BASE_URL", environment)

	revokeSession(&Session{BaseURL: own, RefreshToken: "token-of-own"})
	revokeSession(&Session{RefreshToken: "token-of-none"})
	if got["token-of-own"] != "own" || got["token-of-none"] != "environment" {
		t.Errorf("tokens went to %v, want each at the API its session signed in to", got)
	}
}
