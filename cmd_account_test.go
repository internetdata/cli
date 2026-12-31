package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const alertID = "0b0f2a56-4c37-4d5c-9a0e-0d3a5f6f4c11"

var madeKey = map[string]any{
	"rc": "SUCCESS", "id": "10c2b437-3aa2-4a63-bd17-8e7c8c7f0def", "key": "k-new-secret", "name": "web",
}

// With nobody to ask, a change that was not told --yes sends nothing.
func TestAccountChangesNothingUnasked(t *testing.T) {
	for _, args := range [][]string{
		{"usage", "add-alert", "90"},
		{"usage", "update-alert", alertID, "80"},
		{"usage", "delete-alert", alertID},
		{"key", "add", "--name", "web", "--scope", "ip.lookup"},
		{"key", "rotate"},
		{"key", "revoke"},
	} {
		_, stderr, changes := runAccount(t, answerWith(http.StatusOK, madeKey), nil, args...)
		if len(changes) != 0 || !strings.Contains(stderr, "--yes") {
			t.Errorf("%v: sent %q, said %q", args, changes, stderr)
		}
	}
}

func TestAccountSendsWhatWasTyped(t *testing.T) {
	alert := map[string]any{"rc": "SUCCESS", "alert": map[string]any{
		"id": alertID, "threshold_pct": 80, "name": "", "label": "80%",
		"created": "2026-12-29T08:00:00Z", "updated": "2026-12-29T08:00:00Z",
	}}
	for _, c := range []struct {
		answer map[string]any
		args   []string
		want   string
	}{
		{alert, []string{"usage", "add-alert", "80%"}, `POST /api/v1/iam/usage/alerts {"threshold_pct":80}`},
		// An empty name removes it, so it is sent, and a name not given is not.
		{alert, []string{"usage", "update-alert", alertID, "--name", ""},
			`PUT /api/v1/iam/usage/alerts/` + alertID + ` {"name":""}`},
		{alert, []string{"usage", "update-alert", alertID, "80"},
			`PUT /api/v1/iam/usage/alerts/` + alertID + ` {"threshold_pct":80}`},
		{madeKey, []string{"key", "add", "--name", "web", "--scope", "ip.lookup,db.download", "--from", "203.0.113.0/24",
			"--expires", "2027-04-01"},
			`POST /api/v1/iam/apikeys {"name":"web","allowed_scopes":["ip.lookup","db.download"],` +
				`"allowed_cidrs":["203.0.113.0/24"],"expires":"2027-04-01T00:00:00Z"}`},
	} {
		_, stderr, changes := runAccount(t, answerWith(http.StatusOK, c.answer), nil, append(c.args, "--yes")...)
		if len(changes) != 1 || changes[0] != c.want {
			t.Errorf("%v: sent %q, want %q\n%s", c.args, changes, c.want, stderr)
		}
	}
}

// The new secret goes to the file or to standard output, never both, and an
// existing file is refused before a key is made or replaced.
func TestKeyFileHoldsTheSecret(t *testing.T) {
	ok := answerWith(http.StatusOK, madeKey)
	for _, args := range [][]string{
		{"key", "rotate", "--yes"},
		{"key", "rotate", "--yes", "--json"},
		{"key", "add", "--name", "web", "--scope", "ip.lookup", "--yes"},
	} {
		if stdout, _, _ := runAccount(t, ok, nil, args...); !strings.Contains(stdout, "k-new-secret") {
			t.Errorf("%v printed %q, want the secret", args, stdout)
		}
		file := filepath.Join(t.TempDir(), "key")
		stdout, stderr, _ := runAccount(t, ok, nil, append(args, "--key-file", file)...)
		if strings.Contains(stdout+stderr, "k-new-secret") {
			t.Errorf("%v with a file printed the secret: %q %q", args, stdout, stderr)
		}
		if body, err := os.ReadFile(file); err != nil || string(body) != "k-new-secret\n" {
			t.Errorf("%v: the file holds %q, err %v", args, body, err)
		}
		if _, _, changes := runAccount(t, ok, nil, append(args, "--key-file", file)...); len(changes) != 0 {
			t.Errorf("%v over an existing file sent %q", args, changes)
		}
	}
	// A refusal leaves no empty file behind.
	file := filepath.Join(t.TempDir(), "key")
	runAccount(t, answerWith(http.StatusForbidden, map[string]any{"rc": "EXCEEDS_KEY"}), nil,
		"key", "rotate", "--yes", "--key-file", file)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("a refused rotation left %s, err %v", file, err)
	}
}

