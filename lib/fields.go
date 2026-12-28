// Package lib holds the CLI's output machinery: how one answer becomes a table
// row, a CSV line, a JSON object or a colored block.
package lib

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Kind is what a lookup asked about, which decides the fields its answer can
// carry and the order they are listed in.
type Kind int

const (
	// KindAddress is an IP address, from a lookup, a batch or myip.
	KindAddress Kind = iota
	// KindASN is an autonomous system.
	KindASN
	// KindDomain is a domain.
	KindDomain
)

// Columns is every field an address's answer can carry, in CSV's order: the
// address, then the flags, then each flag's detail object, then where the
// address is and who holds it, then the fields added since.
//
// Fixed and explicit rather than derived by reflection, because this order IS
// the CSV contract. A caller's column indexes must not move because the API
// grew a field, and a new field appearing silently at the end is far easier to
// absorb than one appearing in the middle. The readable block lists each one
// with its object's other fields all the same. Exceptions were chosen: 1.6.0
// put hosted_domains.domains right after hosted_domains.total, 1.10.0 put
// is_bot after is_cdn and bot after cdn, the answer's order, moving every column
// after is_cdn, and 1.11.0 put user_agent after hosted_domains, so the plan-state
// flag stays last. 2.0.0 dropped trial_expired, which the API no longer serves.
// 2.1.0 put reverse_ip before hosted_domains, its deprecated twin, the answer's
// order, moving user_agent and cap_reached two columns right, and 2.2.0 put
// is_ispproxy after is_mobproxy and ispproxy after mobproxy, the answer's order,
// moving every column after is_mobproxy; 2.4.0 put is_place after is_bittorrent
// and place after bittorrent, the answer's order, moving every column after
// is_bittorrent; 2.7.0 put place.coord_precision after place.longitude and
// place.region after place.city, the answer's order, moving every column after
// place.longitude; 2.8.0 put resproxy.match and mobproxy.match before each one's
// provider, the answer's order, moving every column from resproxy.provider.
var Columns = []string{
	"ip",
	"is_bogon",

	"is_vpn",
	"is_tor",
	"is_relay",
	"is_resproxy",
	"is_dcproxy",
	"is_mobproxy",
	"is_ispproxy",
	"is_pubproxy",
	"is_hosting",
	"is_cdn",
	"is_bot",
	"is_anycast",
	"is_carrier",
	"is_satellite",
	"is_ssh",
	"is_smtp",
	"is_web",
	"is_dns_resolver",
	"is_bittorrent",
	"is_place",

	"vpn.provider", "vpn.provider_name", "vpn.confidence", "vpn.last_seen",
	"tor.provider", "tor.provider_name", "tor.confidence", "tor.last_seen",
	"relay.provider", "relay.provider_name", "relay.confidence", "relay.last_seen",
	"resproxy.match", "resproxy.provider", "resproxy.provider_name", "resproxy.first_seen", "resproxy.last_seen",
	"resproxy.hits", "resproxy.hits_days_pct", "resproxy.providers_num",
	"dcproxy.provider", "dcproxy.provider_name", "dcproxy.first_seen", "dcproxy.last_seen",
	"dcproxy.hits", "dcproxy.hits_days_pct", "dcproxy.providers_num",
	"mobproxy.match", "mobproxy.provider", "mobproxy.provider_name", "mobproxy.first_seen", "mobproxy.last_seen",
	"mobproxy.hits", "mobproxy.hits_days_pct", "mobproxy.providers_num",
	"ispproxy.provider", "ispproxy.provider_name", "ispproxy.first_seen", "ispproxy.last_seen",
	"ispproxy.confidence",
	"pubproxy.entry", "pubproxy.exit", "pubproxy.protocols", "pubproxy.num_ports", "pubproxy.num_proxies",
	"pubproxy.last_seen", "pubproxy.last_usable",
	"hosting.provider", "hosting.provider_name", "hosting.confidence", "hosting.last_seen",
	"cdn.provider", "cdn.provider_name", "cdn.confidence", "cdn.last_seen",
	"bot.provider", "bot.provider_name", "bot.agents", "bot.categories", "bot.verified", "bot.identity",
	"bot.verified_by", "bot.confidence", "bot.first_seen", "bot.last_seen",
	"carrier.name", "carrier.mcc", "carrier.mnc", "carrier.country", "carrier.confidence",
	"satellite.provider", "satellite.provider_name", "satellite.orbit", "satellite.segment",
	"satellite.country", "satellite.asn", "satellite.confidence",
	"ssh.port", "ssh.banner", "ssh.host_key_fp", "ssh.session_ok", "ssh.first_seen", "ssh.last_seen",
	"smtp.port", "smtp.banner", "smtp.session_ok", "smtp.first_seen", "smtp.last_seen",
	"web",
	"dns_resolver.port", "dns_resolver.recursion_available", "dns_resolver.rcode",
	"dns_resolver.answer_correct", "dns_resolver.first_seen", "dns_resolver.last_seen",
	"bittorrent.verified", "bittorrent.id_matches_ip", "bittorrent.first_seen", "bittorrent.last_seen",
	"bittorrent.last_reachable", "bittorrent.days_seen", "bittorrent.num_ports",
	"bittorrent.peak_num_ports", "bittorrent.indexer", "bittorrent.clients",
	"place.category", "place.name", "place.brand", "place.latitude", "place.longitude",
	"place.coord_precision", "place.city", "place.region", "place.country", "place.iata", "place.confidence",

	"location.continent", "location.continent_name", "location.country", "location.country_name",
	"location.timezone", "location.currency_code", "location.currency_name", "location.currency_symbol",
	"location.flag_emoji", "location.flag_unicode", "location.region", "location.region_code",
	"location.city", "location.postal_code", "location.latitude", "location.longitude",
	"location.accuracy_radius", "location.geoname_id", "location.dma_code", "location.last_changed",
	"asn.asn", "asn.name", "asn.domain", "asn.type", "asn.prefix", "asn.country", "asn.rpki_status",
	"company.name", "company.domain", "company.type", "company.country",
	"hostname",
	"abuse.email", "abuse.name", "abuse.phone", "abuse.address", "abuse.country", "abuse.network",
	"abuse.validated", "abuse.unvalidated_since",
	"whois.id", "whois.name", "whois.org", "whois.country", "whois.status", "whois.source",
	"whois.domain", "whois.abuse_email", "whois.asn",
	"rwhois.id", "rwhois.name", "rwhois.country", "rwhois.source", "rwhois.domain", "rwhois.abuse_email",
	"reverse_ip.total", "reverse_ip.domains",
	"hosted_domains.total", "hosted_domains.domains",

	// Only to a lookup that sent a visitor's agent, on a paid plan or a full free answer,
	// from 1.11.0: the agent it names, its kind, and whether the address bears it out.
	"user_agent.agent", "user_agent.kind", "user_agent.verdict",

	// On every answer to a key: false since 2026-12-04, when a lookup past its
	// organization's quota became a refusal; true meant an answer with the basics.
	"cap_reached",
}

