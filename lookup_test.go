package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	iputil "github.com/mslmio/libgo-iputil"
	"github.com/spf13/pflag"

	"github.com/internetdata/cli/v2/lib"
	internetdata "github.com/internetdata/sdk-go/v3"
)

// Chunking to the batch endpoint's 1000 belongs to the SDK, so the bulk path
// must hand it everything it read rather than capping or splitting on its own:
// 2500 addresses are three requests to POST /batch and one answer each, with a
// key, which the batch needs.
func TestBulkIsNotCappedAtTheBatchEndpointsThousand(t *testing.T) {
	var batches atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/batch" {
			t.Errorf("requested %s %s, want only POST /batch", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		batches.Add(1)
		var in struct {
			IPs []string `json:"ips"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, `{"error":"unreadable body"}`, http.StatusBadRequest)
			return
		}
		results := make(map[string]any, len(in.IPs))
		for _, ip := range in.IPs {
			results[ip] = answerFor(ip)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": results, "errors": map[string]any{}})
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "test-key")

	addrs := make([]string, 2500)
	for i := range addrs {
		addrs[i] = fmt.Sprintf("9.1.%d.%d", i/256, i%256)
	}
	out, err := captureStdout(t, func() error {
		return runLookup(t.Context(), addrs, lookupOpts{format: lib.FormatJSONL, forceBulk: true})
	})
	if err != nil {
		t.Fatal(err)
	}

	if n := batches.Load(); n != 3 {
		t.Errorf("sent %d POST /batch request(s), want 3 for %d addresses", n, len(addrs))
	}
	answered := map[string]bool{}
	lines := bufio.NewScanner(strings.NewReader(out))
	for lines.Scan() {
		var answer struct {
			IP    string `json:"ip"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal(lines.Bytes(), &answer); err != nil {
			t.Fatalf("unreadable output line %q: %v", lines.Text(), err)
		}
		if answer.Error != "" {
			t.Errorf("%s: %s", answer.IP, answer.Error)
		}
		if answered[answer.IP] {
			t.Errorf("%s was answered twice", answer.IP)
		}
		answered[answer.IP] = true
	}
	for _, ip := range addrs {
		if !answered[ip] {
			t.Fatalf("%s has no answer; %d of %d were answered", ip, len(answered), len(addrs))
		}
	}
	if len(answered) != len(addrs) {
		t.Errorf("answered %d address(es), want %d", len(answered), len(addrs))
	}
}

// --user-agent goes with every address, keyed or not: in a batch's user_agents,
// and on each keyless GET as user_agent.
func TestTheVisitorsAgentGoesWithEveryAddress(t *testing.T) {
	const agent = "Googlebot/2.1 (+http://www.google.com/bot.html)"
	addrs := []string{"66.249.66.1", "146.70.116.130"}
	for _, key := range []string{"test-key", ""} {
		var mu sync.Mutex
		sent := map[string]string{}
		api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			mu.Lock()
			defer mu.Unlock()
			if r.Method == http.MethodPost {
				var in struct {
					IPs    []string          `json:"ips"`
					Agents map[string]string `json:"user_agents"`
				}
				if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
					http.Error(w, `{"error":"unreadable body"}`, http.StatusBadRequest)
					return
				}
				results := map[string]any{}
				for _, ip := range in.IPs {
					sent[ip] = in.Agents[ip]
					results[ip] = answerFor(ip)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"results": results, "errors": map[string]any{}})
				return
			}
			ip := strings.TrimPrefix(r.URL.Path, "/")
			sent[ip] = r.URL.Query().Get("user_agent")
			_ = json.NewEncoder(w).Encode(answerFor(ip))
		}))

		isolateConfig(t)
		t.Setenv("INTERNETDATA_API_KEY", key)
		t.Setenv("INTERNETDATA_SESSION", "")
		savedConfig, savedBaseURL, savedNoCache := gConfig, fBaseURL, fNoCache
		gConfig, fBaseURL, fNoCache = NewConfig(), api.URL, true
		_, err := captureStdout(t, func() error {
			return runLookup(t.Context(), addrs, lookupOpts{format: lib.FormatJSONL, agent: agent})
		})
		gConfig, fBaseURL, fNoCache = savedConfig, savedBaseURL, savedNoCache
		api.Close()
		if err != nil {
			t.Fatal(err)
		}
		for _, ip := range addrs {
			if sent[ip] != agent {
				t.Errorf("key %q: %s was sent agent %q, want %q", key, ip, sent[ip], agent)
			}
		}
	}
}

// --show-absent lists user_agent, as '-', for a lookup that sent an agent and was
// answered without a verdict, as a keyless one is, and never for one that sent none.
func TestShowAbsentListsTheVerdictOnlyForALookupSendingAnAgent(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(answerFor(strings.TrimPrefix(r.URL.Path, "/")))
	}))
	t.Cleanup(api.Close)

	isolateConfig(t)
	t.Setenv("INTERNETDATA_API_KEY", "")
	t.Setenv("INTERNETDATA_SESSION", "")
	savedConfig, savedBaseURL, savedNoCache := gConfig, fBaseURL, fNoCache
	t.Cleanup(func() { gConfig, fBaseURL, fNoCache = savedConfig, savedBaseURL, savedNoCache })
	gConfig, fBaseURL, fNoCache = NewConfig(), api.URL, true

	for _, agent := range []string{"Googlebot/2.1", ""} {
		out, err := captureStdout(t, func() error {
			opts := lookupOpts{format: lib.FormatPretty, showAbsent: true, agent: agent}
			return runLookup(t.Context(), []string{"146.70.116.130"}, opts)
		})
		if err != nil {
			t.Fatal(err)
		}
		if listed := strings.Contains(out, "user_agent.verdict"); listed != (agent != "") {
			t.Errorf("agent %q: user_agent.verdict listed is %v:\n%s", agent, listed, out)
		}
	}
}

