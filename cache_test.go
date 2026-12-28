package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	internetdata "github.com/internetdata/sdk-go/v3"
	"go.etcd.io/bbolt"
)

// The bucket is what stops one key's answers being served to another's.
//
// Which fields an answer carries is decided by the plan behind the key, so a
// cache keyed on the address alone hands a max-tier caller a free-tier answer,
// which reads as "not flagged" rather than "not included". That is the exact
// trap this product's absent-versus-false design exists to prevent, and the
// reference CLI this one follows has it.
func TestCacheBucketSeparatesCredentials(t *testing.T) {
	const host = "https://api.internetdata.io"

	free := cacheBucket("key-free", host)
	max := cacheBucket("key-max", host)
	if free == max {
		t.Fatalf("two keys share a bucket: %q", free)
	}

	// Same key, same bucket, or the cache never hits.
	if cacheBucket("key-free", host) != free {
		t.Error("the bucket is not stable for one key")
	}

	// Different API, different bucket: two deployments answer differently for
	// the same address under the same key.
	if cacheBucket("key-free", "https://api.example.com") == free {
		t.Error("two deployments share a bucket")
	}

	// An unauthenticated run has its own bucket rather than borrowing one.
	if cacheBucket("", host) == free {
		t.Error("unauthenticated shares a bucket with a key")
	}

	// The key must not be recoverable from the bucket name, which is written to
	// disk in the clear.
	for _, b := range []string{free, max} {
		if strings.Contains(b, "key-free") || strings.Contains(b, "key-max") {
			t.Errorf("the bucket name leaks the key: %q", b)
		}
	}
}

// The host is what distinguishes deployments, so the bucket has to survive a
// base URL given with a path or a trailing slash.
func TestCacheBucketNormalizesBaseURL(t *testing.T) {
	a := cacheBucket("k", "https://api.example.com")
	b := cacheBucket("k", "https://api.example.com/")
	if a != b {
		t.Errorf("a trailing slash changed the bucket: %q vs %q", a, b)
	}
	if cacheBucket("k", "") == cacheBucket("k", "https://api.example.com") {
		t.Error("the default and another deployment share a bucket")
	}
}

// The partition has to hold where the cache is used, not only in cacheBucket: a
// NewClient that opened it under an empty key shares one bucket across every key,
// and one that dropped the base URL shares it across every deployment.
func TestCacheServesAnAnswerOnlyToTheKeyAndHostThatFetchedIt(t *testing.T) {
	isolateConfig(t)
	t.Setenv("INTERNETDATA_BASE_URL", "")
	savedConfig, savedKey, savedBaseURL := gConfig, fKey, fBaseURL
	t.Cleanup(func() { gConfig, fKey, fBaseURL = savedConfig, savedKey, savedBaseURL })
	gConfig = NewConfig()

	open := func(key, baseURL string) *Client {
		t.Helper()
		fKey, fBaseURL = key, baseURL
		client, err := NewClient()
		if err != nil {
			t.Fatal(err)
		}
		if client.cache == nil {
			t.Fatal("the cache did not open")
		}
		return client
	}

	const ip = "45.83.91.1"
	hosting := true

	maxTier := open("key-max", "")
	maxTier.cache.PutBatch(map[string]Answer{
		ip: {Result: &internetdata.Result{
			LookupResponse: internetdata.LookupResponse{IP: ip, IsHosting: &hosting},
		}},
	}, "")
	maxTier.Close()

	freeTier := open("key-free", "")
	leaked := freeTier.cache.Get(ip, "")
	freeTier.Close()
	if leaked != nil {
		t.Error("the free key was served the max key's cached answer")
	}

	elsewhere := open("key-max", "https://api.example.com")
	leaked = elsewhere.cache.Get(ip, "")
	elsewhere.Close()
	if leaked != nil {
		t.Error("another deployment was served the default one's cached answer")
	}

	again := open("key-max", "")
	hit := again.cache.Get(ip, "")
	again.Close()
	if hit == nil || hit.Result.IsHosting == nil {
		t.Error("the max key does not get its own cached answer back")
	}
}

