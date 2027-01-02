# internetdata/cli/internetdata

The official CLI, a presentation layer over `github.com/internetdata/sdk-go/v3`.
Public repo: `github.com/internetdata/cli`, with gitea as a second push URL.

Structure: a flat dispatch in `main.go`, one `cmd_<name>.go` per command,
per-command completion predictors in `completions.go`, and output machinery in
`lib/`. It looks up an address, an AS or a domain (since 1.5.0), and lists,
describes and downloads the databases.

## The non-obvious parts

- **An AS (`AS15169`) or a domain (`example.com`) is a lookup too**, by the
  SDK's `LookupASN` and `LookupDomain`: one request each, never cached, never
  batched, answered after the addresses in the order typed. Only a TYPED
  argument is one: a list, piped or in a file, is read for addresses, so a log
  full of hostnames costs no domain lookups. `classify` decides: an address,
  range or CIDR, then `AS<n>`, then a file that exists (a list file reads like a
  domain), then a domain's shape (`isDomain`: LDH labels, a top label not all
  digits, so `8.8.8.888` is refused here rather than sent).
- **Each kind has its own columns**: `lib.Columns`, `ASNColumns` and
  `DomainColumns`, each append-only, as `lib.Columns` says, and the writers take
  the kind with every answer. Each placement since was chosen, never
  inferred: 1.6.0 and 1.7.0 put fields before `trial_expired` (an address's
  `hosted_domains.domains` beside its total, an AS's `rank` to
  `hosted_domains.domains` after `prefixes`); 1.8.0 appended `cap_reached`, which
  ends every kind's columns (`TestPlanStateComesLast`);
  1.9.0 (a domain's five members) and 1.10.0 (`is_bot` after `is_cdn`, `bot.*`
  after `cdn.*`) took the answer's order, moving the columns after them; 2.0.0
  dropped `trial_expired`, gone from the API, so `cap_reached` alone ends each;
  2.1.0 put each `reverse_*` member before its deprecated twin
  (`hosted_domains`, `cohosted_domains`) and a domain's `reverse_ns`,
  `reverse_mx` and `company` after it, the answer's order (Uman: "put it where
  it belongs, dont worry for now about backwards compat"), and 2.2.0 put
  `is_ispproxy` after `is_mobproxy` and `ispproxy.*` after `mobproxy.*`, the
  answer's order, where the other CLI appended them, 2.3.0 a domain's
  `ip_ranges.domains` after `ip_ranges.ipv4`, and 2.4.0 `is_place` after
  `is_bittorrent` and `place.*` after `bittorrent.*`; 2.7.0 put
  `place.coord_precision` after `place.longitude` and `place.region` after
  `place.city`, and 2.8.0 `resproxy.match` and `mobproxy.match` before each
  one's `provider`. The SDK gives `dcproxy` a `match` too, since the three share
  a type, and the API never answers it: no column, and
  `TestColumnsAreTheSDKsFields` exempts it by name. Place the next field as
  you would recommend, the answer's order first, never by these alone. 1.11.0 put an
  address's `user_agent.*` before the plan-state flags, moving them three right
  (Uman's choice over appending; the answer only to `--user-agent`, sent with
  every address of a run and keying its cache entry: `entryKey`).
  `web.links` is the first object inside an object: `--field` takes it, and
  `keep` copies a selected field at any depth. A CSV's header is its first
  answer's kind, so a CSV of two kinds is refused (`lib.ErrMixedCSV`), before any
  request when the arguments alone mix them. A `--field` is checked against the kinds the
  arguments ask for (`answerKinds`), and against an address's where there is none.
  An AS's error line names it by its number, `{"asn":15169,...}`, and its JSON
  key, and `--csv`'s `err: AS<n>: ...` on standard error, `AS<n>` however it
  was typed.