// POST /batch needs a key, so without one each address is its own GET, answered
// all the same.
func TestLookupWithoutAKeyIsOneGetPerAddress(t *testing.T) {
	var gets atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "" {
			t.Errorf("requested %s %s with %q, want GET without a key", r.Method, r.URL.Path,
				r.Header.Get("Authorization"))
			http.NotFound(w, r)
			return
		}
		gets.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(answerFor(strings.TrimPrefix(r.URL.Path, "/")))
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "")

	addrs := make([]string, 25)
	for i := range addrs {
		addrs[i] = fmt.Sprintf("9.1.0.%d", i+1)
	}
	out, err := captureStdout(t, func() error {
		return runLookup(t.Context(), addrs, lookupOpts{format: lib.FormatJSONL})
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := int(gets.Load()); n != len(addrs) {
		t.Errorf("sent %d GET(s), want one for each of %d addresses", n, len(addrs))
	}
	lines := 0
	for scanner := bufio.NewScanner(strings.NewReader(out)); scanner.Scan(); lines++ {
		if strings.Contains(scanner.Text(), `"error"`) {
			t.Errorf("unanswered: %s", scanner.Text())
		}
	}
	if lines != len(addrs) {
		t.Errorf("wrote %d answer(s), want %d", lines, len(addrs))
	}
}

// A key on the free plan may not batch more than one address: the API answers 402 for
// each, and the CLI looks each up on its own instead, answering every one.
func TestAFreePlanKeysRefusedBatchIsLookedUpOneByOne(t *testing.T) {
	var batches, gets atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			batches.Add(1)
			w.WriteHeader(http.StatusPaymentRequired)
			_, _ = fmt.Fprint(w, `{"error":"POST /batch needs a paid plan"}`)
			return
		}
		gets.Add(1)
		answer := answerFor(strings.TrimPrefix(r.URL.Path, "/"))
		answer["cap_reached"] = false
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "free-key")

	addrs := []string{"9.1.0.1", "9.1.0.2", "9.1.0.3"}
	out, err := captureStdout(t, func() error {
		return runLookup(t.Context(), addrs, lookupOpts{format: lib.FormatJSONL})
	})
	if err != nil {
		t.Fatal(err)
	}
	if b, g := batches.Load(), gets.Load(); b != 1 || int(g) != len(addrs) {
		t.Errorf("sent %d batch(es) and %d GET(s), want 1 refused batch, then one GET for each of %d",
			b, g, len(addrs))
	}
	lines := 0
	for scanner := bufio.NewScanner(strings.NewReader(out)); scanner.Scan(); lines++ {
		if strings.Contains(scanner.Text(), `"error"`) {
			t.Errorf("unanswered: %s", scanner.Text())
		}
	}
	if lines != len(addrs) {
		t.Errorf("wrote %d answer(s), want %d", lines, len(addrs))
	}
}

// A refused list can still hold answers: a private address's, which the SDK gives itself, and the
// last of 1,001, alone in a request the free plan answers. Neither may leave the rest refused, nor be
// asked for again.
func TestAFreeKeysPartlyRefusedListIsAnsweredInFull(t *testing.T) {
	var mu sync.Mutex
	gets := map[string]int{}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			var in struct {
				IPs []string `json:"ips"`
			}
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				http.Error(w, `{"error":"unreadable body"}`, http.StatusBadRequest)
				return
			}
			if len(in.IPs) > 1 {
				w.WriteHeader(http.StatusPaymentRequired)
				_, _ = fmt.Fprint(w, `{"error":"POST /batch needs a paid plan"}`)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": map[string]any{in.IPs[0]: answerFor(in.IPs[0])},
				"errors":  map[string]any{},
			})
			return
		}
		ip := strings.TrimPrefix(r.URL.Path, "/")
		mu.Lock()
		gets[ip]++
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(answerFor(ip))
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "free-key")

	long := make([]string, 1001)
	for i := range long {
		long[i] = fmt.Sprintf("9.1.%d.%d", i/256, i%256)
	}
	for _, c := range []struct {
		name  string
		addrs []string
		gets  int
	}{
		{"a private address among two public ones", []string{"9.1.0.1", "10.0.0.7", "9.1.0.2"}, 2},
		{"one address past a full request", long, 1000},
	} {
		clear(gets)
		out, err := captureStdout(t, func() error {
			return runLookup(t.Context(), c.addrs, lookupOpts{format: lib.FormatJSONL})
		})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		lines := 0
		for scanner := bufio.NewScanner(strings.NewReader(out)); scanner.Scan(); lines++ {
			if strings.Contains(scanner.Text(), `"error"`) {
				t.Fatalf("%s: unanswered: %s", c.name, scanner.Text())
			}
		}
		if lines != len(c.addrs) {
			t.Errorf("%s: wrote %d answer(s), want %d", c.name, lines, len(c.addrs))
		}
		if len(gets) != c.gets || gets["10.0.0.7"] != 0 {
			t.Errorf("%s: looked up %d address(es) one by one, want %d", c.name, len(gets), c.gets)
		}
	}
}

