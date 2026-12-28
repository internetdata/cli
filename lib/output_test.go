package lib

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	internetdata "github.com/internetdata/sdk-go/v3"
	"gopkg.in/yaml.v3"
)

func render(t *testing.T, format Format, opts Opts, bodies ...string) string {
	t.Helper()
	var out strings.Builder
	w := NewWriter(&out, format, opts)
	for _, body := range bodies {
		var v any
		if err := json.Unmarshal([]byte(body), &v); err != nil {
			t.Fatal(err)
		}
		ip, _ := v.(map[string]any)["ip"].(string)
		if err := w.Write(KindAddress, ip, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// renderOne writes one answer of a kind, keyed as given.
func renderOne(t *testing.T, kind Kind, key string, format Format, opts Opts, body string) string {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	w := NewWriter(&out, format, opts)
	if err := w.Write(kind, key, v); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// CSV is the one format where absent and false have to be told apart by
// convention: an empty cell is "not in your plan", the literal false is
// "checked, and no".
func TestCSVAbsentIsEmptyAndFalseIsFalse(t *testing.T) {
	got := render(t, FormatCSV, Opts{}, unlimitedAnswer)
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected a header and one row, got %d lines", len(lines))
	}
	header := strings.Split(lines[0], ",")
	row := strings.Split(lines[1], ",")
	cell := func(name string) string {
		for i, h := range header {
			if h == name && i < len(row) {
				return row[i]
			}
		}
		t.Fatalf("no column %q", name)
		return ""
	}
	if cell("ip") != "146.70.116.130" {
		t.Errorf("ip = %q", cell("ip"))
	}
	// Served and false.
	if cell("is_tor") != "false" {
		t.Errorf("is_tor = %q, want false", cell("is_tor"))
	}
	// Never served.
	if cell("is_vpn") != "" {
		t.Errorf("is_vpn = %q, want empty (absent)", cell("is_vpn"))
	}
}

// The header is the CSV contract and must not move with the answer.
func TestCSVHeaderIsFixed(t *testing.T) {
	free := strings.Split(render(t, FormatCSV, Opts{}, unlimitedAnswer), "\n")[0]
	paid := strings.Split(render(t, FormatCSV, Opts{}, paidAnswer), "\n")[0]
	if free != paid {
		t.Errorf("the header changed with the plan:\n free: %s\n paid: %s", free, paid)
	}
	if free != strings.Join(Columns, ",") {
		t.Errorf("header is not Columns: %s", free)
	}
}

// An AS's CSV is headed by its own columns, and so is a domain's, whatever the
// plan answered.
func TestCSVHeaderIsEachKindsColumns(t *testing.T) {
	for _, c := range []struct {
		kind    Kind
		key     string
		bodies  []string
		columns []string
	}{
		{KindASN, "AS9009", []string{asnUnlimitedAnswer, asnPaidAnswer}, ASNColumns},
		{KindDomain, "example.com", []string{`{"domain":"example.com","is_registered":true}`, domainPaidAnswer},
			DomainColumns},
	} {
		for _, body := range c.bodies {
			header := strings.Split(renderOne(t, c.kind, c.key, FormatCSV, Opts{}, body), "\n")[0]
			if header != strings.Join(c.columns, ",") {
				t.Errorf("%s: header is %s", c.key, header)
			}
		}
	}
}

// One CSV holds one kind of answer, since its header is that kind's columns:
// an answer or an error of another kind is refused rather than written under
// the wrong header.
func TestCSVHoldsOneKind(t *testing.T) {
	var out strings.Builder
	w := NewWriter(&out, FormatCSV, Opts{})
	if err := w.Write(KindAddress, "1.1.1.1", map[string]any{"ip": "1.1.1.1"}); err != nil {
		t.Fatal(err)
	}
	if err := w.Write(KindASN, "AS15169", map[string]any{"asn": 15169}); !errors.Is(err, ErrMixedCSV) {
		t.Errorf("an AS after an address: %v, want ErrMixedCSV", err)
	}
	if err := w.WriteError(KindDomain, "example.com", errors.New("x")); !errors.Is(err, ErrMixedCSV) {
		t.Errorf("a domain's error after an address: %v, want ErrMixedCSV", err)
	}
	if err := w.WriteError(KindAddress, "2.2.2.2", errors.New("x")); err != nil {
		t.Errorf("an address's error after an address: %v", err)
	}
}

// cap_reached comes last, and an address's user_agent went before it in 1.11.0,
// so it stays last. The readable block prints it after the answer's fields,
// where a user reads whether the answer has the basics because its
// organization's allowance is used.
func TestPlanStateComesLast(t *testing.T) {
	const capped = `{"ip":"2.2.2.2","is_tor":false,"is_bogon":false,"cap_reached":true}`
	for _, columns := range [][]string{Columns, ASNColumns, DomainColumns} {
		if last := columns[len(columns)-1]; last != "cap_reached" || slices.Contains(columns, "trial_expired") {
			t.Fatalf("the last column is %s, or trial_expired is still one", last)
		}
	}
	lines := strings.Split(strings.TrimSpace(render(t, FormatPretty, Opts{}, capped)), "\n")
	name, value, _ := strings.Cut(lines[len(lines)-1], " ")
	if name != "cap_reached" || strings.TrimSpace(value) != "true" {
		t.Errorf("the block ends %q, want cap_reached true", lines[len(lines)-1])
	}
	rows := strings.Split(strings.TrimSpace(render(t, FormatCSV, Opts{}, capped)), "\n")
	if !strings.HasSuffix(rows[1], ",true") {
		t.Errorf("the capped row ends %q", rows[1][len(rows[1])-6:])
	}
	asn := renderOne(t, KindASN, "AS9009", FormatPretty, Opts{}, `{"asn":9009,"name":"M","cap_reached":false}`)
	if !strings.HasSuffix(strings.TrimSpace(asn), "cap_reached  false") {
		t.Errorf("the AS block ends:\n%s", asn)
	}
}

// An empty run still emits the header, so a consumer never has to special-case
// a zero-row file.
func TestCSVEmptyStillHasHeader(t *testing.T) {
	got := render(t, FormatCSV, Opts{})
	if strings.TrimSpace(got) != strings.Join(Columns, ",") {
		t.Errorf("got %q", got)
	}
}

// The JSON writer streams, so the object has to be assembled correctly as it
// goes rather than marshaled at the end.
func TestJSONStreamsValidObject(t *testing.T) {
	got := render(t, FormatJSON, Opts{}, unlimitedAnswer, proxyAnswer)
	var parsed map[string]any
	if err := json.Unmarshal([]byte(got), &parsed); err != nil {
		t.Fatalf("not valid JSON: %v\n%s", err, got)
	}
	if len(parsed) != 2 {
		t.Errorf("got %d answers, want 2", len(parsed))
	}
	if _, ok := parsed["146.70.116.130"]; !ok {
		t.Errorf("not keyed by address: %v", keys(parsed))
	}
}

func TestJSONEmptyIsAnEmptyObject(t *testing.T) {
	got := strings.TrimSpace(render(t, FormatJSON, Opts{}))
	if got != "{}" {
		t.Errorf("got %q, want {}", got)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(got), &parsed); err != nil {
		t.Errorf("not valid JSON: %v", err)
	}
}

// A failing address appears in the output beside the good ones rather than
// vanishing, or a bulk run silently answers fewer addresses than it was given.
func TestJSONCarriesPerAddressErrors(t *testing.T) {
	var out strings.Builder
	w := NewWriter(&out, FormatJSON, Opts{})
	if err := w.WriteError(KindAddress, "9.9.9.9", errors.New("rate limit exceeded")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	var parsed map[string]map[string]string
	if err := json.Unmarshal([]byte(out.String()), &parsed); err != nil {
		t.Fatalf("not valid JSON: %v\n%s", err, out.String())
	}
	if parsed["9.9.9.9"]["error"] != "rate limit exceeded" {
		t.Errorf("got %v", parsed)
	}
}

// CSV has no column for a failure, so it goes to Errors, beside a row holding the key alone: an
// empty cell says the plan leaves a field out, never that the lookup failed.
func TestCSVSendsEachFailureToErrors(t *testing.T) {
	for _, c := range []struct {
		kind    Kind
		key     string
		fields  []string
		row     string
		written string
	}{
		{KindAddress, "9.9.9.9", []string{"ip", "is_vpn"}, "ip,is_vpn\n9.9.9.9,\n", "err: 9.9.9.9: "},
		{KindASN, "AS15169", []string{"asn", "name"}, "asn,name\n15169,\n", "err: AS15169: "},
		{KindDomain, "example.com", []string{"domain", "is_registered"}, "domain,is_registered\nexample.com,\n",
			"err: example.com: "},
	} {
		var out, errs strings.Builder
		w := NewWriter(&out, FormatCSV, Opts{Fields: c.fields, Errors: &errs})
		if err := w.WriteError(c.kind, c.key, errors.New("rate limit exceeded")); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if out.String() != c.row || errs.String() != c.written+"rate limit exceeded\n" {
			t.Errorf("%s: wrote %q, and %q to Errors", c.key, out.String(), errs.String())
		}
	}
}

func TestJSONLIsOnePerLine(t *testing.T) {
	got := strings.TrimSpace(render(t, FormatJSONL, Opts{}, unlimitedAnswer, paidAnswer))
	lines := strings.Split(got, "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2:\n%s", len(lines), got)
	}
	for _, line := range lines {
		var v map[string]any
		if err := json.Unmarshal([]byte(line), &v); err != nil {
			t.Errorf("line is not valid JSON: %v", err)
		}
	}
}

// YAML says what JSON says: the API's keys, nothing nested under the SDK's type
// name, a field the plan leaves out left out rather than null, and an empty
// detail object as {}. The answer arrives as the SDK's Result here, as it does
// from a lookup, because a body decoded into maps cannot show the difference.
func TestYAMLSaysWhatJSONSays(t *testing.T) {
	selections := []Opts{{}, {Fields: []string{"ip", "is_tor", "vpn.provider", "relay.provider", "hosting"}}}
	for _, body := range []string{unlimitedAnswer, paidAnswer} {
		var answer internetdata.Result
		if err := json.Unmarshal([]byte(body), &answer); err != nil {
			t.Fatal(err)
		}
		for _, opts := range selections {
			var fromJSON, fromYAML map[string]any
			asJSON := renderAnswer(t, FormatJSON, opts, &answer)
			if err := json.Unmarshal([]byte(asJSON), &fromJSON); err != nil {
				t.Fatal(err)
			}
			asYAML := renderAnswer(t, FormatYAML, opts, &answer)
			if err := yaml.Unmarshal([]byte(asYAML), &fromYAML); err != nil {
				t.Fatal(err)
			}
			wantJSON, _ := json.Marshal(fromJSON)
			gotJSON, _ := json.Marshal(fromYAML)
			if string(gotJSON) != string(wantJSON) {
				t.Errorf("-f %v: YAML differs from JSON:\n%s\nreads as %s\nwant %s",
					opts.Fields, asYAML, gotJSON, wantJSON)
			}
		}
	}
}

func renderAnswer(t *testing.T, format Format, opts Opts, answer *internetdata.Result) string {
	t.Helper()
	var out strings.Builder
	w := NewWriter(&out, format, opts)
	if err := w.Write(KindAddress, answer.IP, answer); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// --field narrows every format, not CSV alone: each keeps the fields named and
// nothing else, and the formats that print an object keep the answer's nesting.
func TestFieldSelectsInEveryFormat(t *testing.T) {
	opts := Opts{Fields: []string{"ip", "is_vpn", "vpn.provider", "hosting"}}
	cases := []struct {
		format Format
		want   string
	}{
		{FormatJSON, `{
  "146.70.116.130": {
    "hosting": {
      "confidence": "high",
      "last_seen": "2026-11-13",
      "provider": "m247",
      "provider_name": "M247"
    },
    "ip": "146.70.116.130",
    "is_vpn": true,
    "vpn": {
      "provider": "mullvad"
    }
  }
}
`},
		{FormatJSONL, `{"hosting":{"confidence":"high","last_seen":"2026-11-13","provider":"m247",` +
			`"provider_name":"M247"},"ip":"146.70.116.130","is_vpn":true,"vpn":{"provider":"mullvad"}}` + "\n"},
		{FormatYAML, `146.70.116.130:
  hosting:
    confidence: high
    last_seen: "2026-11-13"
    provider: m247
    provider_name: M247
  ip: 146.70.116.130
  is_vpn: true
  vpn:
    provider: mullvad
`},
		{FormatCSV, "ip,is_vpn,vpn.provider,hosting.provider,hosting.provider_name,hosting.confidence," +
			"hosting.last_seen\n146.70.116.130,true,mullvad,m247,M247,high,2026-11-13\n"},
		{FormatPretty, `ip                     146.70.116.130
is_vpn                 true
vpn.provider           mullvad
hosting.provider       m247
hosting.provider_name  M247
hosting.confidence     high
hosting.last_seen      2026-11-13
`},
	}
	for _, c := range cases {
		if got := render(t, c.format, opts, paidAnswer); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", c.format, got, c.want)
		}
	}
}

// --field narrows an AS's answer and a domain's by their own fields, an object
// as its fields, a list whole.
func TestFieldSelectsInAnASAndADomain(t *testing.T) {
	cases := []struct {
		kind   Kind
		key    string
		body   string
		format Format
		fields []string
		want   string
	}{
		{KindASN, "AS9009", asnPaidAnswer, FormatJSONL, []string{"name", "whois.handle"},
			`{"name":"M247 Europe SRL","whois":{"handle":"M247"}}` + "\n"},
		{KindASN, "AS9009", asnPaidAnswer, FormatPretty, []string{"asn", "registry", "whois.org"},
			"asn        9009\nregistry   ripe\nwhois.org  ORG-MES6-RIPE\n"},
		{KindASN, "AS9009", asnPaidAnswer, FormatCSV, []string{"asn", "num_prefixes6"},
			"asn,num_prefixes6\n9009,807\n"},
		{KindDomain, "example.com", domainPaidAnswer, FormatCSV, []string{"domain", "dns.ns", "disposable"},
			"domain,dns.ns,disposable.confidence,disposable.providers,disposable.first_seen,disposable.last_seen\n" +
				`example.com,"[{""host"":""ns1.example.com"",""last_seen"":""2026-11-08""}]",,,,` + "\n"},
		{KindDomain, "example.com", domainPaidAnswer, FormatPretty, []string{"is_registered", "disposable"},
			"is_registered  true\ndisposable     {}\n"},
		{KindDomain, "example.com", domainPaidAnswer, FormatJSONL, []string{"web.links.total", "redirects.total"},
			`{"redirects":{"total":2},"web":{"links":{"total":1}}}` + "\n"},
		{KindDomain, "example.com", domainPaidAnswer, FormatJSONL, []string{"web.links"},
			`{"web":{"links":{"hosts":["www.iana.org"],"total":1}}}` + "\n"},
		{KindDomain, "example.com", domainPaidAnswer, FormatCSV, []string{"cohosted_domains.total", "web.links"},
			"cohosted_domains.total,web.links.total,web.links.hosts\n3,1,\"[\"\"www.iana.org\"\"]\"\n"},
	}
	for _, c := range cases {
		got := renderOne(t, c.kind, c.key, c.format, Opts{Fields: c.fields}, c.body)
		if got != c.want {
			t.Errorf("%s -f %v as %s:\n%s\nwant\n%s", c.key, c.fields, c.format, got, c.want)
		}
	}
}

// A selected field the answer does not carry stays out rather than printing as
// null, and a detail object that arrived empty stays {} whichever of its fields
// was named, so absent and false stay apart in a selection too.
func TestFieldKeepsAbsentAndEmptyApart(t *testing.T) {
	opts := Opts{Fields: []string{"is_hosting", "resproxy.provider", "tor"}}
	if got := render(t, FormatJSONL, opts, unlimitedAnswer); got != `{"tor":{}}`+"\n" {
		t.Errorf("unlimited: got %q, want only tor, since it carries neither of the others", got)
	}
	want := `{"is_hosting":true,"resproxy":{},"tor":{}}` + "\n"
	if got := render(t, FormatJSONL, opts, paidAnswer); got != want {
		t.Errorf("paid: got %q, want %q", got, want)
	}
}

// An error is not an answer, so a selection leaves it whole: it still names
// what was looked up, in the field its answer names it by, and says what went
// wrong.
func TestFieldLeavesErrorsWhole(t *testing.T) {
	cases := []struct {
		kind   Kind
		key    string
		format Format
		want   string
	}{
		{KindAddress, "9.9.9.9", FormatJSON,
			"{\n  \"9.9.9.9\": {\n    \"error\": \"rate limit exceeded\"\n  }\n}\n"},
		{KindAddress, "9.9.9.9", FormatJSONL, `{"error":"rate limit exceeded","ip":"9.9.9.9"}` + "\n"},
		{KindAddress, "9.9.9.9", FormatYAML, "9.9.9.9:\n  error: rate limit exceeded\n"},
		{KindASN, "AS15169", FormatJSONL, `{"asn":15169,"error":"rate limit exceeded"}` + "\n"},
		{KindASN, "AS15169", FormatJSON, "{\n  \"AS15169\": {\n    \"error\": \"rate limit exceeded\"\n  }\n}\n"},
		{KindDomain, "example.com", FormatJSONL, `{"domain":"example.com","error":"rate limit exceeded"}` + "\n"},
	}
	for _, c := range cases {
		var out strings.Builder
		w := NewWriter(&out, c.format, Opts{Fields: []string{"is_vpn"}})
		if err := w.WriteError(c.kind, c.key, errors.New("rate limit exceeded")); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if out.String() != c.want {
			t.Errorf("%s as %s: got %q, want %q", c.key, c.format, out.String(), c.want)
		}
	}
}

// A CSV row in place of a failed answer names what was looked up in its kind's
// own column, an AS by its number as its answer does.
func TestCSVErrorRowNamesItsKindsField(t *testing.T) {
	for _, c := range []struct {
		kind Kind
		key  string
		want string
	}{
		{KindAddress, "9.9.9.9", "ip,is_tor\n9.9.9.9,\n"},
		{KindASN, "AS15169", "asn,name\n15169,\n"},
		{KindDomain, "example.com", "domain,has_mx\nexample.com,\n"},
	} {
		fields := map[Kind][]string{
			KindAddress: {"ip", "is_tor"}, KindASN: {"asn", "name"}, KindDomain: {"domain", "has_mx"},
		}[c.kind]
		var out strings.Builder
		w := NewWriter(&out, FormatCSV, Opts{Fields: fields})
		if err := w.WriteError(c.kind, c.key, errors.New("x")); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if out.String() != c.want {
			t.Errorf("%s: got %q, want %q", c.key, out.String(), c.want)
		}
	}
}

// Pretty output prints ONLY what was served, and says nothing about the rest.
// It used to close with a summary of the absent fields, which on the free tier
// was longer than the answer and appeared under every lookup.
func TestPrettyOmitsAbsentAndSaysNothingAboutIt(t *testing.T) {
	got := render(t, FormatPretty, Opts{}, unlimitedAnswer)
	if strings.Contains(got, "is_vpn") {
		t.Errorf("an absent field was printed:\n%s", got)
	}
	if strings.Contains(got, "not included") || strings.Contains(got, "plan") {
		t.Errorf("output should carry no note about the plan:\n%s", got)
	}
	if !strings.Contains(got, "is_tor") {
		t.Errorf("a served field is missing:\n%s", got)
	}
}

// An empty string prints as "", never as the {} that says a flag is false: the
// tor dataset carries no provider, and an unattributed VPN range has none.
func TestPrettyTellsAnEmptyStringFromAnEmptyObject(t *testing.T) {
	got := render(t, FormatPretty, Opts{}, `{"ip":"1.1.1.1","is_vpn":false,"is_tor":true,`+
		`"vpn":{},"tor":{"provider":"","provider_name":"","confidence":"high","last_seen":"2026-09-12"}}`)
	values := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(got), "\n") {
		name, value, _ := strings.Cut(line, " ")
		values[name] = strings.TrimSpace(value)
	}
	if values["tor.provider"] != `""` {
		t.Errorf("tor.provider = %q, want \"\"\n%s", values["tor.provider"], got)
	}
	if values["vpn"] != "{}" {
		t.Errorf("vpn = %q, want {}\n%s", values["vpn"], got)
	}
}

// A place prints its kind, its name and an airport's code on lines of their own,
// after the flags and the other detail objects and before the location, the
// answer's order. A point the place has none for is null, which the SDK reads as
// no point, so it prints no line.
func TestPrettyListsAPlace(t *testing.T) {
	var answer internetdata.Result
	body := `{"ip":"192.0.2.1","is_bittorrent":false,"is_place":true,"bittorrent":{},` +
		`"place":{"category":"airport","name":"Vienna International Airport","brand":"","latitude":null,` +
		`"longitude":null,"city":"Schwechat","country":"AT","iata":"VIE","confidence":"high"},` +
		`"location":{"country":"AT"}}`
	if err := json.Unmarshal([]byte(body), &answer); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	w := NewWriter(&out, FormatPretty, Opts{})
	if err := w.Write(KindAddress, answer.IP, &answer); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	var names []string
	values := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(got), "\n") {
		name, value, _ := strings.Cut(line, " ")
		values[name] = strings.TrimSpace(value)
		family, _, _ := strings.Cut(name, ".")
		if strings.HasSuffix(family, "bittorrent") || strings.HasSuffix(family, "place") ||
			name == "location.continent" {
			names = append(names, name)
		}
	}
	want := []string{
		"is_bittorrent", "is_place", "bittorrent", "place.category", "place.name", "place.brand",
		"place.city", "place.country", "place.iata", "place.confidence", "location.continent",
	}
	if !slices.Equal(names, want) {
		t.Errorf("got %v\nwant %v", names, want)
	}
	if values["place.category"] != "airport" || values["place.iata"] != "VIE" {
		t.Errorf("place.category = %q, place.iata = %q\n%s", values["place.category"], values["place.iata"], got)
	}
}

func TestPrettyShowAbsent(t *testing.T) {
	got := render(t, FormatPretty, Opts{ShowAbsent: true}, unlimitedAnswer)
	if !strings.Contains(got, "is_vpn") {
		t.Errorf("--show-absent should render it:\n%s", got)
	}
}

// The visitor's agent's verdict prints last among the objects, before hostname, and
// --show-absent lists it as '-' only for a lookup that sent an agent: a keyless or
// free answer to one is left without it, which no plan answers to a lookup without.
func TestPrettyPrintsTheAgentsVerdict(t *testing.T) {
	const spoofed = `{"ip":"146.70.116.130","is_bogon":false,"is_vpn":true,"hostname":"h.example.net",` +
		`"user_agent":{"agent":"Googlebot","kind":"bot","verdict":"spoofed"}}`
	got := render(t, FormatPretty, Opts{}, spoofed)
	want := "user_agent.agent    Googlebot\nuser_agent.kind     bot\nuser_agent.verdict  spoofed\n" +
		"hostname            h.example.net\n"
	if !strings.HasSuffix(got, want) {
		t.Errorf("got\n%s\nwant it to end\n%s", got, want)
	}
	got = render(t, FormatPretty, Opts{ShowAbsent: true}, unlimitedAnswer)
	if strings.Contains(got, "user_agent") {
		t.Errorf("--show-absent listed user_agent for a lookup that sent no agent:\n%s", got)
	}
	got = render(t, FormatPretty, Opts{ShowAbsent: true, AgentSent: true}, unlimitedAnswer)
	if !strings.Contains(got, "\nuser_agent.verdict ") || !strings.Contains(got, " -\nhostname ") {
		t.Errorf("--show-absent left out the user_agent a lookup sending an agent was not answered:\n%s", got)
	}
}

// Each web server of an address prints as rows of its own, the first as every other service does,
// in the API's order whatever order they came in, and a field this build does not know after them.
func TestPrettyPrintsEachWebServerAsRows(t *testing.T) {
	const two = `{"ip":"192.0.2.1","is_bogon":false,"is_web":true,"hostname":"h",` +
		`"ssh":{"port":22},"web":[{"zz":"new","server":"nginx","port":80,"tls_ok":false,"title":""},{"port":443}]}`
	const rows = "web.port      80\nweb.tls_ok    false\nweb.server    nginx\nweb.title     \"\"\nweb.zz        new\n" +
		"web.2.port    443\n"
	want := "ip            192.0.2.1\nis_bogon      false\nis_web        true\nssh.port      22\n" + rows + "hostname      h\n"
	got := render(t, FormatPretty, Opts{}, two)
	if squeeze(got) != squeeze(want) {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if got := render(t, FormatPretty, Opts{Fields: []string{"web"}}, two); squeeze(got) != squeeze(rows) {
		t.Errorf("-f web printed\n%s\nwant\n%s", got, rows)
	}
	if got := render(t, FormatPretty, Opts{}, `{"ip":"192.0.2.1","is_web":false,"web":[]}`); !strings.HasSuffix(got, "[]\n") {
		t.Errorf("an address with no web server printed\n%s\nwant web as []", got)
	}
	// Every other format keeps the list as one field.
	if got := render(t, FormatCSV, Opts{Fields: []string{"web"}}, two); !strings.HasPrefix(got, "web\n\"[{") {
		t.Errorf("CSV printed %q, want one web column", got)
	}
}

// What a looked-up server chose prints with its control characters spelled out: raw, a title could
// clear the screen, or add a row of its own.
func TestPrettyPrintsNoControlCharacter(t *testing.T) {
	got := render(t, FormatPretty, Opts{}, `{"ssh":{"banner":"SSH-2.0-x\u001b[2J"},`+
		`"web":[{"title":"a\nis_vpn  false\u202e","server":"caf\u00e9 \ud83c\udde6"}]}`)
	want := "ssh.banner  SSH-2.0-x\\x1b[2J\nweb.server  caf\u00e9 \U0001f1e6\nweb.title   a\\nis_vpn  false\\u202e\n"
	if got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

// CSV does so only for a terminal: a file or a pipe gets the cell as it was answered.
func TestCSVPrintsNoControlCharacterToATerminal(t *testing.T) {
	const banner = `{"ssh":{"banner":"x\u001b[2J"}}`
	for terminal, want := range map[bool]string{true: "ssh.banner\nx\\x1b[2J\n", false: "ssh.banner\nx\x1b[2J\n"} {
		if got := render(t, FormatCSV, Opts{Fields: []string{"ssh.banner"}, Terminal: terminal}, banner); got != want {
			t.Errorf("terminal %v: got %q, want %q", terminal, got, want)
		}
	}
}

// JSON escapes them wherever it is printed, and still reads as the text the server sent.
func TestJSONPrintsNoControlCharacter(t *testing.T) {
	const banner = "x\x1b\x7f\u009b2J\u202e caf\u00e9"
	body, err := json.Marshal(map[string]any{"ip": "1.1.1.1", "ssh": map[string]any{"banner": banner}})
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []Format{FormatJSON, FormatJSONL} {
		got := render(t, format, Opts{Fields: []string{"ssh.banner"}}, string(body))
		if strings.ContainsFunc(got, func(r rune) bool { return r != '\n' && hidden(r) }) {
			t.Errorf("%s printed %q", format, got)
		}
		if format == FormatJSONL {
			var read struct{ SSH struct{ Banner string } }
			if err := json.Unmarshal([]byte(got), &read); err != nil || read.SSH.Banner != banner {
				t.Errorf("read back %q (%v), want %q", read.SSH.Banner, err, banner)
			}
		}
	}
}

// squeeze is s with each run of spaces as one.
func squeeze(s string) string {
	return regexp.MustCompile(` +`).ReplaceAllString(s, " ")
}

// --show-absent prints a detail object that arrived empty as {}, as the block
// does by default, never as a '-' for each of its fields, which says the plan
// leaves them out. An object the plan does leave out still prints that way.
func TestPrettyShowAbsentPrintsAnEmptyObjectAsItself(t *testing.T) {
	rows := func(body string) map[string]string {
		out := map[string]string{}
		got := render(t, FormatPretty, Opts{ShowAbsent: true}, body)
		for _, line := range strings.Split(strings.TrimSpace(got), "\n") {
			name, value, _ := strings.Cut(line, " ")
			out[name] = strings.TrimSpace(value)
		}
		return out
	}
	paid := rows(paidAnswer)
	if _, split := paid["resproxy.provider"]; paid["resproxy"] != "{}" || split {
		t.Errorf("paid: resproxy = %q, want {} and no resproxy.provider row: %v", paid["resproxy"], paid)
	}
	free := rows(unlimitedAnswer)
	if _, whole := free["resproxy"]; free["resproxy.provider"] != "-" || whole {
		t.Errorf("unlimited: resproxy.provider = %q, want - and no resproxy row: %v",
			free["resproxy.provider"], free)
	}
}

// So does a selection naming the object or any of its fields. Its fields stay
// '-' where the plan leaves the object out.
func TestFieldPrintsAnEmptyObjectAsItself(t *testing.T) {
	cases := []struct {
		body   string
		fields []string
		want   string
	}{
		{paidAnswer, []string{"relay"}, "relay  {}\n"},
		{paidAnswer, []string{"is_relay", "relay.provider", "relay.last_seen"}, "is_relay  false\nrelay     {}\n"},
		{unlimitedAnswer, []string{"vpn"},
			"vpn.provider       -\nvpn.provider_name  -\nvpn.confidence     -\nvpn.last_seen      -\n"},
	}
	for _, c := range cases {
		if got := render(t, FormatPretty, Opts{Fields: c.fields}, c.body); got != c.want {
			t.Errorf("-f %v:\n%s\nwant\n%s", c.fields, got, c.want)
		}
	}
}

// The readable block lists each object's fields together, by default and with
// --show-absent alike, for every kind of answer.
func TestPrettyKeepsEachObjectTogether(t *testing.T) {
	for name, got := range map[string]string{
		"default":       render(t, FormatPretty, Opts{}, proxyAnswer),
		"paid":          render(t, FormatPretty, Opts{}, paidAnswer),
		"--show-absent": render(t, FormatPretty, Opts{ShowAbsent: true}, unlimitedAnswer),
		"AS":            renderOne(t, KindASN, "AS9009", FormatPretty, Opts{ShowAbsent: true}, asnUnlimitedAnswer),
		"domain":        renderOne(t, KindDomain, "example.com", FormatPretty, Opts{}, domainPaidAnswer),
	} {
		done := map[string]bool{}
		last := ""
		for _, line := range strings.Split(strings.TrimSpace(got), "\n") {
			field, _, _ := strings.Cut(line, " ")
			obj, _, _ := strings.Cut(field, ".")
			if obj == last {
				continue
			}
			if done[obj] {
				t.Errorf("%s splits %s's fields:\n%s", name, obj, got)
				break
			}
			done[last] = true
			last = obj
		}
	}
}

// --field takes every proxy field, alone or with the rest of its object, and
// CSV prints them, a list as its JSON.
func TestFieldTakesEveryProxyField(t *testing.T) {
	cases := []struct {
		fields []string
		want   string
	}{
		{[]string{"ip", "resproxy.hits_days_pct", "resproxy.providers_num"},
			"ip,resproxy.hits_days_pct,resproxy.providers_num\n217.80.249.248,19,18\n"},
		{[]string{"mobproxy"}, "mobproxy.match,mobproxy.provider,mobproxy.provider_name,mobproxy.first_seen," +
			"mobproxy.last_seen,mobproxy.hits,mobproxy.hits_days_pct,mobproxy.providers_num\n" +
			"block,p,P,2026-09-30,2026-10-11,3,2,1\n"},
		{[]string{"is_pubproxy", "pubproxy"}, "is_pubproxy,pubproxy.entry,pubproxy.exit," +
			"pubproxy.protocols,pubproxy.num_ports,pubproxy.num_proxies,pubproxy.last_seen," +
			"pubproxy.last_usable\ntrue,false,true,\"[\"\"socks5\"\"]\",0,1,2026-10-17,2026-10-17\n"},
	}
	for _, c := range cases {
		if err := ValidateFields(c.fields, KindAddress); err != nil {
			t.Errorf("-f %v: %v", c.fields, err)
			continue
		}
		if got := render(t, FormatCSV, Opts{Fields: c.fields}, proxyAnswer); got != c.want {
			t.Errorf("-f %v:\n%s\nwant\n%s", c.fields, got, c.want)
		}
	}
}

// botAnswer is the bot flag and object the API served a paid key for
// 66.249.66.1 on 2026-11-22.
const botAnswer = `{
  "ip":"66.249.66.1","is_bogon":false,"is_cdn":false,"is_bot":true,"is_anycast":false,
  "cdn":{},
  "bot":{"provider":"google","provider_name":"Google","agents":["GoogleOther","Googlebot"],
    "categories":["other","search_engine"],"verified":true,"identity":"verified","verified_by":"list",
    "confidence":"high","first_seen":"2026-11-21","last_seen":"2026-11-22"},
  "carrier":{}
}`

// The bot flag and its object print where the answer has them, after the CDN's
// and before the carrier's, each field in the API's order and a list as its JSON.
func TestPrettyPrintsTheBotAfterTheCDN(t *testing.T) {
	want := `ip                 66.249.66.1
is_bogon           false
is_cdn             false
is_bot             true
is_anycast         false
cdn                {}
bot.provider       google
bot.provider_name  Google
bot.agents         ["GoogleOther","Googlebot"]
bot.categories     ["other","search_engine"]
bot.verified       true
bot.identity       verified
bot.verified_by    list
bot.confidence     high
bot.first_seen     2026-11-21
bot.last_seen      2026-11-22
carrier            {}
`
	if got := render(t, FormatPretty, Opts{}, botAnswer); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestParseFormat(t *testing.T) {
	for in, want := range map[string]Format{
		"": FormatPretty, "pretty": FormatPretty, "JSON": FormatJSON,
		"jsonl": FormatJSONL, "ndjson": FormatJSONL, "csv": FormatCSV,
		"yaml": FormatYAML, "yml": FormatYAML,
	} {
		got, err := ParseFormat(in)
		if err != nil || got != want {
			t.Errorf("ParseFormat(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := ParseFormat("xml"); err == nil {
		t.Error("expected an unknown format to be rejected")
	}
}

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
