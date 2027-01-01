# [<img src="https://s3.internetdata.io/internetdata-public/brand/mark.svg" alt="InternetData" height="28"/>](https://internetdata.io/?utm_source=readme&utm_medium=referral&utm_campaign=cli) InternetData CLI

[![release](https://img.shields.io/github/v/release/internetdata/cli)](https://github.com/internetdata/cli/releases)
[![license](https://img.shields.io/github/license/internetdata/cli)](LICENSE)

The official command line interface for the [InternetData](https://internetdata.io/?utm_source=readme&utm_medium=referral&utm_campaign=cli) API.

Look up what every InternetData database says about an IP address - where it is, the AS and company behind it, its abuse contact, whether it is a VPN, a proxy, a Tor node, a relay, a bot, or a hosting, CDN, carrier or satellite network, and what it runs - one address at a time or a few million, look up an AS or a domain, and download the databases.

![The CLI looking up one address, then an AS, then a list of four piped in as CSV](https://raw.githubusercontent.com/internetdata/cli/main/assets/demo.gif)

## Getting Started

Start with a free key: `internetdata signup` creates an account and signs this machine in. A free key answers where an address is, the AS behind it, its hostname, and whether it is a Tor node, a relay or anycast, one address per request, on your organization's quota. Past the quota a lookup is refused, and exits 1, until the quota resets. A paid plan answers more fields, at the volume you need, and looks addresses up in batches of up to 1,000. See [pricing](https://internetdata.io/pricing?utm_source=readme&utm_medium=referral&utm_campaign=cli).

If `internetdata version` prints 1.11.1 or older, update the CLI the way you installed it. Versions 1.5.0 to 1.11.1 print `server_error (HTTP 200)` for every address unless your plan includes the company and the abuse contact, which they expect in each answer.

### macOS

```bash
brew trust internetdata/tap
brew tap internetdata/tap
brew install internetdata
```

Homebrew won't load a formula from a third-party tap until you trust it. Skip that first line and it fails with `invalid syntax in tap!`, which is misleading: the formula is fine. `brew trust` arrived in Homebrew 7, so run `brew update` first if it comes back as an unknown command.

The CLI needs macOS 13 Ventura or later.

### Debian / Ubuntu

Install from our apt repository, which keeps the CLI up to date with `apt upgrade`:

```bash
sudo install -d -m 0755 /etc/apt/keyrings
curl -fsSL https://apt.internetdata.io/public.key | sudo tee /etc/apt/keyrings/internetdata.asc > /dev/null
echo "deb [signed-by=/etc/apt/keyrings/internetdata.asc] https://apt.internetdata.io/ /" | sudo tee /etc/apt/sources.list.d/internetdata.list
sudo apt update && sudo apt install internetdata
```

The repository is signed by the key with fingerprint `590AB7732517F95B056ED35317EA110D248C1B73`, and apt refuses an index it did not sign. If you added the repository with `[trusted=yes]` before, replace that line with the one above: apt still installs from it, but warns on every update that it cannot check the signature.

Or install a single `.deb` without the repository:

```bash
curl -Ls https://github.com/internetdata/cli/releases/latest/download/deb.sh | sh
```

### Windows

```powershell
winget install InternetData.CLI
```

Or with Chocolatey:

```powershell
choco install internetdata
```

Or install for the current user, which needs no admin rights:

```powershell
iwr -useb https://github.com/internetdata/cli/releases/latest/download/windows.ps1 | iex
```

### Docker

```bash
docker run --rm -e INTERNETDATA_API_KEY ghcr.io/internetdata/cli 146.70.116.130
```

A container has no signed-in session, so pass your API key from the environment, and add `-i` to pipe a list in:

```bash
docker run --rm -i -e INTERNETDATA_API_KEY ghcr.io/internetdata/cli bulk --csv < addresses.txt > answers.csv
```

### Using `go install`

```bash
go install github.com/internetdata/cli/v2@latest
```

The binary is named after the module, so rename it to `internetdata` if you want the examples below to read the same.

### Using `curl` / `wget`

Binaries are published for 23 platform and architecture pairs on the [releases page](https://github.com/internetdata/cli/releases). Pick yours:

```bash
# Linux amd64; for Windows use ".zip" instead of ".tar.gz"
curl -LO https://github.com/internetdata/cli/releases/download/v2.9.2/internetdata_2.9.2_linux_amd64.tar.gz
tar -xzf internetdata_2.9.2_linux_amd64.tar.gz
sudo mv internetdata /usr/local/bin/
```

macOS has a one-line installer that picks the right architecture for you:

```bash
curl -Ls https://github.com/internetdata/cli/releases/latest/download/macos.sh | sh
```

Note that the binaries are not code-signed, so macOS Gatekeeper will ask before running one the first time, and Windows SmartScreen may warn.

### From source

```bash
git clone https://github.com/internetdata/cli
cd cli
./scripts/build.sh
```

The result lands in `build/`. Go 1.26 or newer.

## Quick Start

### Default help message

Invoking the CLI with nothing shows what it can do:

```console
$ internetdata
Usage: internetdata <ip | cidr | range | file | as | domain>... [<opts>]
       internetdata <cmd> [<opts>] [<args>]
...
```

### Login

Your key decides which fields an answer carries and the quota your lookups count against. `internetdata login` opens your browser, you confirm a short code, and you pick which of your API keys this machine should hold:

```console
$ internetdata login
opened your browser to finish signing in.

  https://app.internetdata.io/device

and confirm this code:  MA8A-T2WQ

waiting for you to approve...
stored key mk_9************************************Etjx in session "default", now active
```

Nothing is typed or pasted here, so the key never reaches your shell history. If no browser opens, the URL is printed and you can open it anywhere, including on your phone - which is what makes this work over SSH.

`internetdata signup` is the same thing with the sign-up page first, so a new account and a working CLI are one step.

For a CI job, set `INTERNETDATA_API_KEY` in the job's environment from your CI's secret store instead. Every command reads it, so nothing is stored on the runner, and the key never sits on a command line, where every account on the machine can read it from the process list:

```console
$ export INTERNETDATA_API_KEY=...
$ internetdata 146.70.116.130
```

`internetdata login --paste` prompts for one without opening a browser, and `internetdata logout` signs this machine out, which ends the authorization rather than only deleting the local file. Signing in again over a session, or removing it with `session rm`, ends its old sign-in too.

### My IP

```console
$ internetdata myip -f ip,location.country
ip                146.70.116.130
location.country  AT
```

This is the address our edge observed, so behind a proxy or a VPN it reports the exit you left through.

### Any IP

```console
$ internetdata 146.70.116.130
ip                        146.70.116.130
is_bogon                  false
is_tor                    false
is_relay                  false
is_anycast                false
tor                       {}
relay                     {}
location.continent        EU
location.continent_name   Europe
location.country          AT
location.country_name     Austria
location.timezone         Europe/Vienna
location.currency_code    EUR
location.currency_name    Euro
location.currency_symbol  €
location.flag_emoji       🇦🇹
location.flag_unicode     U+1F1E6 U+1F1F9
asn.asn                   9009
asn.name                  M247 Europe SRL
asn.domain                m247global.com
asn.prefix                146.70.116.0/24
asn.country               RO
asn.rpki_status           not_found
hostname                  ""
```

That is a free key's answer. A paid plan adds some or all of the company and the abuse contact, `is_vpn`, `is_hosting`, `is_cdn`, `is_bot`, the five proxy flags (residential, datacenter, mobile, ISP and public), the AS's type, whether it is a carrier or satellite network and whether it runs SSH, SMTP, a web server, a DNS resolver or BitTorrent, the place its range serves, such as an airport with its IATA code, the provider and confidence behind each flag, whose bot uses the address, what each service answered, the location down to the city, and the whois records.

Each web server an address runs prints as rows of its own: `web.port`, `web.server` and the rest for the first, `web.2.port` for the second.

Private, reserved and documentation addresses are answered locally without a request, so they cost nothing and work offline.

### An AS or a domain

```console
$ internetdata AS9009
asn          9009
name         M247 Europe SRL
country      RO
registry     ripe
allocated    2005-06-06
domain       m247global.com

$ internetdata example.com
domain         example.com
is_registered  true
has_a          true
has_aaaa       true
has_mx         true
has_ns         true
has_cname      false
```

Every plan answers an AS's registration, and whether a domain is registered and which record types it has. A paid plan adds some or all of the AS's whois record, the prefixes it announces, its rank, upstreams, peers and downstreams and the domains it hosts, and the domain's records, the network on each of its addresses, the other domains on its first, the domains sharing its name servers or its mail servers, the company behind it, its organization's IP ranges, `is_disposable`, its home page and the domains redirecting or linking to it. Each is one request, never cached or batched, and is typed as an argument: a list, piped or in a file, is read for addresses. An AS or a domain beside addresses is answered after them.

### Piping

Addresses can come from arguments, files and standard input. A pipe is read when you name nothing else, or where you put a `-`:

```console
$ cat addresses.txt | internetdata
$ internetdata 1.1.1.1 8.8.8.0/24 9.9.9.1-9.9.9.9 addresses.txt
$ cat addresses.txt | internetdata 1.1.1.1 -
```

A file or a pipe can be a spreadsheet's export: commas and semicolons separate addresses there as spaces do, and quotation marks are dropped. A range in a list needs its hyphen, since `first,last` is two addresses. Whatever isn't an address is skipped, and the last line on standard error counts it and shows the first:

```text
skipped 3 entries that are no IP address, the first: "ip_address"
```

A skipped entry doesn't change the exit code. Something you type yourself is checked, so a misspelled file name stops the command.

Anything resolving to more than one answer prints JSON keyed by what was looked up; a single answer prints the readable block. That follows the resolved **count**, so `10.0.0.1/32` is one and `10.0.0.0/30` is four.

### Field filter

```console
$ internetdata 146.70.116.130 -f location.country
location.country  AT

$ internetdata 146.70.116.130 -f location.country,asn.name
location.country  AT
asn.name          M247 Europe SRL

$ internetdata 146.70.116.130 -f location          # the whole object
```

It applies to every format. JSON, JSON Lines and YAML keep the answer's nesting, and leave out a field the answer does not carry:

```console
$ internetdata bulk 146.70.116.130 1.1.1.1 --jsonl -f ip,is_tor,asn.name
{"asn":{"name":"M247 Europe SRL"},"ip":"146.70.116.130","is_tor":false}
{"asn":{"name":"Cloudflare, Inc."},"ip":"1.1.1.1","is_tor":false}
```

If your plan doesn't include a field you pick, a line on standard error says so. The output and the exit code stay the same:

```console
$ internetdata 146.70.116.130 -f ssh,web --json
{
  "146.70.116.130": {}
}
not on your plan, so left out of the answer: ssh, web (see https://internetdata.io/pricing)
```

`web` is a list, so pick it whole. An AS's and a domain's fields are their own, as `internetdata AS9009 -f name,registry`.

### Bulk

`bulk` always prints the machine format, whatever the count, which is what a script wants:

```console
$ internetdata bulk 8.8.8.0/24 --csv > answers.csv
$ internetdata bulk addresses.txt --jsonl | jq -r 'select(.is_tor) | .ip'
```

Bulk runs stream: nothing is held in memory beyond one batch, so a `/8` is a long command rather than an impossible one, and output starts immediately. With no arguments at a terminal it reads addresses you type, one per line, ending at a blank line.

Output formats are `--pretty`, `--json`, `--jsonl`, `--csv` and `--yaml`. A CSV holds one kind of answer, so look addresses, AS numbers and domains up in separate runs for it.

### Crawler verification

`--user-agent` sends a visitor's User-Agent with every address, and on a plan that includes it each answer's `user_agent` names the agent, its kind, and whether this address bears it out: `verified`, `spoofed`, `unverifiable` or `not_bot`. So a request claiming to be Googlebot can be checked against the address it came from:

```console
$ internetdata bulk 66.249.66.1 146.70.116.130 -f ip,user_agent --csv \
    --user-agent 'Googlebot/2.1 (+http://www.google.com/bot.html)'
ip,user_agent.agent,user_agent.kind,user_agent.verdict
66.249.66.1,Googlebot,bot,verified
146.70.116.130,Googlebot,bot,spoofed
```

One agent goes with every address in a run.

### Exit status

A lookup exits 1 when anything could not be answered, and 0 when everything was. Whatever went wrong - a key the API refused, a spent quota, the API out of reach - that address, AS or domain gets its error in the output, in place of its answer, and everything else is answered as usual. A script that can live with gaps adds `|| true` and finds them in the output:

```console
$ internetdata bulk addresses.txt --jsonl > answers.jsonl || true
$ jq -r 'select(.error) | .ip' answers.jsonl
```

CSV has no column for an error, so with `--csv` a failed row holds the address, AS or domain alone, and its error goes to standard error.

Once your organization's quota is used, the API refuses lookups until the quota resets, and the command exits 1 with that error. `internetdata whoami` shows how much of the quota is used and when it resets.

### Sessions

Credentials are stored in named sessions, so one machine can hold several organizations' keys and switch between them without logging in again:

```console
$ internetdata login --session work
$ internetdata login --session acme --base-url https://api.example.com
$ internetdata session list
   NAME     KEY                      API                      LAST USED
   acme     mk_4***************mnop  https://api.example.com  never
*  default  mk_1***************abcd  default                  never
   work     mk_9***************wxyz  default                  never

$ internetdata session use work
$ internetdata --session work 146.70.116.130    # one command, without switching
```

`--base-url` points a session at another deployment of the API, and each session keeps the address it signed in to; a session without one talks to `https://api.internetdata.io`, and signs in at `https://internetdata.io`.

A key can also come from `--key` or the `INTERNETDATA_API_KEY` environment variable. `--key` always wins, then a session you name with `--session`, which must be one you have stored. Without either flag, the variable wins over your sessions. The `from` and `api` lines of `whoami` say which key is in use, and where it is sent: a key from `--key` or the variable goes to `https://api.internetdata.io`, not to the API of the session in use, unless you add `--session` or `--base-url`.

The config file is written `0600` inside a `0700` directory.

### Plan and usage

```console
$ internetdata whoami
key          mk_1************************abcd
from         session default
api          https://api.internetdata.io
org          85bb51e4-2eb6-4a31-8e4d-02ba8b98fe61

plan         <your plan>
fields       <its field tier> tier

used         412,908 of 1,000,000
             [################                        ] 41.3%
past it      a lookup is refused, and exits 1, until the quota resets
resets       2026-10-04T07:00:00Z (in 20d)
```

With overage turned on in Billing, lookups past the quota are billed as overage, and `overage cap` shows the cap you set, past which a lookup is refused; `overage` says when there is none. Also spelled `entitlement`. Usage counts from the anniversary of your subscription, or of your organization's creation on the free plan, not the calendar month and not the billing period, and it is the same number a lookup is gated on.

`internetdata plans` lists the plans on sale beside the one your organization is on, along with a payment link for each price. Opening a link takes you to the console to review the charge and pay, since the command itself never starts a charge. Any active API key can run it.

### Databases

The same data, published as files you host yourself. A download needs a key carrying the `db.download` scope; a key without it still looks addresses up. A license covers a database family, and a download names one of its versions, so the IDs below come from `db list`:

```console
$ internetdata db list
ID            NAME      LICENSE   STANDING    TERM
vpn_ip_v1     VPN IP    standard  licensed    renews 2027-01-04
bogon_ip_v1   Bogon IP  standard  licensed
cdn_ip_v1     CDN IP              unlicensed

$ internetdata db metadata vpn_ip_v1
$ internetdata db checksum vpn_ip_v1 --format mmdb
$ internetdata db download vpn_ip_v1
$ internetdata db download vpn_ip_v1 --format mmdb vpn.mmdb
$ curl -fL "$(internetdata db url vpn_ip_v1)" -o vpn_ip_v1.csv.gz
$ internetdata db downloads
```

Every organization holds a standard license to the Open databases, `bogon_ip_v1` and `tor_ip_v1` among them, which are free under [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/). `db list --json` marks each one `"open": true`.

`metadata` carries the columns, the row count, the build date and the size of each file without downloading anything. A download replaces the file already there only once it is complete and matches the published sha256, so one that breaks off or fails the check leaves you the old file. If the checksum itself can't be fetched, the command warns you and puts the file in place unchecked. If the file doesn't match and the checksum can't be asked for again, or none is published any more, it waits beside the old one with `.unchecked` added to its name (or `.unchecked.1` if something is already in the way). A second download to the same file is refused while the first is still running. `db url` hands back a time-limited link that carries no API key, for a downloader or another machine. `db downloads` lists your organization's recent download attempts, refusals included, and marks the download of an evaluation sample `(sample)` beside its database.

### Database delivery

If you would rather have each new build pushed to your storage or announced to a webhook than fetch it on a schedule, `internetdata delivery` sets the destination up and runs it for you:

```console
$ internetdata delivery add s3 bucket=acme-data region=us-east-1 prefix=ip \
    roleArn=arn:aws:iam::123456789012:role/internetdata --database ip_company_v1
$ internetdata delivery setup <id> trust_policy > trust-policy.json
$ internetdata delivery test <id>
$ internetdata delivery activate <id>
$ internetdata delivery history <id>
```

A new destination starts as a draft so nothing goes out before you are ready. `add` prints the policies or grants needed on your side (or the SSH key for SFTP), `test` writes and deletes a small check file or sends a test event, and `activate` starts delivery. Credentials for S3-compatible storage, Azure Blob, FTPS or password-based SFTP come from `--secret-file`, `INTERNETDATA_DELIVERY_SECRET` or a prompt, never from a command-line argument.

Every delivery command needs a key with **Manage database delivery**, ticked on the key under **API** > **Keys** in [the console](https://app.internetdata.io/api/keys?utm_source=readme&utm_medium=referral&utm_campaign=cli). See [Database Delivery](https://docs.internetdata.io/integrations/database-delivery?utm_source=readme&utm_medium=referral&utm_campaign=cli) for file layouts and supported targets.

### Usage and alerts

`internetdata usage` reads your organization's request history, ranks the top values across your lookups, and manages email alerts as you approach your quota:

```console
$ internetdata usage history --since 7d
$ internetdata usage top country
$ internetdata usage alerts
$ internetdata usage add-alert 90 --name "Nearly out"
```

`history` counts requests per hour up to 14 days and per day for longer windows, and `--by status` or `--by key` splits the series. `top` ranks `status`, `key`, `client_ip`, `user_agent`, `dataset`, `kind`, `country`, `asn` or `company_type`. Reading usage needs **See usage** on the key, changing an alert needs **Manage usage alerts**, and listing alerts takes either.

### Narrower API keys

When a server or a CI job only needs part of what your key can do, `internetdata key` creates a narrower key, rotates the one in use, or revokes it:

```console
$ internetdata key add --name web --scope ip.lookup --from 203.0.113.0/24 --key-file web.key
$ internetdata key rotate --key-file rotated.key
$ internetdata key revoke
```

A key made this way can hold no more scopes, IP ranges or lifetime than the key that created it. `--key-file` writes the secret to a new file readable only by your account so it does not end up in shell logs or an AI agent's transcript; without it, the secret is printed to standard output. Rotating updates any local session that holds the old key, while the old secret stops working everywhere within seconds. These commands need **Make narrower keys** on the key, and the full flow is documented in [Track usage and create keys](https://docs.internetdata.io/guides/usage-and-keys?utm_source=readme&utm_medium=referral&utm_campaign=cli).

Any `delivery`, `usage` or `key` subcommand that changes your organization asks for confirmation first. When there is no terminal, pass `--yes` to proceed; otherwise the command prints what it would change and exits without sending the request.

## Auto-Completion

Auto-completion is supported for at least the following shells:

```
bash
zsh
fish
```

It completes commands, flags, the values flags take, field names, and the session names this machine actually holds.

NOTE: it may work for other shells as well, because the implementation is in Go and is not shell-specific.

### Installation

Installing auto-completions is as simple as running one command, which covers `bash`, `zsh` and `fish`:

```bash
internetdata completion install
```

Start a new shell afterwards to pick it up.

Installed with Homebrew, and ran this on a version before 2.4.1? After you upgrade, run `internetdata completion install` once more. Older versions pointed your shell at a file that `brew upgrade` deletes, so pressing Tab prints `No such file or directory`.

If you want to customize the installation (for example when the auto-installation does not work as expected), you can request the completion line for each shell instead:

```bash
# get bash completion script
internetdata completion bash

# get zsh completion script
internetdata completion zsh

# get fish completion script
internetdata completion fish
```

`internetdata completion uninstall` removes it again.

### Shell not listed?

If your shell is not listed here, you can open an issue.

Note that as long as the `COMP_LINE` environment variable is provided to the binary itself, it will output completion results. So if your shell provides a way to pass `COMP_LINE` on auto-completion attempts to a binary, then have your shell do that with the `internetdata` binary itself.

## Data

How much you get back per lookup depends on the plan behind your key. See the [plans](https://internetdata.io/pricing?utm_source=readme&utm_medium=referral&utm_campaign=cli) for what each includes. The examples in this document use a free key.

**A field your plan does not include is missing from the answer, not `false`.** `is_vpn` absent means it is not in your plan; `is_vpn: false` means we checked and it is not a VPN. The readable output prints only what you were served; CSV writes an empty cell for absent and the literal `false` for false. `--show-absent` renders the lot.

Past your organization's quota a lookup is refused rather than answered with fewer fields, as [Exit status](#exit-status) describes.

A lookup sent with `--user-agent` gets `user_agent` on a paid plan that includes it: the agent it names, its kind and whether the address bears it out. Its three columns sit just before the last one in an address's CSV, and they're empty for a lookup sent without one.

## Caching

Address answers are cached on disk, so looking the same address up twice costs one request rather than two. An AS or a domain is never cached.

```bash
internetdata cache info
internetdata cache clear
internetdata --nocache 146.70.116.130
internetdata config list
internetdata config cache=disable cache_ttl=24h
```

Entries are partitioned by **credential**, because which fields an answer carries depends on the plan behind the key - one key's answers are never served to another's. An answer to a lookup sent with `--user-agent` is cached for that agent alone, since it carries that agent's verdict. Clearing empties every partition.

## Color Output

### Disabling color output

The CLI respects either the `--nocolor` flag or the [`NO_COLOR`](https://no-color.org/) environment variable to disable color output.

### Color on Windows

To enable color support for the Windows command prompt, run the following to enable [`Console Virtual Terminal Sequences`](https://docs.microsoft.com/en-us/windows/console/console-virtual-terminal-sequences):

```cmd
REG ADD HKCU\CONSOLE /f /v VirtualTerminalLevel /t REG_DWORD /d 1
```

You can disable this by running the following:

```cmd
REG DELETE HKCU\CONSOLE /f /v VirtualTerminalLevel
```

## Other Libraries

There are official InternetData client libraries available for many languages including PHP, Python, Go, Java, and Ruby. See our GitHub at https://github.com/internetdata for more.

## About InternetData

Geolocation, anonymity, ownership, network, service and domain data for any IP address, AS or domain, by API or as databases you download.

[<picture><source media="(prefers-color-scheme: dark)" srcset="https://s3.internetdata.io/internetdata-public/brand/logo-dark.svg"><img src="https://s3.internetdata.io/internetdata-public/brand/logo.svg" alt="InternetData" height="40"/></picture>](https://internetdata.io/?utm_source=readme&utm_medium=referral&utm_campaign=cli)

## License

This project is licensed under the [MIT License](LICENSE).