// A lookup exits 1 when any address went unanswered, so a refused key or a
// spent allowance fails a script, and the output stays what it was: every
// answer, and each failure in place of its address's answer.
func TestLookupReportsAnUnansweredAddress(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"results": {"1.1.1.1": `+answerJSON("1.1.1.1")+`},`+
			` "errors": {"2.2.2.2": {"status": 429, "error": "quota exceeded"}}}`)
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "test-key")

	out, err := captureStdout(t, func() error {
		return runLookup(t.Context(), []string{"1.1.1.1", "2.2.2.2"}, lookupOpts{format: lib.FormatJSONL})
	})
	if err != errUnanswered {
		t.Errorf("runLookup = %v, want errUnanswered", err)
	}
	want := answerJSON("1.1.1.1") + "\n" +
		`{"error":"internetdata: quota_exceeded (HTTP 429): quota exceeded","ip":"2.2.2.2"}` + "\n"
	if out != want {
		t.Errorf("wrote\n%s\nwant\n%s", out, want)
	}
}

// With --csv a refused lookup's error goes to standard error, since the row has no column for it,
// and the row holds its address alone.
func TestCSVReportsAnUnansweredAddressOnStandardError(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = fmt.Fprint(w, `{"error": "invalid API key"}`)
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "test-key")

	var out string
	reported, err := captureFile(t, &os.Stderr, func() error {
		var lookupErr error
		out, lookupErr = captureStdout(t, func() error {
			return runLookup(t.Context(), []string{"1.1.1.1", "2.2.2.2"},
				lookupOpts{format: lib.FormatCSV, fields: []string{"ip", "is_vpn"}})
		})
		return lookupErr
	})
	if err != errUnanswered {
		t.Errorf("runLookup = %v, want errUnanswered", err)
	}
	if want := "ip,is_vpn\n1.1.1.1,\n2.2.2.2,\n"; out != want {
		t.Errorf("wrote\n%s\nwant\n%s", out, want)
	}
	for _, ip := range []string{"1.1.1.1", "2.2.2.2"} {
		if want := "err: " + ip + ": internetdata: unauthorized (HTTP 401)"; !strings.Contains(reported, want) {
			t.Errorf("standard error lacks %q:\n%s", want, reported)
		}
	}
}

// A list file that starts with a byte order mark, as Excel's "CSV UTF-8" export
// writes one, loses none of its addresses: the first is not the mark glued to it.
func TestLookupReadsAListAfterAByteOrderMark(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			IPs []string `json:"ips"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, `{"error":"unreadable body"}`, http.StatusBadRequest)
			return
		}
		results := make(map[string]any, len(in.IPs))
		for _, ip := range in.IPs {
			results[ip] = answerFor(ip)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": results, "errors": map[string]any{}})
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "test-key")

	file := filepath.Join(t.TempDir(), "ips.csv")
	if err := os.WriteFile(file, []byte("\xef\xbb\xbf1.1.1.1\r\n8.8.8.8\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := captureStdout(t, func() error {
		return runLookup(t.Context(), []string{file},
			lookupOpts{format: lib.FormatCSV, fields: []string{"ip"}, input: iputil.Opts{Files: true}})
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := "ip\n1.1.1.1\n8.8.8.8\n"; out != want {
		t.Errorf("wrote\n%s\nwant\n%s", out, want)
	}
}

// An AS and a domain typed as arguments are each one request of their own to
// the SDK's paths, never cached, never batched, after the addresses, in the
// order typed; an address beside them keeps its cache.
func TestAnASAndADomainAreEachTheirOwnRequest(t *testing.T) {
	var mu sync.Mutex
	var requests []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.Method+" "+r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/asn/"):
			_, _ = fmt.Fprintf(w, `{"asn":%s,"name":"N","country":"US","registry":"arin",`+
				`"allocated":"2000-03-30","domain":"n.example"}`, strings.TrimPrefix(r.URL.Path, "/asn/"))
		case strings.HasPrefix(r.URL.Path, "/domain/"):
			_, _ = fmt.Fprintf(w, `{"domain":%q,"is_registered":true,"has_a":true,"has_aaaa":false,`+
				`"has_mx":false,"has_ns":true,"has_cname":false}`, strings.TrimPrefix(r.URL.Path, "/domain/"))
		default:
			_ = json.NewEncoder(w).Encode(answerFor(strings.TrimPrefix(r.URL.Path, "/")))
		}
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "")
	gConfig.CacheEnabled = true

	args := []string{"as15169", "Example.com", "1.1.1.1", "AS9009"}
	var outs []string
	for range 2 {
		out, err := captureStdout(t, func() error {
			return runLookup(t.Context(), args, lookupOpts{format: lib.FormatJSONL})
		})
		if err != nil {
			t.Fatal(err)
		}
		outs = append(outs, out)
	}

	want := []string{
		"GET /1.1.1.1", "GET /asn/15169", "GET /domain/Example.com", "GET /asn/9009",
		"GET /asn/15169", "GET /domain/Example.com", "GET /asn/9009",
	}
	if strings.Join(requests, "\n") != strings.Join(want, "\n") {
		t.Errorf("requested\n%s\nwant\n%s", strings.Join(requests, "\n"), strings.Join(want, "\n"))
	}
	for _, out := range outs {
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) != 4 || !strings.Contains(lines[0], `"ip":"1.1.1.1"`) ||
			!strings.HasPrefix(lines[1], `{"allocated":"2000-03-30","asn":15169,`) ||
			!strings.HasPrefix(lines[2], `{"domain":"Example.com",`) ||
			!strings.HasPrefix(lines[3], `{"allocated":"2000-03-30","asn":9009,`) {
			t.Errorf("wrote\n%s\nwant the address, then the two AS numbers and the domain as typed", out)
		}
	}
}