// Flags are an address's top-level booleans, which is what a summary line shows.
var Flags = []string{
	"is_vpn", "is_tor", "is_relay", "is_resproxy", "is_dcproxy", "is_mobproxy", "is_ispproxy",
	"is_pubproxy", "is_hosting", "is_cdn", "is_bot", "is_anycast", "is_carrier", "is_satellite", "is_ssh",
	"is_smtp", "is_web", "is_dns_resolver", "is_bittorrent", "is_place",
}

// Objects are an address's objects, in the order output presents them: each
// flag's detail object, and web's list of them, then the location, the AS, the
// company, the abuse contact, the registry records and the domains on the
// address, under its new name and its deprecated one, which every keyed answer
// carries whole, and the visitor's agent.
var Objects = []string{
	"vpn", "tor", "relay", "resproxy", "dcproxy", "mobproxy", "ispproxy", "pubproxy", "hosting", "cdn",
	"bot", "carrier", "satellite", "ssh", "smtp", "web", "dns_resolver", "bittorrent",
	"place", "location", "asn", "company", "abuse", "whois", "rwhois", "reverse_ip", "hosted_domains",
	"user_agent",
}

// ASNColumns is every field an AS's answer can carry, in CSV's order, under the
// same rule as Columns. The whois record is keyed as the API documents it, and
// prefixes, upstreams, peers and downstreams are each one column holding the list.
// Exceptions of the same kind were chosen: 1.7.0 put rank to hosted_domains.domains after
// prefixes, and 2.1.0 put reverse_asn before hosted_domains, its deprecated twin.
var ASNColumns = []string{
	"asn", "name", "country", "registry", "allocated", "domain",
	"type", "num_ips", "num_prefixes4", "num_prefixes6", "rpki_valid", "rpki_invalid", "rpki_not_found",
	"whois.handle", "whois.name", "whois.org", "whois.country", "whois.source", "whois.status",
	"whois.created", "whois.updated", "whois.descr", "whois.remarks", "whois.admin", "whois.tech",
	"whois.abuse", "whois.maintainer", "whois.maintainer_email", "whois.abuse_email", "whois.abuse_name",
	"whois.abuse_phone", "whois.abuse_kind", "whois.abuse_country", "whois.abuse_city",
	"whois.admin_name", "whois.admin_email", "whois.admin_phone", "whois.admin_kind",
	"whois.admin_country", "whois.admin_city", "whois.tech_name", "whois.tech_email", "whois.tech_phone",
	"whois.tech_kind", "whois.tech_country", "whois.tech_city", "whois.org_name", "whois.org_address",
	"whois.org_country", "whois.org_city", "whois.abuse_validated", "whois.abuse_unvalidated_since",
	"prefixes",
	"rank", "tier1", "num_upstreams", "upstreams", "num_peers", "peers", "num_downstreams", "downstreams",
	"reverse_asn.total", "reverse_asn.domains",
	"hosted_domains.total", "hosted_domains.domains",
	"cap_reached",
}