- **`web` is one field to every format but the readable block**, which gives
  each web server rows of its own (2.7.0): `web.port`, then `web.2.port`, in
  `WebFields`' order, which `TestWebFieldsAreTheSDKsFields` holds to the SDK's
  type. So `-f web.port` is refused, with an error naming `web`. No other list
  is spread: an AS's `prefixes` can hold 20,000 a family.
  The block spells control characters out (`printable`), since a title or a
  banner is whatever the looked-up server sends, and so does CSV when standard
  output is a terminal (2.7.1): a file or a pipe gets each cell as answered.
  JSON escapes them everywhere, which changes nothing it means. YAML leaves a
  bidi control raw, which its library prints.
- **A `--field` the plan leaves out is named once on standard error** (2.7.0,
  `leftOutNote`), as its `{}` or `-` reads as "nothing there". The first answer
  of each kind that tells decides, never a bogon's, a capped one or an empty
  detail object, and a cached one adds a line on `--nocache`, since its plan can
  be yesterday's. `unserved` in `schemas` is what an answer can lack on a plan
  that includes it, each beside a field of the same plan that is always there: an
  AS announcing nothing has no `prefixes`, a domain with no ranges no
  `ip_ranges.domains`, a place that moves no point. Nothing is said without `--field`: that note was longer than a free
  answer.
- **Beside an argument, standard input is read only at a `-`** (2.6.0), which
  `classify` takes as addresses. Reading both waited for good on the pipe a CI
  step or Node's `spawn` leaves open, holding the answer cache's lock, and took a
  shell loop's own list on its first turn. `listInput` sets it for both lookup
  commands, with `LooseLists`: in a list a comma separates two addresses, while
  typed as an argument it still writes a range. What a list held that was no
  address is one line on standard error (`noteSkipped`), exit status unchanged,
  since a header is normal; a typed argument that is nothing is an error.
- **A capped answer prints, then fails the command** (2.0.0, sdk-go v3): the SDK
  returns an answer with `cap_reached` true as a `CappedError` holding it, and
  `basics` takes the answer back out beside its error, so each writer prints it
  and `runLookup` (and `myip`) return `quota_exceeded` once everything is
  printed, exit 1. It is a 200, never a spent quota's 429, so `unlessSpent`
  keeps asking. Never cached (`PutBatch` skips an answer with an error). Since 2026-12-04 the API sends none:
  past any quota it refuses with that 429 instead, so this path serves only an
  older API's answer, and 2.1.1's help and README describe the refusal alone,
  each example a free key's answer, and no text shows a lookup without a
  key. sdk-go v3 reads a member the answer
  left out as nil, where 1.x's read it as `false` or `""`. Nothing here reads the
  deprecated `CapReached`: the error beside the answer says it.
- **A cache entry carries `entryFormat`, and one of another number, or of none, is
  a miss** (2.8.0): an entry holds only what the sdk-go that fetched it could
  read, so an older version's lacks a new member, which `-f` would then say the
  plan leaves out. Raise it when sdk-go gains a member of an object the answer
  already had.
- **Versions 1.5.0 to 1.11.1 fail every address lookup but a Max key's**: their
  sdk-go's spec requires `company` and `abuse` (and before v2.19.0 `asn.type` and
  the service flags), which every other answer has left out since late November,
  so it refuses the answer. `cap_reached` was never required. An AS, a domain and
  the databases still answer. The README and CHANGELOG.md say to update.
- **The AS whois record is a map in the SDK**, so its 39 columns come from the
  record the spec's paid example documents, and
  `TestASNWhoisColumnsAreTheDocumentedKeys` holds them to that answer's keys,
  where `TestColumnsAreTheSDKsFields` holds every other column to the SDK's
  types.