// One AS or one domain is one answer, so it prints the readable block, as one
// address does; beside an address it is a second answer, so JSON, keyed by
// what was looked up. bulk is always the machine format.
func TestAnASOrADomainCountsAsAnAnswer(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/asn/"):
			_, _ = fmt.Fprint(w, `{"asn":15169,"name":"Google LLC","country":"US","registry":"arin",`+
				`"allocated":"2000-03-30","domain":"google.com"}`)
		default:
			_ = json.NewEncoder(w).Encode(answerFor(strings.TrimPrefix(r.URL.Path, "/")))
		}
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "")

	alone, err := captureStdout(t, func() error {
		return runLookup(t.Context(), []string{"AS15169"}, lookupOpts{})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(alone, "asn        15169\nname       Google LLC\n") {
		t.Errorf("one AS printed\n%s\nwant the readable block", alone)
	}

	both, err := captureStdout(t, func() error {
		return runLookup(t.Context(), []string{"9.1.0.1", "as15169"}, lookupOpts{})
	})
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]map[string]any
	if err := json.Unmarshal([]byte(both), &parsed); err != nil || parsed["AS15169"]["name"] != "Google LLC" ||
		parsed["9.1.0.1"]["ip"] != "9.1.0.1" {
		t.Errorf("an address and an AS printed\n%s\nwant JSON keyed by each, the AS as AS<n> (%v)", both, err)
	}

	bulk, err := captureStdout(t, func() error {
		return runLookup(t.Context(), []string{"AS15169"}, lookupOpts{forceBulk: true})
	})
	if err != nil || !strings.HasPrefix(bulk, "{\n  \"AS15169\": {") {
		t.Errorf("bulk of one AS printed\n%s\nerr %v; want JSON", bulk, err)
	}
}

// An AS or a domain the API refuses gets its error in its place, and the run
// exits 1, as an address's does.
func TestARefusedDomainIsUnanswered(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprint(w, `{"error":"not a valid IP address, AS number or domain"}`)
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "")

	out, err := captureStdout(t, func() error {
		return runLookup(t.Context(), []string{"xn--a.example", "AS1"}, lookupOpts{format: lib.FormatJSONL})
	})
	if err != errUnanswered {
		t.Errorf("runLookup = %v, want errUnanswered", err)
	}
	want := `{"domain":"xn--a.example","error":"internetdata: bad_request (HTTP 400): ` +
		`not a valid IP address, AS number or domain"}` + "\n" +
		`{"asn":1,"error":"internetdata: bad_request (HTTP 400): ` +
		`not a valid IP address, AS number or domain"}` + "\n"
	if out != want {
		t.Errorf("wrote\n%s\nwant\n%s", out, want)
	}
}

// A list, piped or in a file, is read for addresses alone: an AS or a domain on
// one of its lines is skipped, as a header line is, and never looked up.
func TestAListIsReadForAddressesAlone(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(answerFor(strings.TrimPrefix(r.URL.Path, "/")))
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "")

	file := filepath.Join(t.TempDir(), "list.txt")
	if err := os.WriteFile(file, []byte("target\nAS15169\nexample.com\n9.1.0.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := captureStdout(t, func() error {
		return runLookup(t.Context(), []string{file},
			lookupOpts{format: lib.FormatJSONL, input: iputil.Opts{Files: true}})
	}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(paths, " ") != "/9.1.0.1" {
		t.Errorf("requested %v, want the list's address alone", paths)
	}
}

// Beside an address, standard input is read at a "-" alone: a CI step and Node's spawn leave it an open
// pipe nobody writes to, and a shell loop's is the rest of its own list. Private addresses, answered here.
func TestStandardInputIsReadBesideAnAddressOnlyAtADash(t *testing.T) {
	for _, c := range []struct {
		name  string
		args  []string
		piped string // written and closed, or left open and silent when empty
		want  string
	}{
		{"open and silent", []string{"10.0.0.9"}, "", "10.0.0.9"},
		{"a list, no dash", []string{"10.0.0.9"}, "10.0.0.1\n", "10.0.0.9"},
		{"a list at the dash", []string{"10.0.0.9", "-", "10.0.0.8"}, "10.0.0.1\n10.0.0.2\n",
			"10.0.0.9 10.0.0.1 10.0.0.2 10.0.0.8"},
		{"a list alone", nil, "10.0.0.1\n10.0.0.2\n", "10.0.0.1 10.0.0.2"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _, _ = r.Close(), w.Close() })
			if c.piped != "" {
				_, _ = w.WriteString(c.piped)
				_ = w.Close()
			}
			// A regression waits on the pipe for good, so end its wait rather than the test run's.
			late := time.AfterFunc(5*time.Second, func() {
				t.Error("still waiting for standard input after 5 s")
				_ = w.Close()
			})
			defer late.Stop()
			if got, _ := lookedUp(t, r, c.args...); got != c.want {
				t.Errorf("looked up %q, want %q", got, c.want)
			}
		})
	}
}