// DomainColumns is every field a domain's answer can carry, in CSV's order,
// under the same rule as Columns. Each record type is one column holding its
// list, as are the ranges, the hosting and each list of domains or hosts.
// Exceptions were chosen, each in the answer's order: 1.9.0 put hosting to
// backlinks.domains, moving the ranges and the disposable detail four columns
// right, and 2.1.0 put reverse_ip before cohosted_domains, its deprecated twin,
// and reverse_ns, reverse_mx and company after it, moving every column from
// ip_ranges.domain eleven right; 2.3.0 put ip_ranges.domains after
// ip_ranges.ipv4, moving ip_ranges.ranges and every column after it one right.
var DomainColumns = []string{
	"domain", "is_registered", "is_disposable", "has_a", "has_aaaa", "has_mx", "has_ns", "has_cname",
	"dns.a", "dns.aaaa", "dns.mx", "dns.ns", "dns.cname",
	"hosting",
	"reverse_ip.ip", "reverse_ip.total", "reverse_ip.domains",
	"cohosted_domains.ip", "cohosted_domains.total", "cohosted_domains.domains",
	"reverse_ns.total", "reverse_ns.domains",
	"reverse_mx.total", "reverse_mx.domains",
	"company.name", "company.domain", "company.type", "company.country",
	"ip_ranges.domain", "ip_ranges.redirects_to", "ip_ranges.total", "ip_ranges.ipv4", "ip_ranges.domains",
	"ip_ranges.ranges",
	"disposable.confidence", "disposable.providers", "disposable.first_seen", "disposable.last_seen",
	"web.url", "web.title", "web.description", "web.last_seen", "web.links.total", "web.links.hosts",
	"redirects.total", "redirects.domains",
	"backlinks.total", "backlinks.domains",
	"cap_reached",
}

// WebFields is every field of one web server in an address's web, in the order
// the readable block lists them.
var WebFields = []string{
	"port", "tls_ok", "session_ok", "status_code", "server", "location", "title",
	"cert_subject_cn", "cert_subject_o", "cert_issuer_dn", "cert_browser_trusted", "tls_version",
	"first_seen", "last_seen",
}

// schema is how one kind of answer is listed: its columns, the fields the
// readable block lists first, in order, and then its objects, each by its own
// fields. A top-level field neither names, as cap_reached, comes after them.
type schema struct {
	columns []string
	lead    []string
	objects []string
	// key is the field naming what was looked up, which an error's line carries.
	key string
	// entries is each column holding a list whose entries the readable block
	// gives rows of their own, with the fields of one entry. The other lists stay
	// JSON: an AS's prefixes alone would be tens of thousands of rows.
	entries map[string][]string
	// unserved is each field an answer can lack on a plan that includes it, as an
	// AS that announces nothing has no prefixes, with a field of the same plan
	// that every such answer has, or "" where nothing in the answer tells.
	unserved map[string]string
	// replaced is each member the API may send on no plan, with the one that holds
	// its value now, or "" for cap_reached, since a lookup past a quota is refused.
	// Its CSV column stays in place, but an answer without it says nothing of the
	// plan by itself, so --show-absent does not list it.
	replaced map[string]string
}

