package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	internetdata "github.com/internetdata/sdk-go/v3"
	"golang.org/x/sync/errgroup"
)

// Client is the SDK client plus this CLI's own disk cache.
//
// The SDK has no cache interface to plug into, so the read-through lives here
// and the SDK's in-memory cache is switched OFF: it would be a second copy of
// every answer for the length of one short-lived process, and on a `bulk` over
// a large range that copy is the thing that decides whether the command fits in
// memory.
type Client struct {
	api   *internetdata.Client
	cache *Cache
	key   string
	// spent is the refusal of a spent quota, which answers every later lookup unsent.
	spent atomic.Pointer[internetdata.Error]
}

// NewClient builds the client the current invocation should use.
func NewClient() (*Client, error) {
	if err := gConfig.checkNamedSession(); err != nil {
		return nil, err
	}
	key, _ := gConfig.ResolveKey()

	opts := []internetdata.Option{
		internetdata.WithHTTPClient(namedHTTPClient()),
		internetdata.WithoutCache(),
		internetdata.WithConcurrency(resolveConcurrency()),
		internetdata.WithRetries(resolveRetries()),
	}
	if key != "" {
		opts = append(opts, internetdata.WithAPIKey(key))
	}
	baseURL := gConfig.ResolveBaseURL()
	// --key lets an unknown --session through, and a misspelled one would send the key elsewhere without a word.
	if fSession != "" && fBaseURL == "" && gConfig.Sessions[fSession] == nil {
		fmt.Fprintf(os.Stderr, "warn: no session named %q, so the key goes to %s\n",
			fSession, withoutLogin(authBaseURL(baseURL)))
	}
	if baseURL != "" {
		opts = append(opts, internetdata.WithBaseURL(baseURL))
	}

	api, err := internetdata.New(opts...)
	if err != nil {
		return nil, err
	}
	touchSession(key)

	c := &Client{api: api, key: key}
	if gConfig.CacheEnabled && !fNoCache {
		cache, err := OpenCache(key, baseURL, gConfig.cacheTTL())
		if err != nil {
			// Not fatal: a cache is an optimization, and a locked database in
			// another terminal should slow this run down rather than stop it.
			fmt.Fprintf(os.Stderr, "warn: cache unavailable, continuing without it: %v\n", err)
		} else {
			c.cache = cache
		}
	}
	return c, nil
}

// namedHTTPClient is the SDK's own default, a 30 second timeout, on a transport
// that names this CLI on every request ahead of the SDK.
func namedHTTPClient() *http.Client {
	return &http.Client{Timeout: 30 * time.Second, Transport: agentTransport{next: http.DefaultTransport}}
}

// agentTransport puts internetdata-cli/<version> first in the User-Agent the
// SDK has already set, internetdata-go/<version>.
type agentTransport struct {
	next http.RoundTripper
}

func (t agentTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// A RoundTripper must not modify the request it is given.
	named := req.Clone(req.Context())
	agent := "internetdata-cli/" + version
	if sdk := req.Header.Get("User-Agent"); sdk != "" {
		agent += " " + sdk
	}
	named.Header.Set("User-Agent", agent)
	return t.next.RoundTrip(named)
}

// Close releases the cache.
func (c *Client) Close() {
	_ = c.cache.Close()
}

// HasKey reports whether this invocation is authenticated.
func (c *Client) HasKey() bool { return c.key != "" }

// Answer is one address's lookup: the SDK's answer, or the error that stands in
// for it. A capped answer has both: the basics, and the CappedError they came in.
type Answer struct {
	Result *internetdata.Result
	Err    error
	// Cached says the answer came from the disk, so of the plan the key had then.
	Cached bool
}

// answerOf is a batch entry as the writers take it.
func answerOf(entry internetdata.BatchResult) Answer {
	r, err := basics(entry.Result, entry.Err)
	return Answer{Result: r, Err: err}
}

// basics is a lookup's answer, or the basics a capped one carries in its error,
// which is returned beside them: the CLI prints a capped answer as any other,
// then fails the command. The API refuses a lookup past its organization's
// quota instead since 2026-12-04, an error with no answer, so this holds only
// for an answer an older API served.
func basics[T any](r *T, err error) (*T, error) {
	var capped *internetdata.CappedError[T]
	if errors.As(err, &capped) {
		return capped.Result, err
	}
	return r, err
}