// A list is read as people write one: commas, semicolons and quotation marks are no part of an address,
// and what was no address is named at the end without failing the command.
func TestAListIsReadLooselyAndSaysWhatItSkipped(t *testing.T) {
	for _, c := range []struct{ list, want, note string }{
		{"\"10.0.0.1\",x\n10.0.0.3,10.0.0.9\n", "10.0.0.1 10.0.0.3 10.0.0.9",
			"skipped 1 entry that is no IP address: \"x\"\n"},
		{"ip_address;note\n10.0.0.1;AS9009\n", "10.0.0.1",
			"skipped 3 entries that are no IP address, the first: \"ip_address\"\n"},
		{"10.0.0.3-10.0.0.5\n", "10.0.0.3 10.0.0.4 10.0.0.5", ""},
	} {
		file := filepath.Join(t.TempDir(), "list.csv")
		if err := os.WriteFile(file, []byte(c.list), 0o600); err != nil {
			t.Fatal(err)
		}
		got, note := lookedUp(t, os.Stdin, file)
		if got != c.want || note != c.note {
			t.Errorf("%q: looked up %q and noted %q, want %q and %q", c.list, got, note, c.want, c.note)
		}
	}
	// Typed as an argument, a comma still writes a range.
	if got, _ := lookedUp(t, os.Stdin, "10.0.0.3,10.0.0.5"); got != "10.0.0.3 10.0.0.4 10.0.0.5" {
		t.Errorf("a typed range looked up %q", got)
	}
}

// lookedUp runs `bulk --csv -f ip` with args and stdin, and returns the addresses it printed and what it
// wrote to standard error.
func lookedUp(t *testing.T, stdin *os.File, args ...string) (addrs, note string) {
	t.Helper()
	isolateConfig(t)
	t.Setenv("INTERNETDATA_API_KEY", "")
	t.Setenv("INTERNETDATA_SESSION", "")
	savedArgs, savedFlags, savedStdin := os.Args, pflag.CommandLine, os.Stdin
	savedConfig, savedNoCache := gConfig, fNoCache
	t.Cleanup(func() {
		os.Args, pflag.CommandLine, os.Stdin = savedArgs, savedFlags, savedStdin
		gConfig, fNoCache = savedConfig, savedNoCache
	})
	os.Args = append([]string{"internetdata", "bulk", "--csv", "--nocache", "-f", "ip"}, args...)
	pflag.CommandLine = pflag.NewFlagSet("internetdata", pflag.ContinueOnError)
	os.Stdin, gConfig = stdin, NewConfig()

	note, err := captureFile(t, &os.Stderr, func() (err error) {
		addrs, err = captureStdout(t, cmdBulk)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(addrs)[1:], " "), note
}

// One CSV holds one kind of answer, so typing an address beside an AS asks for
// two, and is refused before anything is looked up.
func TestCSVOfTwoKindsIsRefusedFirst(t *testing.T) {
	var requests atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.NotFound(w, r)
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "")

	for _, args := range [][]string{{"9.1.0.1", "AS15169"}, {"AS15169", "example.com"}} {
		_, err := captureStdout(t, func() error {
			return runLookup(t.Context(), args, lookupOpts{format: lib.FormatCSV})
		})
		if !errors.Is(err, lib.ErrMixedCSV) {
			t.Errorf("%v as CSV: %v, want ErrMixedCSV", args, err)
		}
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("sent %d request(s) before refusing", n)
	}
}

// A typed argument is an address, a range, a CIDR, an AS, a domain or a file that exists: anything
// else is named back rather than skipped, as a list file's unparseable lines are.
func TestCheckArgs(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "addresses.txt")
	if err := os.WriteFile(file, []byte("ip\n8.8.8.8\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		arg  string
		want string
		kind lib.Kind
	}{
		{"8.8.8.8", "", lib.KindAddress},
		{"2001:db8::1", "", lib.KindAddress},
		{"10.0.0.0/30", "", lib.KindAddress},
		{"1.1.1.1-1.1.1.3", "", lib.KindAddress},
		{file, "", lib.KindAddress},
		{"-", "", lib.KindAddress},
		{"AS15169", "", lib.KindASN},
		{"as15169", "", lib.KindASN},
		{"example.com", "", lib.KindDomain},
		{"Bücher.example", "", lib.KindDomain},
		{"example.com.", "", lib.KindDomain},
		{"adresses", "not an IP, CIDR, range, AS, domain or readable file", 0},
		{"not-an-ip", "not an IP, CIDR, range, AS, domain or readable file", 0},
		{"8.8.8.888", "not an IP, CIDR, range, AS, domain or readable file", 0},
		{"https://example.com", "not an IP, CIDR, range, AS, domain or readable file", 0},
		{"-example.com", "not an IP, CIDR, range, AS, domain or readable file", 0},
		{"example..com", "not an IP, CIDR, range, AS, domain or readable file", 0},
		{"AS-1", "not an IP, CIDR, range, AS, domain or readable file", 0},
	}
	for _, c := range cases {
		targets, err := checkArgs([]string{"8.8.8.8", c.arg})
		if c.want == "" && err != nil {
			t.Errorf("%q: %v, want no error", c.arg, err)
		}
		if c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%q: %v, want an error containing %q", c.arg, err, c.want)
		}
		if c.want != "" {
			continue
		}
		if kind, _ := classify(c.arg); kind != c.kind {
			t.Errorf("%q is kind %d, want %d", c.arg, kind, c.kind)
		}
		if wantTargets := c.kind != lib.KindAddress; wantTargets != (len(targets) == 1) {
			t.Errorf("%q gave targets %v", c.arg, targets)
		}
	}

	// A file named as a domain is the file: a list is what it names when one is there.
	t.Chdir(dir)
	if err := os.WriteFile("list.example", []byte("8.8.8.8\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if kind, ok := classify("list.example"); !ok || kind != lib.KindAddress {
		t.Errorf("a file named list.example is kind %d, want a list of addresses", kind)
	}
}