// Every session that holds the rotated key gets its new secret, and no other.
func TestRotateReplacesTheStoredKey(t *testing.T) {
	isolateConfig(t)
	cfg := NewConfig()
	for name, key := range map[string]string{"laptop": "old", "same": "old", "other": "theirs"} {
		cfg.Sessions[name] = &Session{Key: key, Created: time.Now()}
	}
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	stored, err := replaceStoredKey("old", "new")
	if err != nil || strings.Join(stored, " ") != "laptop same" {
		t.Errorf("stored in %q, err %v", stored, err)
	}
	if cfg, err = LoadConfig(); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"laptop": "new", "same": "new", "other": "theirs"} {
		if got := cfg.Sessions[name].Key; got != want {
			t.Errorf("session %s holds %q, want %q", name, got, want)
		}
	}
}

func TestAccountErrorsNameThePermission(t *testing.T) {
	forbidden := answerWith(http.StatusForbidden, map[string]any{"rc": "FORBIDDEN"})
	for want, args := range map[string][]string{
		"'See usage'":            {"usage", "history"},
		"'Manage usage alerts'":  {"usage", "delete-alert", alertID, "--yes"},
		"'Make narrower keys'":   {"key", "revoke", "--yes"},
		"'Manage database deliv": {"delivery", "list"},
	} {
		if _, stderr, _ := runAccount(t, forbidden, nil, args...); !strings.Contains(stderr, want) {
			t.Errorf("%v: said %q, want %s", args, stderr, want)
		}
	}
	// Another 403 is not about a permission, and its code says what it is about.
	other := answerWith(http.StatusForbidden, map[string]any{"rc": "KEY_OVER_HTTP"})
	if _, stderr, _ := runAccount(t, other, nil, "usage", "history"); strings.Contains(stderr, "permission") {
		t.Errorf("KEY_OVER_HTTP blamed a permission: %q", stderr)
	}
}

// A flag the subcommand would ignore, or one an unset shell variable left empty, lets a change through
// without the limit that was typed.
func TestAccountRefusesAFlagItWouldIgnore(t *testing.T) {
	add := []string{"key", "add", "--name", "web", "--scope", "ip.lookup", "--yes"}
	for want, args := range map[string][]string{
		"takes no --expires":       {"key", "rotate", "--expires", "90d", "--yes"},
		"takes no --database":      {"delivery", "send", destinationID, "--database", "vpn_ip_v1", "--yes"},
		"takes no --since":         {"usage", "alerts", "--since", "7d"},
		"takes no --json (del)":    {"delivery", "delete", destinationID, "--yes", "--json"},
		"takes no --json (rsd)":    {"delivery", "resend", destinationID, "msg_1", "--yes", "--json"},
		"takes no --json (stp)":    {"delivery", "setup", destinationID, "--json"},
		"takes no --json (rev)":    {"key", "revoke", "--yes", "--json"},
		"takes no --json (al)":     {"usage", "delete-alert", alertID, "--yes", "--json"},
		"--from is empty":          append(add[:len(add):len(add)], "--from", ""),
		"--expires is empty":       append(add[:len(add):len(add)], "--expires="),
		"--key-file is empty":      append(add[:len(add):len(add)], "--key-file", ""),
		"--key is empty":           {"key", "revoke", "--key", "", "--yes"},
		"--key is empty (space)":   {"key", "revoke", "--key", "   ", "--yes"},
		"--session is empty":       {"key", "rotate", "--session=", "--yes"},
		"--base-url is empty":      {"delivery", "delete", destinationID, "--base-url", "", "--yes"},
		"plans --key is empty":     {"plans", "--key", ""},
		"plans --key is empty (s)": {"plans", "--key", "   "},
	} {
		wantText := strings.TrimPrefix(strings.Split(want, " (")[0], "plans ")
		_, stderr, changes := runAccount(t, answerWith(http.StatusOK, madeKey), nil, args...)
		if len(changes) != 0 || !strings.Contains(stderr, wantText) {
			t.Errorf("%v: sent %q, said %q, want %q", args, changes, stderr, wantText)
		}
	}
}