// successor is what replaced says of f, or of the object f is in, with f's own
// place inside it: hosted_domains.total's is reverse_ip.total.
func (s schema) successor(f string) (string, bool) {
	name, rest, nested := strings.Cut(f, ".")
	now, ok := s.replaced[name]
	if nested && now != "" {
		now += "." + rest
	}
	return now, ok
}

var schemas = map[Kind]schema{
	KindAddress: {
		columns: Columns,
		lead:    append([]string{"ip", "is_bogon"}, Flags...),
		objects: Objects,
		key:     "ip",
		entries: map[string][]string{"web": WebFields},
		unserved: map[string]string{
			// Only a lookup sending an agent has it.
			"user_agent": "",
			// Null for a place that moves, which the SDK reads as left out.
			"place.latitude": "place.coord_precision", "place.longitude": "place.coord_precision",
		},
		replaced: map[string]string{"cap_reached": "", "hosted_domains": "reverse_ip"},
	},
	KindASN: {
		columns: ASNColumns,
		lead: []string{
			"asn", "name", "country", "registry", "allocated", "domain", "type", "num_ips",
			"num_prefixes4", "num_prefixes6", "rpki_valid", "rpki_invalid", "rpki_not_found",
		},
		objects:  []string{"whois"},
		key:      "asn",
		unserved: map[string]string{"prefixes": "num_prefixes4"},
		replaced: map[string]string{"cap_reached": "", "hosted_domains": "reverse_asn"},
	},
	KindDomain: {
		columns: DomainColumns,
		lead: []string{
			"domain", "is_registered", "is_disposable", "has_a", "has_aaaa", "has_mx", "has_ns", "has_cname",
		},
		objects: []string{
			"dns", "hosting", "reverse_ip", "cohosted_domains", "reverse_ns", "reverse_mx", "company",
			"ip_ranges", "disposable", "web", "redirects", "backlinks",
		},
		key:      "domain",
		unserved: map[string]string{"ip_ranges.domains": "ip_ranges.total"},
		replaced: map[string]string{"cap_reached": "", "cohosted_domains": "reverse_ip"},
	},
}

// Cell is one field of one answer.
//
// Present is the whole point and is not the same as an empty Text. A field the
// plan does not include is ABSENT; a field it does include and that is false is
// PRESENT and false. Collapsing the two is the mistake this product's API
// design exists to prevent, and it would be a shame to reintroduce it in the
// client that prints the answer.
type Cell struct {
	Text    string
	Present bool
	// EmptyObject is a detail object that arrived as {}, which says the flag
	// above it is false. Its Text is "", as a present empty string's is.
	EmptyObject bool
	// Entries is a list of objects, one by one, whose JSON is Text.
	Entries []map[string]any
}

// Record is one answer flattened to dotted field names.
type Record map[string]Cell

// Flatten converts an answer into dotted fields.
//
// It goes through JSON rather than reflecting over the struct, so a field the
// SDK gains appears here with no change, and absence falls out of the wire
// shape exactly as the API sent it: an optional field the plan excludes is a
// missing key, not a zero value.
func Flatten(v any) (Record, error) {
	tree, err := asTree(v)
	if err != nil {
		return nil, err
	}
	rec := make(Record, len(Columns))
	walk(rec, "", tree)
	return rec, nil
}

// asTree is an answer as the API sent it: its JSON, decoded into maps. Every
// format reads the answer through it, so each one carries the API's keys and
// nesting whatever Go type the answer arrived in.
func asTree(v any) (map[string]any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var tree map[string]any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return nil, err
	}
	return tree, nil
}

// walk flattens nested objects into dotted keys.
func walk(rec Record, prefix string, tree map[string]any) {
	for k, v := range tree {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		if sub, ok := v.(map[string]any); ok {
			// An EMPTY detail object is meaningful on its own: it says the flag
			// above it is false. Recorded as a present-but-empty cell so it can
			// be told apart from a detail object the plan does not include.
			if len(sub) == 0 {
				rec[key] = Cell{Present: true, EmptyObject: true}
				continue
			}
			walk(rec, key, sub)
			continue
		}
		rec[key] = Cell{Text: scalar(v), Present: true, Entries: objects(v)}
	}
}

