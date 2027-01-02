# Changelog

What each release changed for you, newest first. Each line is a commit's summary, linked to its full description and diff. 1.0.0, the first release, is described by the commits up to its tag.

Versions 1.5.0 to 1.11.1 print `server_error (HTTP 200)` for every address unless your plan includes the company and the abuse contact, which they expect in each answer. Update to 1.11.2 or later.

## 2.9.3 - 2027-01-02

### Fixes

- Restrict Windows `--key-file` implicit owner `WRITE_DAC` with read-only `OWNER RIGHTS`, reject Samba Unix SIDs, and skip handle identity checks when the file system reports them unsupported ([`1c1d3b3`](https://github.com/internetdata/cli/commit/1c1d3b3b5ff6854e66c0397db721f3f5e8c203fe))
- Narrow Samba Unix SID rejection on Windows `--key-file` to Unix Group (`S-1-22-2-*`), root and nobody so ordinary single Unix users on a NAS still reach account lookup ([`ea88086`](https://github.com/internetdata/cli/commit/ea88086200c0851f8e14538d22fcdeb00b4c7a7a))

## 2.9.2 - 2027-01-01

### Fixes

- Keep Windows `--key-file` working on Change-only shares with a single-user owner, verify remote owners on the UNC server hosting the file, and check read-back before returning a restricted key file ([`c01e8f9`](https://github.com/internetdata/cli/commit/c01e8f977529f9373239990fee44e96d06834687))
- Keep Windows `--key-file` share mode exclusive while checking ownership, reject Guest owners as shared, and include the lookup cause and a local-path hint when a share prevents restricting permissions ([`33680d3`](https://github.com/internetdata/cli/commit/33680d3b395d44d7a1099ce8ecbc52a898b3b358))

## 2.9.1 - 2026-12-31

### Fixes

- Name the Standard Webhooks spec and docs page for webhook deliveries in `delivery add`, `delivery get`, `delivery setup` and `delivery --help`, and print readable setup instructions from `delivery setup <id>` ([`0aed45f`](https://github.com/internetdata/cli/commit/0aed45ff9ddf6c0354634162058f1eb798161401))
- Support `--json` on `delivery setup`, and fail closed on Windows `--key-file` ACLs when the token's default owner cannot be read or a share assigns a shared or group owner ([`7d1c83c`](https://github.com/internetdata/cli/commit/7d1c83cf6f27c4d5b43fc039a106b696087f4fa2))
- Report pending delivery setup as not ready yet with its next step, and name `auth=password` and `INTERNETDATA_DELIVERY_SECRET` in SFTP confirmation prompts when taking the secret from the environment ([`bf49955`](https://github.com/internetdata/cli/commit/bf499556d0f38f16db4e9983b2e1c08a6932c884))
- Refuse whitespace-only flag values on account commands and `plans`, follow no symlink on Windows `--key-file` and keep elevated key files private to the account that made them, and stop claiming a rotated secret was stored in a session when saving settings fails ([`98ab535`](https://github.com/internetdata/cli/commit/98ab535dc470a0cb1a7c8a60f805a791b3c7af88))

## 2.9.0 - 2026-12-30

### Features

- Set up, test, activate, pause, trigger and follow database deliveries to S3, S3-compatible storage, GCS, Azure Blob, SFTP, FTPS and webhooks with `delivery` ([`3ec036b`](https://github.com/internetdata/cli/commit/3ec036b52ce5dd8bd1f64454d00c86c15d1a1148))
- Count and rank your organization's API requests and manage quota alerts with `usage` ([`3ec036b`](https://github.com/internetdata/cli/commit/3ec036b52ce5dd8bd1f64454d00c86c15d1a1148))
- Create narrower API keys (written to an owner-only `--key-file` when given), and rotate or revoke the key in use with `key` ([`3ec036b`](https://github.com/internetdata/cli/commit/3ec036b52ce5dd8bd1f64454d00c86c15d1a1148))
- List the plans on sale beside your current plan, with a payment link for each price, with `plans` ([`3ec036b`](https://github.com/internetdata/cli/commit/3ec036b52ce5dd8bd1f64454d00c86c15d1a1148))

### Fixes

- Take up a cut-short database download on network shares and mounts that assign a different owner to new files, such as NFS `root_squash` or vfat ([`5583c67`](https://github.com/internetdata/cli/commit/5583c67d3b56440416489206831bf25d30bc797e))
- Hide a printed API base URL that carries `%40` outside a user and password ([`5583c67`](https://github.com/internetdata/cli/commit/5583c67d3b56440416489206831bf25d30bc797e))
- Follow no redirect that would turn a write into a read or misdirect it to another host, and read a `429 TOO_SOON` body's `retry_after` as a wait rather than a spent quota ([`6a28884`](https://github.com/internetdata/cli/commit/6a288843bddd673f4f3e3086d9b9dd09b9598366))
- Escape control characters in `--json` output of database and account commands, as lookup commands already do ([`3ec036b`](https://github.com/internetdata/cli/commit/3ec036b52ce5dd8bd1f64454d00c86c15d1a1148))
- Refuse empty `--key`, `--session` and `--base-url` values and unsupported `--json` flags on account commands, and escape control sequences in confirmation prompts and printed setup commands ([`5aa01e5`](https://github.com/internetdata/cli/commit/5aa01e5e44c9195b1c20b1ac5fa8584792d0ef89))

## 2.8.1 - 2026-12-30

### Fixes

- Hide any user and password in an API base URL printed by whoami, session list, session show, or the unknown-session warning ([`80892f9`](https://github.com/internetdata/cli/commit/80892f9c726a8b5c50fa08b224753a397f074717))
- On Windows, do not stall two seconds on every lookup when config.json is read-only ([`80892f9`](https://github.com/internetdata/cli/commit/80892f9c726a8b5c50fa08b224753a397f074717))
- On Windows, keep a finished database download on a shared folder that does not support flushing ([`798803e`](https://github.com/internetdata/cli/commit/798803e69c2a96e3bf2eaf0be92793284cad5720))
- Move a finished download to a free .unchecked.<n> name when .unchecked is blocked, and warn if it must stay at .part where the next download overwrites it ([`798803e`](https://github.com/internetdata/cli/commit/798803e69c2a96e3bf2eaf0be92793284cad5720))
- Refuse an existing .part file that is a hard link, non-regular file, or owned by another account, and follow no link planted after the check on Windows ([`ce3269d`](https://github.com/internetdata/cli/commit/ce3269dd4e986dbdeef21531c9a3a75981120cca))

## 2.8.0 - 2026-12-28

### Breaking changes

- Say how a proxy address matched, in `resproxy.match` and `mobproxy.match`: `address` for the address itself, `block` for another one in the same home's or phone's IPv6 block. Each comes before its object's `provider`, and every CSV column from `resproxy.provider` on moves ([`8b16d23`](https://github.com/internetdata/cli/commit/8b16d23ed04a09ede42e6fc75e19fde581078f6c))

### Fixes

- Send your API key and a sign-in's token to no other host when the API redirects ([`8b16d23`](https://github.com/internetdata/cli/commit/8b16d23ed04a09ede42e6fc75e19fde581078f6c))
- Answer a large list looked up with a long --user-agent, which the API refused as too big a request ([`8b16d23`](https://github.com/internetdata/cli/commit/8b16d23ed04a09ede42e6fc75e19fde581078f6c))
- Refuse a --base-url with an @ after its host, which a password with an unescaped / leaves ([`8b16d23`](https://github.com/internetdata/cli/commit/8b16d23ed04a09ede42e6fc75e19fde581078f6c))
- Print a `db url` link only when it is a whole URL ([`8b16d23`](https://github.com/internetdata/cli/commit/8b16d23ed04a09ede42e6fc75e19fde581078f6c))
- Ask the API again for an answer an older version cached, since it has no `match` ([`111b265`](https://github.com/internetdata/cli/commit/111b265b98695247be0bf51bb80b24c35ba64f4c))
- Name the new field when --field asks for an old one, as `reverse_ip` for `hosted_domains` ([`b120d2d`](https://github.com/internetdata/cli/commit/b120d2d37ac77fbd907f9131df0a02fccb4fb87e))
- Leave the fields the API stopped sending out of --show-absent, and no longer say your plan leaves them out ([`3e93065`](https://github.com/internetdata/cli/commit/3e930657d3dbdcea6a13ead770a6f726621c9096))

## 2.7.1 - 2026-12-27

### Fixes

- Refuse a second download to a file while the first is running, since one could put the other's bytes in place and call them verified ([`1d3391d`](https://github.com/internetdata/cli/commit/1d3391da2d17dd141b9ea852804a93722821f604))
- Keep the file a download left unchecked when the next one fails, and write through no link in a shared folder ([`1d3391d`](https://github.com/internetdata/cli/commit/1d3391da2d17dd141b9ea852804a93722821f604))
- Keep a whole download that can't be moved into place, as over a file open on Windows, where the next run doesn't empty it ([`69f9a42`](https://github.com/internetdata/cli/commit/69f9a426014d99ecbcecd82306e4c0d3dc291922))
- Look addresses up at full speed while a database downloads, which held the answer cache until it was done ([`1d3391d`](https://github.com/internetdata/cli/commit/1d3391da2d17dd141b9ea852804a93722821f604))
- On Windows, wait for another run that has the settings open instead of failing with "Access is denied" or "used by another process" ([`1d3391d`](https://github.com/internetdata/cli/commit/1d3391da2d17dd141b9ea852804a93722821f604))
- Spell out control characters when --csv prints to a terminal, so a looked-up server's title or banner can't drive it; a file or a pipe gets each cell as it was answered ([`5c056e6`](https://github.com/internetdata/cli/commit/5c056e651e78f908ba6925a6d953e5a6fbfcb315))
- Escape the few control characters JSON output still held raw; it reads back as the same text ([`69f9a42`](https://github.com/internetdata/cli/commit/69f9a426014d99ecbcecd82306e4c0d3dc291922))
- Keep a password with a / in it out of errors when it is written into --base-url ([`1447979`](https://github.com/internetdata/cli/commit/1447979163e08165088c0141dc5db7b2e365f0f6))

## 2.7.0 - 2026-12-26

### Breaking changes

- Answer a place's region and how exact its point is: `place.coord_precision` comes after `place.longitude` and `place.region` after `place.city`, so each CSV column after `place.longitude` moves ([`43d1e04`](https://github.com/internetdata/cli/commit/43d1e040a04c184f7cef0fe4a4731acbc5819fc2))

### Features

- Print each web server an address runs as rows of its own, `web.port` and on, then `web.2.port`, in place of one long line of JSON ([`2fe97da`](https://github.com/internetdata/cli/commit/2fe97dab8d5bcd093e55fe58356e3088796a7265))
- Say on standard error when your plan does not include a field you pick with --field ([`2fe97da`](https://github.com/internetdata/cli/commit/2fe97dab8d5bcd093e55fe58356e3088796a7265))

### Fixes

- Spell out control characters in the readable block, so a looked-up server's title or banner can't drive your terminal ([`1363814`](https://github.com/internetdata/cli/commit/1363814bb3605f01f8357a23952100b375734f8e))
- Check a new key at the API it is stored for, not at another session's that holds the same key ([`924f945`](https://github.com/internetdata/cli/commit/924f945740df4838a14940137ad1378b9fbe34b0))
- Warn when --key is used with a --session that isn't stored, since the key then goes to the default API ([`924f945`](https://github.com/internetdata/cli/commit/924f945740df4838a14940137ad1378b9fbe34b0))
- Keep a download when no checksum is published for it any more ([`ae1a438`](https://github.com/internetdata/cli/commit/ae1a438c4c6077ad3615524c6cb494a176f6ac94))
- Keep a sign-in written into --base-url out of errors ([`43d1e04`](https://github.com/internetdata/cli/commit/43d1e040a04c184f7cef0fe4a4731acbc5819fc2))

## 2.6.0 - 2026-12-25

### Breaking changes

- With anything given to look up, read a pipe only at a `-`: `cat ips.txt | internetdata 1.1.1.1` now answers 1.1.1.1 alone and says nothing about the rest, and `cat ips.txt | internetdata 1.1.1.1 -` answers all of them. With nothing given, a pipe is read as before ([`f230144`](https://github.com/internetdata/cli/commit/f23014441ebaf1d69d88dc38772a9b94e92d608d))
- In a file or a pipe, read `first,last` as two addresses, not as the range between them, which `first-last` still is ([`f230144`](https://github.com/internetdata/cli/commit/f23014441ebaf1d69d88dc38772a9b94e92d608d))
- Refuse a --field that only an address has when an AS or a domain is all that is looked up ([`f230144`](https://github.com/internetdata/cli/commit/f23014441ebaf1d69d88dc38772a9b94e92d608d))

### Features

- In a file or a pipe, separate addresses at commas and semicolons, drop quotation marks, and say on standard error how much was skipped ([`f230144`](https://github.com/internetdata/cli/commit/f23014441ebaf1d69d88dc38772a9b94e92d608d))

### Fixes

- Store a sign-in with the API it was made at ([`488aad9`](https://github.com/internetdata/cli/commit/488aad9bda14acc9fb1e685377b50e5cc60e157f))
- End a sign-in on the server when another replaces it or it is removed ([`488aad9`](https://github.com/internetdata/cli/commit/488aad9bda14acc9fb1e685377b50e5cc60e157f))
- Send a sign-in's token to the API that issued it, even when signing in again with another --base-url ([`10c15ea`](https://github.com/internetdata/cli/commit/10c15ea2366aea836411ea58de6e832ef2dccac4))

## 2.5.0 - 2026-12-24

### Fixes

- Answer a free key's whole list when part of it was answered already ([`9904fad`](https://github.com/internetdata/cli/commit/9904fad68a236f30390f0971cc0440edddddba6b))
- Use the session --session names, even with INTERNETDATA_API_KEY set ([`85fe46a`](https://github.com/internetdata/cli/commit/85fe46a059e0584a98e010f1c34e063a81458c88))
- Check a database download before it replaces the file already there ([`cdc0593`](https://github.com/internetdata/cli/commit/cdc0593264c15da7f19d2824db1ed8b63469b977))
- Repair every shell's completion when completion install runs again ([`7cde2de`](https://github.com/internetdata/cli/commit/7cde2decace050d8025fa97ae963aa64f5957636))
- Take sdk-go v3.6.0 ([`ed7ef06`](https://github.com/internetdata/cli/commit/ed7ef06f6c4c7b0b50960373c744fa83c0f8c66d))
- Keep a download when its checksum can't be asked for again ([`efd5a0a`](https://github.com/internetdata/cli/commit/efd5a0a3f94cebb20b6d8951d838d8eb88515a12))
- Sign each session out at the API it signed in to ([`0279763`](https://github.com/internetdata/cli/commit/0279763708045875c3537e0dd3a47cecd6d591cc))
- Keep each key and sign-in at its own session's API ([`a3ea1de`](https://github.com/internetdata/cli/commit/a3ea1de1b104565e0dd945668269b66735a62ba4))

## 2.4.1 - 2026-12-23

### Fixes

- Keep shell completion working after a Homebrew upgrade ([`0d8aeab`](https://github.com/internetdata/cli/commit/0d8aeaba6c58689c9c69238d5aa49becbe469690))
- After a Homebrew upgrade, run completion install once more; in fish, delete `~/.config/fish/completions/internetdata.fish` first ([`013bdaa`](https://github.com/internetdata/cli/commit/013bdaa7bea6ca89468e33b78a6977c679b11b33))
- Say a Tor node, not a Tor exit ([`48569b0`](https://github.com/internetdata/cli/commit/48569b0d1b2bd4eeec0e836a4027a41f16198fdc))

## 2.4.0 - 2026-12-16

### Breaking changes

- Take sdk-go v3.5.0: an address's is_place and place ([`4f1e0d8`](https://github.com/internetdata/cli/commit/4f1e0d8e631e0549833a9afe99bc30564e7ce88e))

## 2.3.1 - 2026-12-15

### Fixes

- Say a paid plan answers more fields, not every field ([`05f3e70`](https://github.com/internetdata/cli/commit/05f3e70ce4a35a40e10299ebafd4e4c3fbc2e0ff))

## 2.3.0 - 2026-12-12

### Breaking changes

- Take sdk-go v3.4.0: a domain's ip_ranges.domains ([`de7362a`](https://github.com/internetdata/cli/commit/de7362a084bce21392021c336cdd0c321cadf274))

## 2.2.2 - 2026-12-09

### Fixes

- Build on Go 1.27.5, which fixes encoding/json, mime and net/http ([`e8ee720`](https://github.com/internetdata/cli/commit/e8ee720a33f8bb467472c4e5b1933e725fb847e7))

## 2.2.1 - 2026-12-06

### Fixes

- Take sdk-go v3.2.1: sign-in refuses an OAuth answer with a null list entry ([`5f6a74c`](https://github.com/internetdata/cli/commit/5f6a74c11d742a97c0e2ce4689b1e39eef92b4c1))

## 2.2.0 - 2026-12-05

### Breaking changes

- Take sdk-go v3.2.0: is_ispproxy and ispproxy ([`2ca7b00`](https://github.com/internetdata/cli/commit/2ca7b00dd69a166e3d7260affeadaa223032d1f0))

## 2.1.1 - 2026-12-04

### Fixes

- whoami shows a free key's usage against its quota, and that past it a lookup is refused ([`354a8a4`](https://github.com/internetdata/cli/commit/354a8a4e1aeb6abba200ccbcfe8f3be5f303572b))
- Help, README and store text: a free key answers the basics on its organization's quota ([`b513dca`](https://github.com/internetdata/cli/commit/b513dca55c87dd04322e0137aec3ef6deb1c4940))

## 2.1.0 - 2026-12-03

### Breaking changes

- Take sdk-go v3.1.0: reverse_ip, reverse_asn, reverse_ns, reverse_mx, company ([`0e3b5c9`](https://github.com/internetdata/cli/commit/0e3b5c9e3ff8310ed7251c029eb415f2e77a5908))

## 2.0.0 - 2026-11-29

### Breaking changes

- Take sdk-go v3.0.0: a capped answer prints, then fails the command ([`1708bab`](https://github.com/internetdata/cli/commit/1708babbdb907d65a02cfab1c01495ac36d777b5))
- Move the module path to /v2 ([`3f861b3`](https://github.com/internetdata/cli/commit/3f861b30c8ecc84176793d3e5099c4dc67de30f9))

## 1.11.2 - 2026-11-29

### Fixes

- Take sdk-go v2.21.0, which reads an answer without the company or abuse contact ([`00c5f7d`](https://github.com/internetdata/cli/commit/00c5f7db3d124a99c84078d8a753ed4edf89c208))
- Send no more lookups once a keyless day is spent ([`58c8f8d`](https://github.com/internetdata/cli/commit/58c8f8dde68b61b757b215ffac984b014bf4c24c))
- Help and README: a free key's full answers are each day's ([`37df58b`](https://github.com/internetdata/cli/commit/37df58bd5e2d14eb6527af9252b3ab2bfd501c44))
- whoami counts today's full lookups, and no text sells the company with no key ([`409aa4c`](https://github.com/internetdata/cli/commit/409aa4cafb83f044326ccf557c79a8c33c932553))
- README: the free plan's answer carries no AS type ([`2e0630f`](https://github.com/internetdata/cli/commit/2e0630f8df9d9f66bed11fd2c2744698eb8cfdbe))
- Take sdk-go v2.20.1 ([`bbb3e6c`](https://github.com/internetdata/cli/commit/bbb3e6c43f3bc40a8374677543249fc4b091b712))

## 1.11.1 - 2026-11-27

### Fixes

- Take sdk-go v2.19.0: a lookup without a key answers again ([`4b129a5`](https://github.com/internetdata/cli/commit/4b129a5159c9c0ca8a3479af94853afa246b2890))
- README and help: the free plan answers Tor, relay and anycast ([`38dd3ae`](https://github.com/internetdata/cli/commit/38dd3aec77ed9cd3ac97a694afee33df64d810eb))
- README: whoami's example shows the Data plan ([`712c9c5`](https://github.com/internetdata/cli/commit/712c9c5e22189505ccdc718715ce1b5cbd7d00bd))
- Take sdk-go v2.18.1 ([`7433795`](https://github.com/internetdata/cli/commit/7433795a3ccba8be3bcef73fba84c774d06f8730))

## 1.11.0 - 2026-11-25

### Breaking changes

- --user-agent checks a visitor's agent, moving CSV's plan-state flags ([`f11b646`](https://github.com/internetdata/cli/commit/f11b6464041b9865388129e3bf992ebaa895313c))

## 1.10.1 - 2026-11-25

### Fixes

- whoami: a free key's trial ends once, never resets ([`c23af8f`](https://github.com/internetdata/cli/commit/c23af8f59e6531eb2cf538fd863dbd8195754ae3))
- Help and README: a paid plan answers every field, not every paid plan ([`f2a9d6b`](https://github.com/internetdata/cli/commit/f2a9d6b72520bbe98534efd42faa935b5e3d3433))

## 1.10.0 - 2026-11-22

### Breaking changes

- Show is_bot and a paid answer's bot, moving CSV's columns after is_cdn ([`39ad576`](https://github.com/internetdata/cli/commit/39ad57609b2f0fbecad5937e014793782ca17612))

## 1.9.1 - 2026-11-22

### Fixes

- whoami names no period for the free plan's trial ([`45d2a55`](https://github.com/internetdata/cli/commit/45d2a5521e9d93aa5274ee2106e784da5f3e99b0))
- --csv prints each unanswered lookup's error to standard error ([`723f13b`](https://github.com/internetdata/cli/commit/723f13b157ec956fe354eedb52178abf9106d93f))

## 1.9.0 - 2026-11-20

### Features

- A paid domain's hosting, co-hosted domains, home page, redirects and backlinks ([`a851166`](https://github.com/internetdata/cli/commit/a851166df53fe1906d13814d3e5bb0f5e9168390))

## 1.8.4 - 2026-11-20

### Fixes

- whoami says what a paid key's lookups get past its hard limit ([`e090a05`](https://github.com/internetdata/cli/commit/e090a05338a8747d06e79ebe812d136b5804930c))

## 1.8.3 - 2026-11-20

### Fixes

- Help and README: the free trial without a count ([`a7dc155`](https://github.com/internetdata/cli/commit/a7dc15519611543876cf13b3f9442363a8459610))

## 1.8.2 - 2026-11-19

### Fixes

- Don't cache an answer reduced past the trial or the cap ([`307fada`](https://github.com/internetdata/cli/commit/307fadae751cf2b5fae15a9d4d2b7bd4fba6664d))

## 1.8.1 - 2026-11-19

### Fixes

- Drop the license hint from a database call's plain-HTTP 403 ([`1c970b0`](https://github.com/internetdata/cli/commit/1c970b049a455673ee17db5442f8cdd4c5caa0ce))

## 1.8.0 - 2026-11-17

### Features

- Take sdk-go v2.14.0: cap_reached on a paid key's answers ([`bb674fd`](https://github.com/internetdata/cli/commit/bb674fd00b6a8ed971b0a7f8227a82d9886e946e))

## 1.7.0 - 2026-11-16

### Breaking changes

- Take sdk-go v2.13.0: an AS's rank, neighbors and hosted domains ([`968f852`](https://github.com/internetdata/cli/commit/968f8528ff1823aef0e4710bb3d620ca7b63e853))

### Fixes

- whoami names the plan as the API serves it ([`fe26d59`](https://github.com/internetdata/cli/commit/fe26d5900cf6b00934e63a643a4d312ff2018fb9))

## 1.6.0 - 2026-11-15

### Breaking changes

- Take sdk-go v2.12.0, and print hosted_domains.domains beside its total ([`7894c6e`](https://github.com/internetdata/cli/commit/7894c6e01434d6d1e5769903278e88217e045d15))

## 1.5.2 - 2026-11-14

### Fixes

- login: store a key that downloads databases but cannot look up ([`8f626ea`](https://github.com/internetdata/cli/commit/8f626ead617ff592bbe5ebc5ccbb3a0cdb697339))

## 1.5.1 - 2026-11-14

### Fixes

- Drop the plan or license hint from a refused key's 403 ([`c187e0a`](https://github.com/internetdata/cli/commit/c187e0a1d06fff71af3ea88a7b58c6b74c3200aa))
- Name the site, docs, source and license on the container image ([`53efbfb`](https://github.com/internetdata/cli/commit/53efbfbf5ba14c2b368eb680ad84e97e359cb7da))

## 1.5.0 - 2026-11-13

### Breaking changes

- whoami: the plan behind the key and what it has used ([`0de94bf`](https://github.com/internetdata/cli/commit/0de94bf1d2626f87e6bfef96e8a424d21b7b924b))

### Features

- Take sdk-go v2.10.0: talk to api.internetdata.io, sign in at the apex ([`2dcc2a1`](https://github.com/internetdata/cli/commit/2dcc2a1fc46891e9cbeba00e13fbf3492f879a23))
- Look up an address, an AS or a domain, one or millions, and your own ([`14427b2`](https://github.com/internetdata/cli/commit/14427b2bb6e0d6c6762fceb04d59ec3387ced998))

## 1.4.14 - 2026-11-13

### Fixes

- Take pflag v1.1.0: a 32-bit build refuses an int flag it cannot hold ([`1868f61`](https://github.com/internetdata/cli/commit/1868f615e80162c17497b895d160bd9160d054ba))
- Name the CLI in every request's User-Agent ([`5be3151`](https://github.com/internetdata/cli/commit/5be3151d937ebea437b033c819b07092bd060823))

## 1.4.13 - 2026-11-11

### Fixes

- Build on Go 1.27.4, which fixes GO-2026-6859 in net/http ([`636cbbb`](https://github.com/internetdata/cli/commit/636cbbb41ebde64cd3f04640f36cf3f1c839744a))

## 1.4.12 - 2026-11-09

### Fixes

- Take libgo-complete v1.0.3: keep other zsh completions on uninstall ([`0b37a52`](https://github.com/internetdata/cli/commit/0b37a52ed08d6ca779e5da1a6a15ec09a21b263b))

## 1.4.11 - 2026-11-06

### Fixes

- Write `<id>` again in the database command's usage ([`8c461ad`](https://github.com/internetdata/cli/commit/8c461ad1732d4699c4024b0a5be195d9f4072f26))

## 1.4.10 - 2026-11-05

### Fixes

- Check a download against the checksum taken before it, not after ([`c2d6259`](https://github.com/internetdata/cli/commit/c2d6259c44c26c92c3bb1ff0698a9ce5ae4b478e))

## 1.4.9 - 2026-11-03

### Fixes

- Take sdk-go v2.8.5: refuse a sign-in answer holding a null ([`b5bcf41`](https://github.com/internetdata/cli/commit/b5bcf41518398082046939e0f312ea209a43d4e7))

## 1.4.8 - 2026-11-02

### Fixes

- Write ID, not `id`, in the database command's usage ([`b0774e2`](https://github.com/internetdata/cli/commit/b0774e2724510f7a1e692e45baadfe6b89d5842e))

## 1.4.7 - 2026-10-30

### Fixes

- Take sdk-go v2.8.4: read a lowercase t or z in a date-time ([`c826c3b`](https://github.com/internetdata/cli/commit/c826c3b179844c2f92bf3430417a5edc31986d15))

## 1.4.6 - 2026-10-22

### Fixes

- Take sdk-go v2.8.3: read dates only in the zones they allow ([`ca99ad7`](https://github.com/internetdata/cli/commit/ca99ad7f982f483bf4ea408cddb344a96e24a3bb))

## 1.4.5 - 2026-10-21

### Fixes

- Tell a key refused for its address from a missing license ([`6481765`](https://github.com/internetdata/cli/commit/6481765dfed2d417f5e284fb290bffc00048fa83))

## 1.4.4 - 2026-10-20

### Fixes

- Build on Go 1.27.3, which distrusts a handful of intermediates ([`1f1670c`](https://github.com/internetdata/cli/commit/1f1670c36006bf50b8e2221c1e68ddbc97f693a7))

## 1.4.3 - 2026-10-17

### Fixes

- Show a license that has not started yet by its start date, not as lapsed ([`13ae62d`](https://github.com/internetdata/cli/commit/13ae62ddcc0f50944ef05d57c181846a07740437))

## 1.4.2 - 2026-10-12

### Fixes

- Take libgo-complete v1.0.2: offer options again after a boolean flag ([`f2c7776`](https://github.com/internetdata/cli/commit/f2c77760b2cc465359e7a409feefcb233c0a5390))
- Take sdk-go v2.6.3: refuse a key holding a control character ([`9f36309`](https://github.com/internetdata/cli/commit/9f36309c09e59cf67b02931f40dae809d2039a24))

## 1.4.1 - 2026-10-11

### Fixes

- Complete --retries for database's subcommands ([`4578453`](https://github.com/internetdata/cli/commit/4578453f8b5ca9c5a9946d946b5853e1f8c6b792))

## 1.4.0 - 2026-10-10

### Breaking changes

- Refuse a config file other accounts can open, as ssh does ([`faba3ee`](https://github.com/internetdata/cli/commit/faba3ee3975cbec9c319d5aff9c2a2457e821aea))

### Fixes

- Never save over a config that could not be read ([`6087dca`](https://github.com/internetdata/cli/commit/6087dca39db7a80fcd4986a33e4b3bc4c628d68d))
- Trim a key given by --key or the environment, as login does ([`dbb0be3`](https://github.com/internetdata/cli/commit/dbb0be3728de66aff1520a2d7c4370582cf22c61))
- Fail whoami --json with no key, rather than print prose ([`7a0869f`](https://github.com/internetdata/cli/commit/7a0869f388baaf529a4101902fa92868a8046c82))
- Point CI at INTERNETDATA_API_KEY, off the command line ([`7a0a986`](https://github.com/internetdata/cli/commit/7a0a9862fde64e2ecbe93bcae45dbf630e298a73))

## 1.3.0 - 2026-10-09

### Features

- Take sdk-go v2.6.1: print the Open flag in JSON ([`ed4682d`](https://github.com/internetdata/cli/commit/ed4682d6d947c5953eb19c7a005d26170e283451))

### Fixes

- Say the Open databases download with any key, in db help and the README ([`ccc0ebb`](https://github.com/internetdata/cli/commit/ccc0ebbb3f7952c812adc5f0aa951ed8993cc6fd))

## 1.2.0 - 2026-10-07

### Breaking changes

- Print help for a bare session, as for every other command group ([`9e4d307`](https://github.com/internetdata/cli/commit/9e4d307c59b508bef8f27da29b3b9877bce2bb28))

### Features

- Mark an evaluation sample's download in the db downloads table ([`0a4eee9`](https://github.com/internetdata/cli/commit/0a4eee908b54534db6226f5b6fd63fefc112e2cc))

## 1.1.1 - 2026-10-04

### Fixes

- Refuse to prompt for a key when stdin is /dev/null ([`42fc751`](https://github.com/internetdata/cli/commit/42fc751b1925095344759b28bebb789d1ebc0ced))

## 1.1.0 - 2026-09-28

### Features

- Take sdk-go v2.4.1: bound server-set waits, print sample fields in JSON ([`72117e7`](https://github.com/internetdata/cli/commit/72117e79d48442713c227c194516b1b25b039c9c))

## 1.0.1 - 2026-09-22

### Fixes

- Delete a dead branch, close the completion drift, spell things the US way ([`e889e99`](https://github.com/internetdata/cli/commit/e889e9920ed056234ff8e7bff86cb163d61dc083))
- Record when each session was last used ([`3466ddd`](https://github.com/internetdata/cli/commit/3466dddbc9860c95dc321eaa36a938ac6e76741c))