// The general flags may come before any command, as `--nocache db list` does.
func TestAccountTakesTheGeneralFlags(t *testing.T) {
	list := answerWith(http.StatusOK, map[string]any{"rc": "SUCCESS", "alerts": []any{}, "max": 10})
	if stdout, stderr, _ := runAccount(t, list, nil, "--nocache", "--concurrency", "2", "usage", "alerts"); !strings.Contains(stdout, "no alerts") {
		t.Errorf("printed %q, said %q", stdout, stderr)
	}
}

// Every subcommand is one completion knows, which is where checkFlags reads its flags.
func TestCompletionKnowsEveryAccountCommand(t *testing.T) {
	names := map[string][]string{"key": {"add", "rotate", "revoke"}}
	for _, c := range deliveryCommands {
		names["delivery"] = append(names["delivery"], strings.Fields(c.usage)[0])
	}
	for _, c := range usageCommands {
		names["usage"] = append(names["usage"], strings.Fields(c.usage)[0])
	}
	for group, subs := range names {
		for _, sub := range subs {
			if completions.Sub[group].Sub[sub] == nil {
				t.Errorf("completion does not know `%s %s`", group, sub)
			}
		}
	}
}

// Once the old key is dead, a settings file that can't be read is no reason to fail a script that
// brought its own key and is about to store the new one.
func TestRotateOutlivesUnreadableSettings(t *testing.T) {
	isolateConfig(t)
	path, err := ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := replaceStoredKey("old", "new"); err == nil {
		t.Fatal("replaceStoredKey read a broken file")
	}
	api := httptest.NewServer(answerWith(http.StatusOK, madeKey))
	defer api.Close()
	cmd := exec.Command(os.Args[0], "key", "rotate", "--yes")
	cmd.Env = append(os.Environ(), "INTERNETDATA_TEST_RUN_MAIN=1", "INTERNETDATA_API_KEY=k-test",
		"INTERNETDATA_BASE_URL="+api.URL)
	var out, errs strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil || out.String() != "k-new-secret\n" {
		t.Errorf("printed %q, stderr %q, err %v; want the new secret and exit 0", out.String(), errs.String(), err)
	}
	if !strings.Contains(errs.String(), "settings here could not be changed") ||
		strings.Contains(errs.String(), "the new secret is stored in session") {
		t.Errorf("unexpected stderr on unreadable settings: %q", errs.String())
	}
}