- **Keys are default-deny**: a key without the `db.download` scope looks
  addresses up and is refused by every database call, as a 401. So database
  errors go through `explainDatabase`, which names the scope, an address the
  allowed addresses leave out and the license (`NOT_LICENSED`,
  `LICENSE_EXPIRED`) apart, and leaves any other 403, as `KEY_OVER_HTTP`, to the
  API's code; `checkKey` validates a key at login with a lookup, never the
  listing first. Since 2026-11-13 a key
  its owner took `ip.lookup` from is refused every lookup as a 403 (not
  `whoami`: the API's source checks no scope on the account call, 2026-11-15),
  so login asks the listing after a 403 and stores a key that answers it, with a
  warning. Never on an `http:` base URL: the listing's host redirects plain HTTP
  to HTTPS and Go keeps the key across it, so a build without that guard stored
  a key the lookup refused for plain HTTP (2026-11-14). A lookup's 403 is never
  a plan, and the API's message names its reason, so `explain` adds no hint to
  one.
- **Calls go to `https://api.internetdata.io`, sign-in to the apex**, which the
  SDK's `client.Oauth` derives from the base URL (`api.` dropped, `api-<env>.`
  becoming `<env>.`); `TestSignInGoesToTheApexAndTheRestToTheAPIHost` pins
  both. The apex answers the database paths too, so a session may hold it:
  `signupURL()` maps the apex to `app.`, a three-label `E.internetdata.io` to
  `app-E.internetdata.io`, and an `api`-labeled host keeps the sibling shape.
  `cmd_signup_test.go` pins it.
- **An API address belongs to a session, not to the run** (2.5.0):
  `ResolveBaseURL` lends the active session's to that session's own key alone,
  and `sessionBaseURL` is where a session signs in, is checked and is signed
  out, whatever key this run has. Since 2.6.0 `login` stores the address it used,
  whichever of `--base-url`, `INTERNETDATA_BASE_URL`, the session's old one and
  the default that was, the default written out: left empty, a variable set later
  took the key and the token to its own server. So an empty `base_url` is an older
  version's, and takes the variable's. A sign-in that `login` replaces or
  `session rm` removes is revoked as `logout` does it, since its token is dropped
  with it; each sign-in is a grant of its own on the server, so the new one and
  the API key itself stand.
- **`completion uninstall` is safe only since 2.5.0** (libgo-complete v1.0.5):
  before, it replaced a linked startup file with a plain 0644 one. So advice for
  an older version says `completion install`, which only appends and rewrites a
  fish file it wrote.

- **A test takes its config directory from `isolateConfig`**, never
  `XDG_CONFIG_HOME` alone, which Go reads on Linux only: on a Mac the tests then
  share, and write, the developer's real settings. ci.yml's `systems` job runs
  them there.
- **`login` checks a key at the API it stores it with, said outright** (2.7.0): left
  to `ResolveBaseURL`, another session holding the same key lent its own.
- **A download arrives in `<out>.part`, locked from before its first byte until
  it is moved** (2.7.1): two runs to one file otherwise swap bytes between one's
  check and its move. After the lock, `stillAt` asks whether the name still means
  the file that was locked, since the run before may have moved it into place in
  between. Never close it before the rename, which drops the lock: on Windows
  `openShared` is what lets an open file be renamed. A whole file that can't go
  into place is kept as `<out>.unchecked`, since the next run empties the `.part`.
  The lock differs by system (`lock_*.go`), so ci.yml's `systems` job runs the
  tests on Windows too, where `whenFree` waits for another run that has the
  settings open.