// LookupBatch classifies many addresses, serving what it can from cache and
// asking only for the rest.
//
// The SDK's batch keeps its own semantics - answers keyed by address,
// duplicates collapsed, a failing address carrying its error rather than
// failing the batch - so nothing here re-implements concurrency. POST /batch
// needs a paid plan, so without a key each address is its own lookup
// (lookupEach), and so is each one a batch was refused for, which is what a key
// on the free plan gets for more than one address.
//
// A non-empty agent is a visitor's User-Agent, sent with every address, and an
// answer is cached for that agent alone.
//
// A bogon is answered by the SDK without a request and is not cached: it costs
// nothing to recompute and would otherwise take a slot.
func (c *Client) LookupBatch(
	ctx context.Context, ips []string, agent string,
) (map[string]Answer, error) {
	out := make(map[string]Answer, len(ips))
	miss := make([]string, 0, len(ips))
	for _, ip := range ips {
		if _, done := out[ip]; done {
			continue
		}
		if c.api.IsBogon(ip) {
			miss = append(miss, ip)
			continue
		}
		if hit := c.cache.Get(ip, agent); hit != nil {
			out[ip] = *hit
			continue
		}
		miss = append(miss, ip)
	}

	if len(miss) == 0 {
		return out, nil
	}

	var answers map[string]internetdata.BatchResult
	if c.HasKey() {
		var err error
		if answers, err = c.api.LookupBatch(ctx, miss, internetdata.UserAgent(agent)); err != nil {
			return out, err
		}
		if refused := needPaid(miss, answers); len(refused) > 0 {
			maps.Copy(answers, c.lookupEach(ctx, refused, agent))
		}
	} else {
		answers = c.lookupEach(ctx, miss, agent)
	}
	fresh := make(map[string]Answer, len(answers))
	for ip, entry := range answers {
		out[ip] = answerOf(entry)
		// Errors are never cached: a 429 or a dropped connection is a fact
		// about this moment, and caching it would make the next run report a
		// failure that is no longer happening. Nor is a capped answer (PutBatch).
		if entry.Err == nil && entry.Result != nil && !entry.Result.IsBogon {
			fresh[ip] = out[ip]
		}
	}
	c.cache.PutBatch(fresh, agent)
	return out, nil
}

// lookupEach answers addresses one GET each, at the batch width, for a caller
// whose batch is refused: no key, or a key on the free plan. A 429 with
// Retry-After is the free rate, which the SDK waits out and retries; one without
// is a spent quota, which it never retries, and which answers every lookup
// after it without a request (unlessSpent).
func (c *Client) lookupEach(
	ctx context.Context, ips []string, agent string,
) map[string]internetdata.BatchResult {
	answers := make([]internetdata.BatchResult, len(ips))
	group := new(errgroup.Group)
	group.SetLimit(resolveConcurrency())
	for i, ip := range ips {
		group.Go(func() error {
			r, err := unlessSpent(c, func() (*internetdata.Result, error) {
				return c.api.Lookup(ctx, ip, internetdata.UserAgent(agent))
			})
			answers[i] = internetdata.BatchResult{Result: r, Err: err}
			return nil
		})
	}
	// Each lookup records its own outcome and returns nil, so this only waits.
	_ = group.Wait()
	out := make(map[string]internetdata.BatchResult, len(ips))
	for i, ip := range ips {
		out[ip] = answers[i]
	}
	return out
}

// unlessSpent is lookup's answer, or the refusal of a quota an earlier lookup
// found spent, without a request. A spent quota it meets is recorded:
// a 429, never a capped answer, which is a 200 with the basics, as every later
// lookup's will be.
func unlessSpent[T any](c *Client, lookup func() (*T, error)) (*T, error) {
	if spent := c.spent.Load(); spent != nil {
		return nil, spent
	}
	r, err := lookup()
	var apiErr *internetdata.Error
	if errors.As(err, &apiErr) && apiErr.Kind == internetdata.KindQuotaExceeded &&
		apiErr.StatusCode == http.StatusTooManyRequests {
		c.spent.Store(apiErr)
	}
	return r, err
}