// objects is a list's entries where each is an object, and nil otherwise.
func objects(v any) []map[string]any {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	entries := make([]map[string]any, len(list))
	for i, item := range list {
		if entries[i], ok = item.(map[string]any); !ok {
			return nil
		}
	}
	return entries
}

// scalar renders a JSON value as the text a table or CSV shows.
func scalar(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case float64:
		// JSON has one number type; render whole numbers without a decimal
		// point so a hit count reads as 42 rather than 42.000000.
		if t == float64(int64(t)) {
			return fmt.Sprintf("%d", int64(t))
		}
		return fmt.Sprintf("%g", t)
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprintf("%v", t)
		}
		return string(b)
	}
}

// LeftOut is which selected fields an answer lacks because the plan behind it
// does not include them, and which it cannot tell: a field of a detail object
// that arrived empty, as its flag is false, on whatever plan has the object. A
// field only another kind of answer has is in neither.
func LeftOut(kind Kind, v any, fields []string) (out, unsettled []string, err error) {
	rec, err := Flatten(v)
	if err != nil {
		return nil, nil, err
	}
	for _, f := range fields {
		if ValidateFields([]string{f}, kind) != nil || rec.carries(kind, f) {
			continue
		}
		// Under its new name it is there, or that one is missing for the plan too.
		if now, ok := schemas[kind].successor(f); ok && (now == "" || rec.carries(kind, now)) {
			continue
		}
		if rec.inEmptyObject(f) {
			unsettled = append(unsettled, f)
			continue
		}
		if sign, ok := schemas[kind].sign(f); ok && (sign == "" || rec[sign].Present) {
			continue
		}
		out = append(out, f)
	}
	return out, unsettled, nil
}

// Renamed is each selected field the answer lacks under that name and has under
// the one that replaced it, keyed by the old name.
func Renamed(kind Kind, v any, fields []string) (map[string]string, error) {
	rec, err := Flatten(v)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, f := range fields {
		now, ok := schemas[kind].successor(f)
		if ok && now != "" && !rec.carries(kind, f) && rec.carries(kind, now) {
			out[f] = now
		}
	}
	return out, nil
}

// sign is what unserved says of f, or of the object f is in.
func (s schema) sign(f string) (string, bool) {
	for name, sign := range s.unserved {
		if f == name || strings.HasPrefix(f, name+".") {
			return sign, true
		}
	}
	return "", false
}

// carries reports whether the answer holds a field, or any field of an object.
func (r Record) carries(kind Kind, f string) bool {
	return r[f].Present || slices.ContainsFunc(ExpandFields(kind, []string{f}), func(col string) bool {
		return r[col].Present
	})
}

// inEmptyObject reports whether f belongs to a detail object that arrived empty.
func (r Record) inEmptyObject(f string) bool {
	for i, c := range f {
		if c == '.' && r[f[:i]].EmptyObject {
			return true
		}
	}
	return false
}

// Get reads one dotted field.
func (r Record) Get(field string) Cell { return r[field] }

// Present lists the fields this answer actually carries, in display order: for
// an address, the address, the flags, then each object.
//
// A detail object that arrived EMPTY is listed by its own name rather than by
// its fields, because that is what it is - `"vpn": {}` says the flag above it is
// false, and expanding it into four blank rows would say something else.
func (r Record) Present(kind Kind) []string {
	return r.listed(schemas[kind], false, false)
}

// All lists what Present does and, each in its place among them, the fields
// this answer does not carry, which is what --show-absent prints. An address's
// user_agent is among them only when the lookup sent an agent: without one, no
// plan answers it, and listing it would say the plan left it out. For the same
// reason a replaced member is never among them.
func (r Record) All(kind Kind, agentSent bool) []string {
	return r.listed(schemas[kind], true, agentSent)
}

// Selected lists what a --field selection names, an object as its fields,
// except that a detail object which arrived empty is listed once by its own
// name, as Present lists it.
func (r Record) Selected(kind Kind, fields []string) []string {
	out := make([]string, 0, len(fields))
	seen := make(map[string]bool)
	for _, f := range ExpandFields(kind, fields) {
		obj, _, nested := strings.Cut(f, ".")
		if !nested || !r[obj].EmptyObject {
			out = append(out, f)
			continue
		}
		if !seen[obj] {
			out = append(out, obj)
			seen[obj] = true
		}
	}
	return out
}