// An answer past its TTL is not served: a plan changed or an address moved
// since it was fetched, and the next lookup asks again.
func TestCacheForgetsAnExpiredAnswer(t *testing.T) {
	isolateConfig(t)
	const ip = "45.83.91.1"
	answer := map[string]Answer{
		ip: {Result: &internetdata.Result{LookupResponse: internetdata.LookupResponse{IP: ip}}},
	}

	fresh, err := OpenCache("k", "", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	fresh.PutBatch(answer, "")
	hit := fresh.Get(ip, "")
	_ = fresh.Close()
	if hit == nil {
		t.Fatal("an answer within its TTL was not served")
	}

	stale, err := OpenCache("k", "", time.Nanosecond)
	if err != nil {
		t.Fatal(err)
	}
	defer stale.Close()
	time.Sleep(time.Millisecond)
	if stale.Get(ip, "") != nil {
		t.Error("an answer past its TTL was served")
	}
}

// An answer cut to the basics past a quota or an overage cap comes with an error
// and is not cached, so the lookup after the reset, a subscription or a raised
// cap asks again and gets every field.
func TestCacheSkipsACappedAnswer(t *testing.T) {
	isolateConfig(t)
	cache, err := OpenCache("k", "", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	answer := func(ip string, err error) Answer {
		return Answer{Result: &internetdata.Result{LookupResponse: internetdata.LookupResponse{IP: ip}}, Err: err}
	}
	cache.PutBatch(map[string]Answer{
		"45.83.91.2": answer("45.83.91.2", errors.New("quota_exceeded")),
		"45.83.91.4": answer("45.83.91.4", nil),
	}, "")
	if cache.Get("45.83.91.2", "") != nil {
		t.Error("a capped answer was cached")
	}
	if cache.Get("45.83.91.4", "") == nil {
		t.Error("a whole answer was not cached")
	}
}

// An older CLI's entry holds only what its SDK read of the answer: 1.x kept a
// member left out as false or "", with a record of it, and one before 2.8.0 a
// proxy object without its match. This CLI would print either as the plan's
// answer, so an entry of another format, or of none, is a miss.
func TestCacheMissesAnEntryOfAnotherFormat(t *testing.T) {
	isolateConfig(t)
	cache, err := OpenCache("", "", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	now, _ := json.Marshal(time.Now())
	for name, entry := range map[string]struct {
		rest   string
		served bool
	}{
		"1.x":        {`"r":{"ip":"9.4.0.1","is_bot":false},"u":["is_bot"]`, false},
		"2.7.1":      {`"r":{"ip":"9.4.0.1","is_resproxy":true,"resproxy":{"provider":"p","hits":3}}`, false},
		"a later":    {fmt.Sprintf(`"r":{"ip":"9.4.0.1"},"v":%d`, entryFormat+1), false},
		"this one's": {fmt.Sprintf(`"r":{"ip":"9.4.0.1"},"v":%d`, entryFormat), true},
	} {
		raw := `{"c":` + string(now) + `,` + entry.rest + `}`
		if err := cache.db.Update(func(tx *bbolt.Tx) error {
			return tx.Bucket(cache.bucket).Put([]byte("9.4.0.1"), []byte(raw))
		}); err != nil {
			t.Fatal(err)
		}
		if got := cache.Get("9.4.0.1", "") != nil; got != entry.served {
			t.Errorf("%s entry: served is %v, want %v", name, got, entry.served)
		}
	}
}

// An answer to a lookup that sent a visitor's agent carries that agent's verdict,
// so the cache serves it to that agent's lookups alone: never to another agent's,
// nor to one sending none, which is never served an agent's answer either.
func TestCacheServesAnAnswerOnlyToTheAgentItWasFetchedFor(t *testing.T) {
	var requests atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		answer := answerFor(strings.TrimPrefix(r.URL.Path, "/"))
		if agent := r.URL.Query().Get("user_agent"); agent != "" {
			answer["user_agent"] = map[string]any{"agent": agent, "kind": "bot", "verdict": "spoofed"}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(api.Close)

	isolateConfig(t)
	t.Setenv("INTERNETDATA_API_KEY", "")
	t.Setenv("INTERNETDATA_SESSION", "")
	savedConfig, savedBaseURL, savedNoCache := gConfig, fBaseURL, fNoCache
	t.Cleanup(func() { gConfig, fBaseURL, fNoCache = savedConfig, savedBaseURL, savedNoCache })
	gConfig, fBaseURL, fNoCache = NewConfig(), api.URL, false

	const ip = "45.83.91.1"
	steps := []struct {
		agent   string
		fetched bool
	}{
		{"Googlebot", true}, {"Googlebot", false}, {"bingbot", true},
		{"", true}, {"", false}, {"Googlebot", false}, {"bingbot", false},
	}
	for i, step := range steps {
		client, err := NewClient()
		if err != nil {
			t.Fatal(err)
		}
		if client.cache == nil {
			t.Fatal("the cache did not open")
		}
		before := requests.Load()
		answers, err := client.LookupBatch(t.Context(), []string{ip}, step.agent)
		client.Close()
		if err != nil {
			t.Fatal(err)
		}
		if fetched := requests.Load() > before; fetched != step.fetched {
			t.Errorf("step %d, agent %q: fetched is %v, want %v", i, step.agent, fetched, step.fetched)
		}
		answer := answers[ip]
		if answer.Err != nil || answer.Result == nil {
			t.Fatalf("step %d: unanswered: %v", i, answer.Err)
		}
		got := ""
		if answer.Result.UserAgent != nil {
			got = answer.Result.UserAgent.Agent
		}
		if got != step.agent {
			t.Errorf("step %d: a lookup sending agent %q was served the verdict on %q", i, step.agent, got)
		}
	}
}