// Without a key each address is its own lookup, and as many are in flight as
// --concurrency allows: no more, and no fewer, or a bulk run is as slow as one
// address at a time.
func TestLookupsWithoutAKeyRunAtTheConcurrency(t *testing.T) {
	const width = 4
	var inFlight, peak atomic.Int32
	var opened sync.Once
	release := make(chan struct{})
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := inFlight.Add(1)
		defer inFlight.Add(-1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		if n == width {
			opened.Do(func() { close(release) })
		}
		select {
		case <-release:
		case <-time.After(2 * time.Second):
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(answerFor(strings.TrimPrefix(r.URL.Path, "/")))
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "")
	savedConcurrency := fConcurrency
	t.Cleanup(func() { fConcurrency = savedConcurrency })
	fConcurrency = width

	addrs := make([]string, 3*width)
	for i := range addrs {
		addrs[i] = fmt.Sprintf("9.1.0.%d", i+1)
	}
	if _, err := captureStdout(t, func() error {
		return runLookup(t.Context(), addrs, lookupOpts{format: lib.FormatJSONL})
	}); err != nil {
		t.Fatal(err)
	}
	if p := peak.Load(); p != width {
		t.Errorf("at most %d lookup(s) were in flight, want %d", p, width)
	}
}

// A --field is checked against what the arguments ask about: an AS's field is
// no typo beside an AS, and is one beside addresses alone, as an address's is
// beside an AS: standard input adds addresses only at a "-", or alone.
func TestFieldsAreCheckedAgainstWhatIsTyped(t *testing.T) {
	for _, c := range []struct {
		args []string
		want []lib.Kind
	}{
		{nil, []lib.Kind{lib.KindAddress}},
		{[]string{"1.1.1.1", "10.0.0.0/30"}, []lib.Kind{lib.KindAddress}},
		{[]string{"AS15169"}, []lib.Kind{lib.KindASN}},
		{[]string{"AS15169", "-"}, []lib.Kind{lib.KindASN, lib.KindAddress}},
		{[]string{"example.com", "1.1.1.1", "AS1"}, []lib.Kind{lib.KindDomain, lib.KindAddress, lib.KindASN}},
	} {
		if got := answerKinds(c.args); !reflect.DeepEqual(got, c.want) {
			t.Errorf("answerKinds(%v) = %v, want %v", c.args, got, c.want)
		}
	}

	isolateConfig(t)
	savedArgs, savedFlags, savedConfig := os.Args, pflag.CommandLine, gConfig
	t.Cleanup(func() { os.Args, pflag.CommandLine, gConfig = savedArgs, savedFlags, savedConfig })
	for _, c := range []struct {
		cmd  func() error
		args []string
	}{
		{cmdDefault, []string{"internetdata", "1.1.1.1", "-f", "registry"}},
		{cmdBulk, []string{"internetdata", "bulk", "1.1.1.1", "-f", "registry"}},
		{cmdMyIP, []string{"internetdata", "myip", "-f", "registry"}},
		// A row of the readable block's web, whose name is one field.
		{cmdDefault, []string{"internetdata", "1.1.1.1", "-f", "web.port"}},
	} {
		os.Args = c.args
		pflag.CommandLine = pflag.NewFlagSet("internetdata", pflag.ContinueOnError)
		gConfig = NewConfig()
		_, err := captureStdout(t, c.cmd)
		want := "unknown field(s): registry"
		if c.args[len(c.args)-1] == "web.port" {
			want = "unknown field(s): web.port; web is a list, selected whole as web"
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v, want %s", c.args, err, want)
		}
	}
}

// Login checks a key with a lookup, which any key may make, so a key without
// the db.download scope is stored, and a key the API refuses is not.
func TestLoginChecksAKeyWithALookup(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	var refuse atomic.Bool
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.URL.Path+" "+r.Header.Get("Authorization"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if refuse.Load() {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprint(w, `{"error":"invalid API key"}`)
			return
		}
		_ = json.NewEncoder(w).Encode(answerFor(strings.TrimPrefix(r.URL.Path, "/")))
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "")

	if err := checkKey("k_lookups_only", api.URL); err != nil {
		t.Errorf("a key the lookup took was refused: %v", err)
	}
	refuse.Store(true)
	if err := checkKey("k_refused", api.URL); err == nil || !strings.Contains(err.Error(), "was not accepted") {
		t.Errorf("a key the lookup refused: %v, want it refused", err)
	}
	want := []string{"/1.1.1.1 Bearer k_lookups_only", "/1.1.1.1 Bearer k_refused"}
	mu.Lock()
	defer mu.Unlock()
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("requested %v, want %v", seen, want)
	}
}

// useAPI points the next client at api, with key, or none, and nothing cached.
func useAPI(t *testing.T, api, key string) {
	t.Helper()
	isolateConfig(t)
	t.Setenv("INTERNETDATA_API_KEY", key)
	t.Setenv("INTERNETDATA_SESSION", "")
	savedConfig, savedBaseURL, savedNoCache := gConfig, fBaseURL, fNoCache
	t.Cleanup(func() { gConfig, fBaseURL, fNoCache = savedConfig, savedBaseURL, savedNoCache })
	gConfig, fBaseURL, fNoCache = NewConfig(), api, false
	gConfig.CacheEnabled = false
}

// answerFor is Unlimited's answer about ip: every member the API requires, which
// the SDK refuses an answer without.
func answerFor(ip string) map[string]any {
	var answer map[string]any
	if err := json.Unmarshal([]byte(answerJSON(ip)), &answer); err != nil {
		panic(err)
	}
	return answer
}