func (r Record) listed(s schema, absent, agentSent bool) []string {
	out := make([]string, 0, len(s.columns))
	seen := make(map[string]bool, len(s.columns))
	listable := func(k string) bool {
		if r[k].Present {
			return true
		}
		_, replaced := s.successor(k)
		return absent && !replaced && (agentSent || !strings.HasPrefix(k, "user_agent."))
	}
	emit := func(k string) {
		if listable(k) && !seen[k] {
			out = append(out, k)
			seen[k] = true
		}
	}

	for _, f := range s.lead {
		emit(f)
	}
	for _, obj := range s.objects {
		// A domain's hosting is a list in an object's place: one column.
		if r[obj].Present || slices.Contains(s.columns, obj) {
			emit(obj)
			continue
		}
		for _, col := range s.columns {
			if strings.HasPrefix(col, obj+".") {
				emit(col)
			}
		}
	}
	// A field no object holds, as cap_reached or an AS's reverse_asn, in the columns' order.
	for _, col := range s.columns {
		if obj, _, dotted := strings.Cut(col, "."); !dotted || !slices.Contains(s.objects, obj) {
			emit(col)
		}
	}
	// A field the API grew since this build must still be printed, or the CLI
	// silently hides what the customer is paying for.
	extra := make([]string, 0)
	for k, c := range r {
		if !seen[k] && c.Present {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	return append(out, extra...)
}

// ValidateFields refuses a --field selection naming something no answer of the
// kinds asked for could carry, so a typo is an error rather than a column of
// blanks.
//
// A field that is merely ABSENT from this plan is accepted: it is a real field,
// and printing it empty is the honest answer.
func ValidateFields(fields []string, kinds ...Kind) error {
	known := make(map[string]bool)
	for _, kind := range kinds {
		for _, col := range schemas[kind].columns {
			known[col] = true
			// An object's name selects the whole object, one inside another too.
			for i, c := range col {
				if c == '.' {
					known[col[:i]] = true
				}
			}
		}
	}
	var bad []string
	var hint string
	for _, f := range fields {
		if known[f] {
			continue
		}
		bad = append(bad, f)
		// web.port is a row of the readable block, and web the field it is in.
		if list, _, nested := strings.Cut(f, "."); nested && known[list] && hint == "" {
			for _, kind := range kinds {
				if _, ok := schemas[kind].entries[list]; ok {
					hint = fmt.Sprintf("; %[1]s is a list, selected whole as %[1]s", list)
				}
			}
		}
	}
	if len(bad) == 0 {
		return nil
	}
	return fmt.Errorf("unknown field(s): %s%s", strings.Join(bad, ", "), hint)
}

// ExpandFields turns a selection into concrete columns, so naming an object
// selects every field inside it.
func ExpandFields(kind Kind, fields []string) []string {
	columns := schemas[kind].columns
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if slices.Contains(columns, f) {
			out = append(out, f)
			continue
		}
		matched := false
		for _, col := range columns {
			if strings.HasPrefix(col, f+".") {
				out = append(out, col)
				matched = true
			}
		}
		if !matched {
			out = append(out, f)
		}
	}
	return out
}

// selectFields keeps what a --field selection names, nested as in the full
// answer: `is_vpn` keeps that flag, `vpn` the whole detail object as it was
// served, and `vpn.provider` that object holding its provider alone.
//
// A field the answer does not carry stays out rather than appearing as null,
// and a detail object that arrived empty stays `{}` whichever of its fields
// was named, because that is the answer saying its flag is false.
func selectFields(tree map[string]any, fields []string) map[string]any {
	out := make(map[string]any, len(fields))
	for _, f := range fields {
		keep(out, tree, f)
	}
	return out
}

// keep copies one dotted field of tree into out, nested as it is in tree.
func keep(out, tree map[string]any, field string) {
	name, sub, nested := strings.Cut(field, ".")
	v, ok := tree[name]
	if !ok {
		return
	}
	if !nested {
		out[name] = v
		return
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return
	}
	kept, ok := out[name].(map[string]any)
	if !ok {
		kept = map[string]any{}
		out[name] = kept
	}
	keep(kept, obj, sub)
}