func TestPlansOutput(t *testing.T) {
	payURL := "https://app.internetdata.io/billing/plan?plan=starter_1&interval=month&org=o1"
	answer := map[string]any{
		"rc":         "SUCCESS",
		"currency":   "USD",
		"current":    map[string]any{"key": "free", "name": "Free", "interval": nil},
		"scheduled":  nil,
		"blocked_by": nil,
		"plans": []any{
			map[string]any{
				"key": "starter_1", "name": "Starter", "tier": "starter",
				"requests_per_month": 100000, "overage_cents_per_1000": 18,
				"prices": []any{
					map[string]any{"interval": "month", "amount_cents": 2000, "payment_url": payURL},
					map[string]any{"interval": "year", "amount_cents": 20000, "payment_url": nil},
				},
			},
			map[string]any{
				"key": "custom_1", "name": "Custom", "tier": "enterprise",
				"requests_per_month": 20000000, "overage_cents_per_1000": nil,
				"prices": []any{
					map[string]any{"interval": "quarter", "amount_cents": 119950, "payment_url": nil},
				},
			},
		},
	}
	stdout, stderr, _ := runAccount(t, answerWith(http.StatusOK, answer), nil, "--nocache", "plans")
	if stderr != "" {
		t.Errorf("unexpected stderr: %q", stderr)
	}
	for _, want := range []string{
		"current    Free",
		"Starter", "100,000", "$0.18/1,000", "$20/month", payURL, "$200/year",
		"Custom", "enterprise", "20,000,000", "$1,199.50/quarter",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("plans output missing %q:\n%s", want, stdout)
		}
	}

	// Alias, JSON output, and refusal of unexpected arguments.
	jsonOut, stderr, _ := runAccount(t, answerWith(http.StatusOK, answer), nil, "plan", "--json")
	if stderr != "" || !strings.Contains(jsonOut, `"starter_1"`) {
		t.Errorf("plan --json printed %q, stderr %q", jsonOut, stderr)
	}
	if _, stderr, _ := runAccount(t, answerWith(http.StatusOK, answer), nil, "plans", "extra"); !strings.Contains(stderr, "takes no argument") {
		t.Errorf("plans extra said %q", stderr)
	}

	// Scheduled change, current marker, and known + unknown blocked_by values.
	for blocked, wantNote := range map[string]string{
		"BILLING": "https://app.internetdata.io/billing",
		"MANAGED": "managed outside self-serve billing",
		"REVIEW":  "no payment links (REVIEW)",
	} {
		blockedAnswer := map[string]any{
			"rc":       "SUCCESS",
			"currency": "EUR",
			"current":  map[string]any{"key": "max_1", "name": "Max", "interval": "month"},
			"scheduled": map[string]any{
				"key": "scale_1", "name": "Scale", "interval": "year", "effective_at": "2027-02-01T00:00:00Z",
			},
			"blocked_by": blocked,
			"plans": []any{
				map[string]any{
					"key": "max_1", "name": "Max", "tier": "max",
					"requests_per_month": 5000000, "overage_cents_per_1000": 10,
					"prices": []any{
						map[string]any{"interval": "month", "amount_cents": 39900, "payment_url": nil},
					},
				},
			},
		}
		out, errOut, _ := runAccount(t, answerWith(http.StatusOK, blockedAnswer), nil, "plans")
		if errOut != "" {
			t.Errorf("blocked=%s stderr: %q", blocked, errOut)
		}
		for _, want := range []string{
			"current    Max (month)",
			"scheduled  Scale (year), on 2027-02-01T00:00:00Z",
			wantNote,
			"0.10 EUR/1,000", "399 EUR/month", "(current)",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("blocked=%s missing %q:\n%s", blocked, want, out)
			}
		}
	}
}

func TestParseWhen(t *testing.T) {
	for text, want := range map[string]string{
		"2027-04-01":                "2027-04-01T00:00:00Z",
		"2027-04-01T09:00:00Z":      "2027-04-01T09:00:00Z",
		"2027-04-01T09:00:00+05:00": "2027-04-01T09:00:00+05:00",
	} {
		if got, err := parseWhen("--since", text, -1); err != nil || got.Format(time.RFC3339) != want {
			t.Errorf("%q read as %v, err %v; want %s", text, got, err, want)
		}
	}
	for _, direction := range []int{-1, 1} {
		got, err := parseWhen("--since", "30d", direction)
		want := time.Now().AddDate(0, 0, 30*direction)
		if err != nil || got.Sub(want).Abs() > time.Minute {
			t.Errorf("30d in direction %d read as %v, err %v; want about %v", direction, got, err, want)
		}
	}
	for _, text := range []string{"yesterday", "30", "0d", "-3d", "2027-13-01"} {
		if got, err := parseWhen("--since", text, -1); err == nil {
			t.Errorf("%q read as %v, want it refused", text, got)
		}
	}
}