// needPaid is the addresses a batch was refused for as a paid plan's, each
// carrying the API's 402. Judged one by one, since the rest of a refused list
// can still have answers: a bogon's, which the SDK gives itself, and the last
// address of 1,001, a request of its own that the free plan answers.
func needPaid(ips []string, answers map[string]internetdata.BatchResult) []string {
	var refused []string
	for _, ip := range ips {
		var apiErr *internetdata.Error
		if errors.As(answers[ip].Err, &apiErr) && apiErr.StatusCode == http.StatusPaymentRequired {
			refused = append(refused, ip)
		}
	}
	return refused
}

// Database is the licensed-database half of the API.
func (c *Client) Database() *internetdata.DatabaseAPI { return c.api.Database }

// requireKey refuses a command that cannot work unauthenticated, naming how to
// fix it rather than reporting a 401 from three layers down.
func (c *Client) requireKey(what string) error {
	if c.HasKey() {
		return nil
	}
	return fmt.Errorf(
		"%s needs an API key; run `%s login`, or pass --key, or set INTERNETDATA_API_KEY",
		what, progBase,
	)
}

// resolveConcurrency is the batch width: flag, then config, then the SDK's own
// default.
func resolveConcurrency() int {
	if fConcurrency > 0 {
		return fConcurrency
	}
	if gConfig.Concurrency > 0 {
		return gConfig.Concurrency
	}
	return defaultConcurrency
}

// resolveRetries is how many times a retryable failure is retried.
func resolveRetries() int {
	if fRetries >= 0 {
		return fRetries
	}
	if gConfig.Retries >= 0 {
		return gConfig.Retries
	}
	return defaultRetries
}

// explain turns an SDK error into something worth reading at a terminal.
//
// The SDK's own message is accurate and says nothing about what to DO, which
// for the two authentication failures is the entire question. A 403 gets no
// hint: it refuses a valid key for an address its allowed addresses leave out,
// a missing ip.lookup scope or plain HTTP, and the API's message names which.
func explain(err error) error {
	var apiErr *internetdata.Error
	if !errors.As(err, &apiErr) {
		return err
	}
	switch apiErr.Kind {
	case internetdata.KindUnauthorized:
		return fmt.Errorf("%w\nthe API key was not accepted; check `%s whoami`", err, progBase)
	case internetdata.KindQuotaExceeded:
		if key, _ := gConfig.ResolveKey(); key == "" {
			return fmt.Errorf("%w\n`%s signup` creates a free account and signs this machine in", err, progBase)
		}
		return fmt.Errorf("%w\nsee `%s whoami` for the quota and when it resets", err, progBase)
	case internetdata.KindRateLimited:
		return fmt.Errorf("%w\nslow down, or lower --concurrency", err)
	}
	return err
}

// explainDatabase is explain for a database call, whose refusals mean other
// things. Keys are default-deny, so a valid key without the db.download scope is
// refused as unauthorized, not as forbidden, and it still looks addresses up. A
// forbidden is a license, an address the allowed addresses leave out, or a key
// sent over plain HTTP, and only its code tells them apart. The last names its
// own remedy.
func explainDatabase(err error) error {
	var apiErr *internetdata.Error
	if !errors.As(err, &apiErr) {
		return err
	}
	switch apiErr.Kind {
	case internetdata.KindUnauthorized:
		return fmt.Errorf("%w\nthe API key was not accepted, or it lacks the db.download scope; check `%s whoami`",
			err, progBase)
	case internetdata.KindForbidden:
		switch apiErr.Message {
		case "IP_NOT_ALLOWED":
			return fmt.Errorf("%w\nthe key is fine; its allowed addresses, or its organization's, leave this one out",
				err)
		case "NOT_LICENSED", "LICENSE_EXPIRED":
			return fmt.Errorf("%w\nthis organization's license does not cover that; `%s db list` shows what it holds",
				err, progBase)
		}
	case internetdata.KindRateLimited:
		return fmt.Errorf("%w\nslow down, and try again shortly", err)
	}
	return err
}