// answerJSON is answerFor as the API serves it, and as the CLI writes it back:
// without is_bot, the seven service flags and the AS's type since 2026-11-26, and
// without the company and the abuse contact since 2026-11-28.
func answerJSON(ip string) string {
	return `{"asn":{"asn":0,"country":"","domain":"","name":"","prefix":"","rpki_status":""},` +
		`"hostname":"","ip":"` + ip + `","is_anycast":false,` +
		`"is_bogon":false,"is_relay":false,"is_tor":false,` +
		`"location":{"continent":"","continent_name":"","country":"","country_name":"","currency_code":"",` +
		`"currency_name":"","currency_symbol":"","flag_emoji":"","flag_unicode":"","timezone":""},` +
		`"relay":{},"tor":{}}`
}

// An answer with cap_reached true has the basics: it prints as any other, the AS's
// and the domain's too, then the command fails with the SDK's quota_exceeded, so
// a script stops, and the answer is never cached.
func TestACappedAnswerPrintsThenFailsTheCommand(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/batch":
			var in struct {
				IPs []string `json:"ips"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			mu.Lock()
			asked = append(asked, in.IPs...)
			mu.Unlock()
			results := make(map[string]any, len(in.IPs))
			for _, ip := range in.IPs {
				results[ip] = answerFor(ip)
				results[ip].(map[string]any)["cap_reached"] = ip == "9.3.0.1"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"results": results, "errors": map[string]any{}})
		case strings.HasPrefix(r.URL.Path, "/asn/"):
			_, _ = fmt.Fprint(w, `{"asn":13335,"name":"N","country":"US","registry":"arin",`+
				`"allocated":"2000-03-30","domain":"n.example","cap_reached":true}`)
		default:
			_, _ = fmt.Fprint(w, `{"domain":"example.com","is_registered":true,"has_a":true,"has_aaaa":false,`+
				`"has_mx":false,"has_ns":true,"has_cname":false,"cap_reached":false}`)
		}
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "paid-key")
	gConfig.CacheEnabled = true

	args := []string{"9.3.0.1", "9.3.0.2", "AS13335", "example.com"}
	for run := range 2 {
		out, err := captureStdout(t, func() error {
			return runLookup(t.Context(), args, lookupOpts{format: lib.FormatJSONL})
		})
		var apiErr *internetdata.Error
		if !errors.As(err, &apiErr) || apiErr.Kind != internetdata.KindQuotaExceeded {
			t.Errorf("run %d: runLookup = %v, want quota_exceeded", run, err)
		}
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) != len(args) {
			t.Fatalf("run %d: wrote %d line(s), want %d:\n%s", run, len(lines), len(args), out)
		}
		for i, capped := range []bool{true, false, true, false} {
			if strings.Contains(lines[i], `"error"`) || strings.Contains(lines[i], `"cap_reached":true`) != capped {
				t.Errorf("run %d: wrote %s, want the answer, capped %v", run, lines[i], capped)
			}
		}
	}
	if got := strings.Join(asked, " "); got != "9.3.0.1 9.3.0.2 9.3.0.1" && got != "9.3.0.2 9.3.0.1 9.3.0.1" {
		t.Errorf("asked for %s, want both, then the capped one again", got)
	}
}

// A free key past its day is answered the basics, a 200, on every lookup, never a
// spent allowance's 429: each address is still asked, and printed.
func TestACappedAnswerSpendsNoAllowance(t *testing.T) {
	var gets atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusPaymentRequired)
			_, _ = fmt.Fprint(w, `{"error":"POST /batch needs a paid plan"}`)
			return
		}
		gets.Add(1)
		answer := answerFor(strings.TrimPrefix(r.URL.Path, "/"))
		answer["cap_reached"] = true
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "free-key")
	savedWidth := fConcurrency
	t.Cleanup(func() { fConcurrency = savedWidth })
	fConcurrency = 1

	addrs := []string{"9.3.1.1", "9.3.1.2", "9.3.1.3"}
	out, err := captureStdout(t, func() error {
		return runLookup(t.Context(), addrs, lookupOpts{format: lib.FormatJSONL})
	})
	var apiErr *internetdata.Error
	if !errors.As(err, &apiErr) || apiErr.Kind != internetdata.KindQuotaExceeded {
		t.Errorf("runLookup = %v, want quota_exceeded", err)
	}
	if g := gets.Load(); int(g) != len(addrs) {
		t.Errorf("sent %d GET(s), want one for each of %d", g, len(addrs))
	}
	if n := strings.Count(out, `"cap_reached":true`); n != len(addrs) {
		t.Errorf("printed %d capped answer(s), want %d:\n%s", n, len(addrs), out)
	}
}

// Past its address's day a lookup without a key is answered 429 with no Retry-After, which the SDK
// never retries, and every lookup after it would be refused the same way, an AS's and a domain's
// too, so none is sent: each carries the API's message, which names where to get a free key.
func TestASpentKeylessDaySendsNoMoreLookups(t *testing.T) {
	const spent = "lookups without an API key are used up for today; a free key answers on: " +
		"https://app.internetdata.io/auth/signup"
	var gets atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gets.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = fmt.Fprintf(w, `{"error": %q}`, spent)
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "")
	savedWidth := fConcurrency
	t.Cleanup(func() { fConcurrency = savedWidth })
	fConcurrency = 1

	args := []string{"9.2.0.1", "9.2.0.2", "9.2.0.3", "AS13335", "example.com"}
	out, err := captureStdout(t, func() error {
		return runLookup(t.Context(), args, lookupOpts{format: lib.FormatJSONL})
	})
	if err != errUnanswered {
		t.Errorf("runLookup = %v, want errUnanswered", err)
	}
	if g := gets.Load(); g != 1 {
		t.Errorf("sent %d lookup(s), want 1: none after the day was spent, and that one never retried", g)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for _, line := range lines {
		if !strings.Contains(line, "quota_exceeded (HTTP 429): "+spent) {
			t.Errorf("wrote %s, want the API's message", line)
		}
	}
	if len(lines) != len(args) {
		t.Errorf("wrote %d line(s), want one for each of %d:\n%s", len(lines), len(args), out)
	}
}

// The basics leave is_bot, the seven service flags, the AS's type, the company and
// the abuse contact out: every lookup prints them absent, the one served from the
// cache too, and a paid answer's false and its company stay.
func TestAFlagTheAnswerLeftOutIsAbsentNotFalse(t *testing.T) {
	paid := answerFor("9.1.0.2")
	paid["is_bot"] = false
	paid["is_vpn"] = false
	paid["company"] = map[string]any{"name": "Example", "domain": "example.com"}
	paid["abuse"] = map[string]any{"email": "abuse@example.com"}
	var requests atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		answer := answerFor(strings.TrimPrefix(r.URL.Path, "/"))
		if r.URL.Path == "/9.1.0.2" {
			answer = paid
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "")
	gConfig.CacheEnabled = true

	for _, run := range []string{"fetched", "cached"} {
		out, err := captureStdout(t, func() error {
			return runLookup(t.Context(), []string{"9.1.0.1", "9.1.0.2"}, lookupOpts{format: lib.FormatJSONL})
		})
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) != 2 {
			t.Fatalf("%s: wrote %d line(s), want 2:\n%s", run, len(lines), out)
		}
		for _, line := range lines {
			paidLine := strings.Contains(line, `"9.1.0.2"`)
			for _, member := range []string{`"is_bot":false`, `"company":{`, `"abuse":{`} {
				if got := strings.Contains(line, member); got != paidLine {
					t.Errorf("%s: %s printed is %v, want %v:\n%s", run, member, got, paidLine, line)
				}
			}
			for _, member := range []string{`"is_carrier"`, `"is_bittorrent"`, `"type"`} {
				if strings.Contains(line, member) {
					t.Errorf("%s: %s printed, which the answer left out:\n%s", run, member, line)
				}
			}
		}
	}
	if n := requests.Load(); n != 2 {
		t.Errorf("sent %d request(s), want 2: the second run reads the cache", n)
	}
}

// A field asked for with --field that the plan does not include is named on standard error, once a run,
// and standard output stays as it was. From the cache, it also says how to ask again.
func TestASelectedFieldThePlanLacksIsNamed(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusPaymentRequired)
			_, _ = fmt.Fprint(w, `{"error":"POST /batch needs a paid plan"}`)
			return
		}
		ip := strings.TrimPrefix(r.URL.Path, "/")
		answer := answerFor(ip)
		answer["cap_reached"] = ip == "9.5.0.9"
		if ip == "9.5.0.4" || ip == "9.5.0.5" {
			answer["place"] = map[string]any{}
		}
		if ip == "9.5.0.5" {
			answer["place"] = map[string]any{"category": "airport"}
		}
		if ip == "9.5.0.6" {
			answer["reverse_ip"] = map[string]any{"total": 2, "domains": []string{"a.example", "b.example"}}
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(api.Close)
	useAPI(t, api.URL, "free-key")
	gConfig.CacheEnabled = true

	const named = "not on your plan, so left out of the answer: ssh, web (see https://internetdata.io/pricing)\n"
	const cached = "that answer is from the cache; if your plan has changed since, add --nocache\n"
	for _, c := range []struct {
		name   string
		args   []string
		fields []string
		stdout string
		stderr string
	}{
		{"two addresses", []string{"9.5.0.1", "9.5.0.2"}, []string{"ssh", "web", "tor"}, "{\"tor\":{}}\n{\"tor\":{}}\n", named},
		{"again, from the cache", []string{"9.5.0.1"}, []string{"ssh", "web"}, "{}\n", named + cached},
		{"fields it has", []string{"9.5.0.1"}, []string{"tor"}, "{\"tor\":{}}\n", ""},
		{"a field the first answer cannot tell of", []string{"9.5.0.4", "9.5.0.5"}, []string{"place.name"},
			"{\"place\":{}}\n{\"place\":{}}\n", strings.Replace(named, "ssh, web", "place.name", 1)},
		{"a bogon, which no plan answers", []string{"10.0.0.1"}, []string{"user_agent"}, "{}\n", ""},
		{"a field under the name it had before", []string{"9.5.0.6"}, []string{"hosted_domains.total"}, "{}\n",
			"hosted_domains.total is now reverse_ip.total, so ask for that instead\n"},
	} {
		var stdout string
		stderr, err := captureFile(t, &os.Stderr, func() error {
			var err error
			stdout, err = captureStdout(t, func() error {
				return runLookup(t.Context(), c.args, lookupOpts{format: lib.FormatJSONL, fields: c.fields})
			})
			return err
		})
		if err != nil || stdout != c.stdout || stderr != c.stderr {
			t.Errorf("%s: %v\nstdout %q, want %q\nstderr %q, want %q", c.name, err, stdout, c.stdout, stderr, c.stderr)
		}
	}
	// A capped answer has the basics alone, whatever the plan.
	stderr, _ := captureFile(t, &os.Stderr, func() error {
		_, err := captureStdout(t, func() error {
			return runLookup(t.Context(), []string{"9.5.0.9"}, lookupOpts{fields: []string{"ssh"}})
		})
		return err
	})
	if stderr != "" {
		t.Errorf("a capped answer blamed the plan: %q", stderr)
	}
}