- **`delivery`, `usage`, `key` and `plans` manage an organization's account**
  (2.9.0). Every mutating command goes through `confirm`: with no terminal and
  no `--yes` it says what it would do and sends nothing. The API names no
  permission in a `403 FORBIDDEN`, so each command passes `explainAccount` the
  one it takes (`plans` needs no extra scope). A config is replaced whole, so
  `delivery update` reads the present one and sends it back with what was named
  changed, and never reads `INTERNETDATA_DELIVERY_SECRET`, which a shell that
  ran `add` still holds, since a credential returns the destination to a draft.
  `delivery setup <id>` prints readable setup instructions (including Standard
  Webhooks signing guidance for webhooks), and `--json` prints the raw setup
  object (2.9.1). `key rotate` opens `--key-file` before the request with
  `createPrivate` (owner-only ACL on Windows — restricting `OWNER RIGHTS` to
  `READ_CONTROL` whenever the default owner differs or cannot be read to block
  implicit owner `WRITE_DAC`, keeping share mode `0` while verifying the
  assigned owner on the hosting UNC server and rejecting shared, Guest, or
  shared Samba Unix SIDs `S-1-22-2-*`/`root`/`nobody`, and otherwise recreating
  with an account-only DACL verified readable before writing, treating
  unsupported `GetFileInformationByHandle` queries as inconclusive — and 0600
  on Unix), and prints a secret it can't
  write there: once the
  API has answered, the old key is dead. `plans` preserves unknown `blocked_by`,
  `interval` and `tier` strings as served.
- **The snap holds the release's own linux archives, never a build of its own**
  (2.7.0): `scripts/update-snap.sh` fills `snap/snapcraft.yaml.tmpl` and packs one
  tree per architecture, since snapcraft's destructive mode builds in place. An
  upload leaves the store page's icon alone; `snapcraft upload-metadata --force`
  sets it. Its settings go in `$SNAP_USER_COMMON`, since each update copies the
  default place, API keys included, and a logout would leave the copy.
  `completion` knows the snap by `SNAP_NAME`: its home is no shell's.

## Channel state (2027-01-02, v2.9.3)

GitHub release (its notes are the version's CHANGELOG.md section), ghcr (public,
anonymous pull, `2.9.3` and `latest`) and apt were each verified serving
2.9.3, and `go install github.com/internetdata/cli/v2@latest` resolves it: the
module path moved to `/v2` with the major, as Go requires. The image carries OCI labels for the site,
docs, source and license, and its index's description annotation is what
GitHub's package page shows. apt is signed since 2026-11-10: `InRelease`,
`Release.gpg` and `public.key` (fingerprint
`590AB7732517F95B056ED35317EA110D248C1B73`), and the README installs it with
`signed-by`; a fresh bookworm installed 2.9.3 that way. Its index lists all 58
versions, 1.0.0 to 2.9.3. The tap's formula names 2.9.3 with the release's own
checksums. The tap's SECURITY.md and README are kept by hand: the release job
stages only `Formula/`. Chocolatey approved every version through 2.5.0, with
no human since 1.3.0, as a trusted package. 2.6.0 was held: six antivirus engines
flagged its 32-bit zip, and from six on a moderator decides, who asked for a
sentence in the description on why. The nuspec has it since, and a moderator
exempted 2.6.0 to 2.7.1, which publishes them as an approval does. 2.8.0 through
2.9.2 were approved with no human; 2.9.3 was pushed on 2027-01-02 and is in
moderation. The Snap Store has 2.9.3 on `stable` for amd64 and
arm64, hidden until Ubuntu has reviewed the name, so the README doesn't name it
yet. winget took
its first version, 1.4.7 as `InternetData.CLI`, on 2026-11-03 (microsoft/winget-pkgs#441588), and every later one is the release's
`winget` job, which must go green. The job copies the last merged version's
locale `Description` forward, so a change to `winget-new.sh`'s text is rewritten
on the PR's branch until one carrying it merges (1.5.0's for the lookups,
1.11.2's #492259 for the free plan's day, 2.1.1's #496850 for its quota,
2.4.1's #515119 for the Tor node). Every version through 2.9.0 (#521829)
merged but 1.8.3, 2.9.1 (#523014) and 2.9.2 (#524325, both
`Validation-Installation-Error` on clean manifests), all closed as superseded;
2.9.3 (#525705) is open. A
`URL-Validation-Error` from a GitHub 503 (1.11.1's #491015) clears with an empty commit on the PR's branch, which re-runs
validation. The job posts the CLA agree when a PR reads `Needs-CLA`, which none
since 1.4.12 has.
