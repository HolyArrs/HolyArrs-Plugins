# Make a HolyArrs plugin

> Written for coding assistants helping a person make a plugin. Follow it in order.
> The person usually reached this file through the prompt `Read https://holyarrs.com/ai/plugin.md and help me make a HolyArrs plugin. My idea: ...`.

HolyArrs is a self-hosted media app. A plugin is one small Go program that HolyArrs downloads from its own signed list, checks and runs in a sandbox. Plugins arrive with HolyArrs 1.3.0 and run on Linux, the Docker image included.

## 0. Ground rules for you, the assistant

- Ask the person first, and wait for a clear yes, before you: create a GitHub repo, push code or tags, open the pull request, add a `secret` setting, or declare any host or folder.
- Never put real keys, tokens or passwords in code, files, commits or chat. Ask for them as `secret` settings.
- Do not say a step worked until its command passed or the person confirmed it.
- If something fails, say which steps are done and which are left.
- Do not change the person's own tools or settings (editor, git config, shell profile, AI agent config).

- Translating the plugin is not required, but it is encouraged. Never tell the author it is a must. English is enough; we translate the listing description into every HolyArrs language. Offer to translate the plugin's own text only if they want it.

## 1. Ask before you write code

Skip anything the idea already answers:

1. What should the plugin do, in one sentence?
2. Which outside websites or services does it talk to?
3. What does the server owner fill in (settings)? Is any of it a password or key?
4. Does it keep anything between runs (files in its data folder)?
5. Where will the code live (their GitHub account and repo name)?

Then show a one-screen plan: files you will create, settings, hosts, and what it will not do. Ask "Shall I start?" and wait.

## 2. What a plugin can and can't do

Be exact with the person. Do not promise more than this.

A plugin **can**:

- Run as one pure-Go program built with `CGO_ENABLED=0`, for linux-amd64, linux-arm64 and linux-arm-v7.
- Read and write its own data folder. The path is in `HOLYARRS_PLUGIN_DATA`; `HOME` points there too.
- Read its settings from environment variables `HOLYARRS_PLUGIN_SETTING_<KEY>` (key in capitals). Toggles are `true` or `false`. Secrets arrive already decrypted. Saved values are at most 2000 characters. Saving settings restarts the plugin.
- Read TLS certificates and DNS files (`/etc/ssl/certs`, `/etc/resolv.conf`, `/etc/hosts`), and use `/dev/null` and `/dev/urandom`.
- Make network calls, but only to the hosts in `access.hosts` (see below).
- Call HolyArrs through the permissions it lists in `access.actions` (HolyArrs 1.3.0+), once the owner approves them. It gets `HOLYARRS_PLUGIN_TARGET` (HolyArrs' local address) and `HOLYARRS_PLUGIN_TOKEN` (a key that's new on every start) and sends `Authorization: Bearer $HOLYARRS_PLUGIN_TOKEN`. Every route outside its permissions answers 403.

A plugin **can't**:

- Read or write any other path. On Linux, Landlock denies everything else.
- Go past 256 processes, 512 MiB of memory and 1 CPU (when the host has cgroup v2), or 1024 open files (always).
- See other environment variables (it gets only `HOLYARRS_PLUGIN_*`, `PATH`, `TZ` and `HOME`), gain privileges, or signal anything outside itself.
- Use any HolyArrs route outside its approved permissions. **Always closed to every plugin**: installing, approving or blocking plugins; accounts, invites, two-factor and API keys; passwords and connection secrets (adding or editing download clients, sources, media servers, subtitle sites); server settings, backups, restores, imports from other apps and restarts.

**Enforced** (Linux kernel 5.9 or newer; otherwise a plugin with hosts starts only if the owner allows it without the lock):

- `access.hosts`: the only websites it can reach, up to 100 plain names or `*.example.com` wildcards. All traffic goes through a HolyArrs proxy on ports 443 and 80. Raw IP addresses, LAN addresses (unless the owner adds the host), UDP and listening sockets are refused. Go's standard `net/http` uses the proxy on its own.
- `access.folders`: extra folders, up to 100. Each is a name, or `{"name": "music", "mode": "read" | "read_write", "why": "...", "required": true}`. The owner picks the real folder and approves it; it arrives as `HOLYARRS_PLUGIN_FOLDER_<NAME>`. A plain name means read-only.
- An update that asks for more hosts or folders waits until the owner approves it.
- `access.actions`: the HolyArrs permissions it needs (HolyArrs 1.3.0+; set `min_app_version` to `1.3.0`). The full list is in [.github/scopes.json](https://github.com/HolyArrs/HolyArrs-Plugins/blob/main/.github/scopes.json). Names are `<area>[.<part>].<read|change|control|delete>`, and a parent covers its children: `library.read` includes `library.music.read`. Ask for the fewest you need. The owner sees them at install, grouped as Library, Discover, Requests, Downloads, Media files, Alerts, Media servers and Network and pages. Deleting, changing media files, `network.forward`, `sources.downloader`, `sources.botcheck` and `sources.subtitles` show a red warning. An update that asks for more waits for the owner.
- `resources` (optional, 1.4.25+): `memory_mib`, `cpus`, `processes`, `open_files` above the defaults, approved by the owner.

The plugin must stop cleanly on SIGTERM and should write its state to files in its data folder.

## 3. Files and fields

The plugin lives in the person's own **public** GitHub repo (the repo root, or a folder inside it):

```text
go.mod
main.go                # plus any other .go files
holyarrs-plugin.json   # the plugin's details, below
icon.svg or icon.png   # logo, required
README.md              # short: what it does, settings, hosts
```

`holyarrs-plugin.json` example:

```json
{
  "id": "my-plugin",
  "name": "My Plugin",
  "version": "1.0.0",
  "author": "github-login",
  "description": "One line that says what it does.",
  "long_description": "A few sentences for the plugin's own page.",
  "how_it_works": ["Install it.", "Set your API key in its settings."],
  "category": "Library",
  "licence": "MIT",
  "repo": "https://github.com/github-login/holyarrs-my-plugin",
  "support_email": "me@example.com",
  "icon_file": "icon.svg",
  "min_app_version": "1.3.0",
  "access": { "hosts": ["api.example.com"], "folders": [], "actions": [] },
  "settings": [
    { "key": "api_key", "label": "API key", "type": "secret", "help": "From your example.com account page." }
  ]
}
```

Limits (characters unless it says entries). These are the stricter publish limits. Stay inside them.

| Field | Rule |
|---|---|
| `id` | `^[a-z0-9][a-z0-9-]{0,63}$`, same as the entry file's folder name |
| version (the tag) | tag up to 16 characters from `A-Z a-z 0-9 . _ -`; the tag minus a leading `v` must be a version like `1.0.0` (a suffix like `-beta.1` is allowed); a published version is never reused |
| `version` in `holyarrs-plugin.json` | required, the tag's version (`1.0.0` for tag `1.0.0` or `v1.0.0`); developer mode refuses the file without it; publishing uses the tag |
| `name` | required, up to 40 |
| `author` | required, up to 40 |
| `description` | required, one line, up to 160 |
| `long_description` | required, up to 2000 |
| `whats_new` | optional, up to 300 |
| `how_it_works` | required, 1 to 8 steps of 160 |
| `developers` | optional, up to 5 GitHub logins |
| `category` | required, one of: Downloads, Sources, Library, Subtitles, Media servers, Alerts, Remote access |
| `licence` | **required**, for example `MIT` or `AGPL-3.0` |
| `support_email` | **required**; `support_url` optional, https only |
| `repo` | required, https link to the public repo |
| `icon_file` | `.svg` or `.png` in the same folder; a logo is required, as `icon_file` or `icon_url` |
| `icon_url` | instead of `icon_file`, direct https link to a logo, 16 to 4096 px a side, up to 2 MB; we copy it |
| `min_app_version` | required, `x.y.z`, `1.3.0` or newer for new plugins |
| `access.hosts` | up to 100 entries of 80; no empty value, `..` or `\` |
| `access.folders` | up to 100; a name (40 max, no `/`, `..`, `\` or `:`) or an object with `name`, `mode` (`read`/`read_write`), `why`, `required` |
| `access.actions` | permissions from `.github/scopes.json`; needs `min_app_version` 1.3.0 |
| `settings` | up to 100 fields |
| setting `key` | `^[a-z][a-z0-9_]{0,39}$`: starts with a letter, unique |
| setting `label` / `help` | label required, up to 48 / help up to 160 |
| setting `type` | `text`, `number`, `toggle`, `select` (1 to 12 `options` of 40), `secret` (no `default`) |

Pick `category` by what the plugin does and write it exactly as listed: chat, notifications and home automation are `Alerts`; checking, fixing or sorting files is `Library`; a player or media server is `Media servers`. Any other plain text up to 24 characters only gets a warning, but the plugin may land under Other.

No text field may contain `<` or `>`.

**Never write these**, the publish workflow sets them: `sha256`, `platforms`, `size`, `icon`. It also replaces `icon_url` with its own copy on api.holyarrs.com/addons/plugins.

## 4. The entry file

The pull request adds one file to this repo, `plugins/community/active/<id>/listing.json`. Start from [docs/template/plugin.json](https://github.com/HolyArrs/HolyArrs-Plugins/blob/main/docs/template/plugin.json) and replace every template value; the check fails on `id`, `repo` or `commit` left as in the template.

```json
{
  "id": "my-plugin",
  "name": "My Plugin",
  "description": "One line that says what it does.",
  "authors": ["github-login"],
  "repo": "https://github.com/github-login/holyarrs-my-plugin",
  "tag": "1.0.0",
  "commit": "<full 40-character commit the tag points to>",
  "icon_url": "https://raw.githubusercontent.com/github-login/holyarrs-my-plugin/<commit>/icon.svg",
  "min_app_version": "1.3.0"
}
```

Required: every field above, `icon_url` and `min_app_version` included. Optional: only `path` (the plugin folder inside the repo, when it isn't the root). Don't add `version`: the tag is the version. No other keys are allowed. The entry `name` must also stay within 40 characters. The tag is the version that gets published, like `1.0.0`. Our tags have no `v`; a leading `v` still works and is dropped. A repo that holds several plugins can tag `<id>-v1.0.0`.

## 5. Test it locally

Run these and show the person the output:

```sh
go vet ./...
go test ./...
mkdir -p /tmp/plugin-data
HOLYARRS_PLUGIN_DATA=/tmp/plugin-data go run .
```

Set any `HOLYARRS_PLUGIN_SETTING_<KEY>` it needs before `go run`. Stop it with Ctrl+C and check it exits cleanly.

Build all three CPU types:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -mod=readonly -o build/amd64/plugin .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -mod=readonly -o build/arm64/plugin .
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -mod=readonly -o build/armv7/plugin .
```

## 6. Run the check

From a clone of this repo, with the entry file in place:

```sh
pip install "jsonschema==4.23.0"
python .github/scripts/check.py plugins/community/active/<id>/listing.json --src /path/to/the/plugin/folder
```

It checks the entry file and the plugin folder. The check on the pull request does the same, at the commit in the entry file. Fix every line it prints and run it again until it says the files look right. Common messages:

| Message | Fix |
|---|---|
| `... is N characters; the most is M` | Shorten that field |
| `... has < or >; plain text only` | Remove markup |
| `licence is required` / `support_email is required` | Add the field |
| `remove 'sha256'; we fill it in when publishing` | Delete that field |
| `key must match ^[a-z][a-z0-9_]{0,39}$` | Rename the key: lowercase, starts with a letter |
| `a secret can't have a default` | Remove the `default` |
| `unknown permission` | Use a name from `.github/scopes.json` |
| `access.actions needs min_app_version 1.3.0` | Set `"min_app_version": "1.3.0"` |
| `unsafe host` / `unsafe folder` | Use a plain host name or a relative folder |
| `... is still the template value` | Replace the template value in the entry file |
| `the folder name must be <id>` | Rename the plugin's folder to match `id` |

## 7. Forbidden

- Hidden telemetry, tracking or ads.
- Downloading and running code or programs at run time.
- Compiled programs or libraries, in the repo or through a Go module. FFmpeg is allowed, and so is what the maintainer agreed to in an issue first. Both have [rules](making-plugins.md#compiled-programs).
- Writing outside the data folder, or trying to get around the sandbox.
- Network calls to hosts that are not in `access.hosts`, or without a reason the owner can see.
- Keys, tokens or passwords in the repo.
- Reusing a version number. A published version never changes; a fix is a new tag.

## 8. Submit (ask first)

1. Ask before pushing. Then push the code and a release tag, for example `1.0.0`.
2. Get the exact commit: `git rev-parse "1.0.0^{commit}"`, and put it in the entry file.
3. Show the person the entry file. **Only after they say yes**, fork https://github.com/HolyArrs/HolyArrs-Plugins and open **one** pull request there that adds only `plugins/community/active/<id>/listing.json`.
4. Explain what happens next: our check tests the entry file, and we read the code at that exact commit. We start publishing after the merge: the publish workflow checks out the repo at that commit (the tag must still point there), builds all three CPU types, keeps a source archive, signs the list and puts it on api.holyarrs.com/addons/plugins. The author uploads nothing.
5. A new version is a new pull request that changes `tag` and `commit`.

The person can also send it without you, on https://holyarrs.com/add-ons/plugins/submit/. They sign in with GitHub, pick the repository and tag, run the check and press Submit. The form writes the entry file and opens the pull request from their account. It works for new versions too.

## 9. Done report

End with this report, filled in:

```text
Plugin: <id> <version>
Made: <files created>
Tests: go vet <pass/fail>, go test <pass/fail>, local run <ok/what happened>, 3 builds <ok/fail>
Check: check.py <passed / the lines it printed>
Pull request: <link, or "not opened yet">
Left to do: <anything not done, or "nothing">
```

## 10. Every permission

The full list, HolyArrs 1.4.12. Put the names you need in `access.actions`. A parent covers its children: `library.read` includes every `library.*.read`. Permissions that reach further than they sound show a red warning at install: they are the ones marked Red warning below. Ask for the fewest you need; reviewers refuse permissions the code doesn't use.

### Library

Your movies, shows and music, with collections, tags, hidden and never-add lists, metadata and artwork.

| Permission | What it lets a plugin do | Example |
|---|---|---|
| `library.read` | Read every title in your library: movies, shows, seasons, episodes and albums, with status, files, copies, subtitles, cast, releases found and library stats, including what’s been watched. Includes every library.*.read below. | A Trakt sync reading what you have |
| `library.change` | Add movies and shows, edit them and their seasons and episodes, follow or unfollow them, move and rename their files, rescan, refresh or search for them, manage versions and leftover files, and set which subtitles you want. Includes every library.*.change below. | A list importer that adds titles |
| `library.delete` | Red warning. Delete a title, remove one version of a title, or remove a whole collection. | A cleanup tool for watched movies |
| `library.artwork.read` | Load the posters and other artwork HolyArrs has stored. | A screensaver of your posters |
| `library.artwork.set` | Red warning. Save a poster or other artwork for a title. | A custom poster plugin |
| `library.collections.read` | List collections, like a film series, and see what’s in each. | Finding the missing film in a series |
| `library.extras.read` | Find and play trailers and other extras. | A trailer reel |
| `library.hidden.read` | See the titles you’ve hidden. | A sync that skips hidden titles |
| `library.hidden.change` | Hide a title or unhide it. | Hiding titles by rating |
| `library.metadata.read` | Look up any movie, show, season or album, with reviews, related titles and anime details, and see if it’s followed. Also checks the title info service is up. | Looking a title up before adding it |
| `library.metadata.change` | Follow or unfollow any movie, show or album, even one that isn’t in your library yet. | A watchlist sync |
| `library.music.read` | Browse music: artists, albums, tracks, covers and genres. | Matching scrobbles to your albums |
| `library.music.change` | Add an artist and edit an album. | An artist importer |
| `library.never-add.read` | See your never-add list. | A list sync that respects it |
| `library.never-add.change` | Put a title on the never-add list or take it off. | Blocking a title for good |
| `library.tags.read` | Read your tags. | A report grouped by tag |
| `library.tags.change` | Create, edit and delete your own tags. | Tagging titles by where they came from |

### Discover

Explore, New & Popular, people, outside lists and the calendar.

| Permission | What it lets a plugin do | Example |
|---|---|---|
| `calendar.read` | Read the calendar of upcoming releases. | An “out this week” message |
| `discover.home.read` | Read what Home shows. | A dashboard mirroring Home |
| `discover.explore.read` | Browse Explore: trending, top 10s, new releases, genres, streaming services and music charts. | A “what’s popular” digest |
| `discover.lists.read` | See the outside lists you follow. | A list status report |
| `discover.lists.change` | Add, edit, sync and remove outside lists. | Linking a list from another site |
| `discover.people.read` | Search actors and crew, see popular people, read their pages, and preview up to 100 of a person’s movies. | A “more from this director” feature |

### Requests

Requests, request limits, and the names of people on the server.

| Permission | What it lets a plugin do | Example |
|---|---|---|
| `requests.read` | Read requests and their parts, who asked, request limits, and turned-down titles. | A daily request digest |
| `requests.change` | Make a request, cancel one, and clear turned-down titles. | A chat bot that takes requests |
| `requests.approve.change` | Red warning. Approve, turn down or remove other people’s requests. | Auto-approving trusted friends |
| `requests.limits.read` | See each person’s request limit. | A limits report |
| `requests.limits.change` | Red warning. Change a person’s request limit. | Raising limits on weekends |
| `requests.users.read` | See the names of people on your server, and nothing else about them. | Showing who asked in a chat bot |
| `requests.list-source` | Offer lists of titles that the owner can add as an Outside list (HolyArrs 1.4.3+). Held back: works only when the owner starts HolyArrs with `plugin_lists` in `HOLYARRS_FLAGS`. | A list from another tracking site |

### Downloads

Downloads, held releases, decisions, release search and pick rules. Download clients and sources are read-only and never show their passwords or keys.

| Permission | What it lets a plugin do | Example |
|---|---|---|
| `downloads.read` | Read the download queue and each download’s details, files and peers, plus matches waiting. | A queue widget |
| `downloads.change` | Import a finished download, mark one failed, pick its files or edition, run and pick matches, pause or resume everything, and clear finished downloads now. | Importing stuck downloads |
| `downloads.control` | Pause, resume, recheck or reannounce one download, or move it to the top. | Pausing during quiet hours |
| `downloads.delete` | Red warning. Remove a download. | Clearing stalled downloads |
| `downloads.held.read` | See releases HolyArrs found but is holding back, for example while it waits out a delay. | A report of what’s waiting |
| `downloads.held.change` | Drop held releases, one or all. No files are deleted. | Dropping releases you no longer want |
| `downloads.decisions.read` | See downloads that need a person to choose before HolyArrs carries on. | A reminder to decide |
| `downloads.decisions.change` | Decide on one of them. | Deciding from a chat message |
| `downloads.clients.read` | List your download clients and their categories and attempts, and read each item’s details, files and peers. Not their passwords. | A client health report |
| `downloads.clients.control` | Pause, resume, reorder or change the priority of one item inside a download client. | Moving one item to the top |
| `downloads.releases.read` | Read the result of a release check. |  |
| `downloads.releases.change` | Check a release or a release name, choose one, or turn one down. | Grabbing a release picked in chat |
| `downloads.rules.read` | Read your pick rules and the TRaSH Guides profiles. |  |
| `downloads.rules.change` | Create, edit and delete pick rules, and apply a TRaSH Guides profile to one. | Keeping rules in step with a guide |
| `downloads.search.read` | Search, and see past searches. |  |
| `downloads.search.change` | Start a search for missing titles, for better copies, or for new items in source feeds. | A nightly “search missing” run |
| `downloads.sources.read` | List your search sources and their stats. Not their passwords. | A source stats report |
| `downloads.sources.control` | Pause, resume or test one search source, or run a test search on every enabled source. | Pausing a source that keeps failing |
| `sources.releases` | Add a search source of its own, like an indexer. | A plugin for a new site |
| `sources.downloader` | Red warning. Act as a download client. | A plugin that downloads from a new service |
| `sources.botcheck` | Red warning. Open a source’s pages behind a bot check. It’s handed the page address, key included (HolyArrs 1.3.2+). | A bot check solver |
| `sources.import-check` | Red warning. Look at every finished download before it’s imported, and let it in or turn it down (HolyArrs 1.4.0+). | A check for broken files |
| `sources.import-replace` | Red warning. Hand back other files to import in place of the download’s. Needs `sources.import-check` too, and a folder with read and write access (HolyArrs 1.4.2+). | A transcoder |
| `sources.release-policy` | Advise which releases to take, where the owner’s quality rules name the plugin (HolyArrs 1.4.0+). | Preferring releases a guide rates highly |

### Media files

Library folders, the holding folder, renaming, imports, subtitles and streaming.

| Permission | What it lets a plugin do | Example |
|---|---|---|
| `files.change` | Red warning. Pick, choose or translate the subtitles for a file. | A subtitle translator |
| `files.delete` | Red warning. Permanently delete media files, including emptying the holding folder. | A cleanup plugin that empties the holding folder after 30 days |
| `files.folders.read` | See your library folders and what tidying them would change. It can’t change them. | A disk space report |
| `files.holding.read` | See deleted media files waiting in the holding folders, like a recycle bin. | A report of what’s waiting to be emptied |
| `files.holding.change` | Red warning. Put deleted media files back from the holding folders. | Restoring something deleted by mistake |
| `files.import.read` | See past imports. |  |
| `files.import.change` | Red warning. Scan a folder and import files from it by hand. | An importer for a drop folder |
| `files.rename.read` | Preview how files would be renamed. |  |
| `files.rename.change` | Red warning. Rename files. |  |
| `files.subtitles.read` | See subtitle languages and which titles are missing subtitles. |  |
| `files.subtitles.change` | Red warning. Search for subtitles, and sync, clean or turn down a subtitle. | A subtitle fixer |
| `files.subtitle-sites.read` | List your subtitle sites. Not their passwords. |  |
| `files.process` | Red warning. Write a new copy of each new video, which HolyArrs checks and then uses in place of the original. Needs a folder with read and write access that holds the library (HolyArrs 1.4.2+). Held back: works only with `process_files` in `HOLYARRS_FLAGS`. | Removing audio tracks you don’t want |
| `sources.subtitles` | Red warning. Add subtitles it makes beside your videos (HolyArrs 1.4.0+). | A speech-to-text plugin |
| `media.stream` | Play a file from a folder you approved. From a plugin page, ask HolyArrs to play it: HolyArrs shows its own player and your page controls it. Only the owner can play from plugin pages in 1.3.0. | A media player page |

### Alerts

Events, messages, reports and sending alerts.

| Permission | What it lets a plugin do | Example |
|---|---|---|
| `alerts.read` | List your alert connections. Adding or editing them stays closed. |  |
| `alerts.events.read` | Read the list of things that happened. | An activity feed |
| `alerts.events.subscribe` | Hear about things as they happen, like a new title. | A post when a movie arrives |
| `alerts.messages.read` | Read messages. |  |
| `alerts.messages.change` | Mark messages as read. |  |
| `alerts.reports.read` | Read reports. |  |
| `alerts.reports.change` | File a report, mark it fixed, or reopen it. | Reporting a file with bad audio |
| `alerts.webhooks.send` | Red warning. Send a webhook. | A home automation trigger |

### Media servers

What's playing, and starting a library scan.

| Permission | What it lets a plugin do | Example |
|---|---|---|
| `media-servers.read` | List your media servers, their libraries, and watch links. Not their passwords. | A “watch now” link |
| `media-servers.change` | Choose which libraries on a media server HolyArrs uses. |  |
| `media-servers.provider` | Act as a media server: refresh its library, list its people and share what they watched (HolyArrs 1.4.0+). | Support for another media server |

### Network and pages

Forwarding, plugin pages, Home widgets, title page sections, MCP tools, metadata sources and system info.

| Permission | What it lets a plugin do | Example |
|---|---|---|
| `pages.add` | Add a page under Plugins. | A stats page |
| `pages.home-widget` | Add a widget to Home. | A disk space widget |
| `pages.title-section` | Red warning. Add a section to title pages. | Ratings from another site |
| `assistant.tools` | Add your own tools to HolyArrs’ MCP connection. They show up in your AI client next to the built-in ones, only for people allowed to use them. | A Trakt plugin that adds “find similar on Trakt” |
| `network.forward` | Red warning. Make HolyArrs reachable from outside your home network, as Tailscale does. | A remote access plugin |
| `sources.metadata` | Red warning. Add a place HolyArrs gets title info from. | An extra anime info source |
| `system.health.read` | Read health checks, their states, and disk space. | A health widget |
| `system.health.change` | Run the health checks now. |  |
| `system.jobs.read` | See running and past jobs. | A progress bar |
| `system.languages.read` | List languages and read a language pack. |  |
| `system.languages.change` | Add or remove a language. |  |
| `system.logs.read` | Read the logs. | Sending logs to your own log store |
| `system.schedules.read` | See scheduled jobs. |  |
| `system.schedules.change` | Change when a scheduled job runs. |  |
| `system.schedules.run` | Run a scheduled job now. | A “refresh now” button |
| `system.gpu` | Red warning. Use the graphics card, and see details about the computer and what runs on it. The owner must also run HolyArrs with `HOLYARRS_PLUGIN_GPU=true` (HolyArrs 1.4.2+). | A video encoder |

### Never granted

No plugin can reach these, whatever it asks for: installing, approving, blocking or signing plugins; users, invites, sign-in, two-factor and API keys; adding, editing or testing download clients, sources, media servers and subtitle sites, and any outside-service keys; server settings, backups and restore, imports from other apps, restarts and controls; library folder setup; each person's own Explore history. A request to any of them answers 403.

## 11. Provider hooks

For the `sources.*`, `assistant.tools`, `pages.*`, `alerts.*`, `requests.users.read`, `media.stream` and `library.artwork.set` permissions, the plugin talks to these routes on `HOLYARRS_PLUGIN_TARGET` with its Bearer token. It never listens on a port.

**Work queues** (long-poll): `GET /api/v1/plugin-hooks/<hook>` waits for a job and returns `{"id", "op", "payload"}`, or `204` when none came (ask again). Answer with `POST /api/v1/plugin-hooks/<hook>` and `{"job": "<id>", "data": ...}` or `{"job": "<id>", "error": "..."}`. A plugin that polled in the last 90 seconds counts as live.

| Hook | Permission | What HolyArrs sends | What the plugin does |
|---|---|---|---|
| `downloader` | `sources.downloader` | grabs (the .torrent/.nzb file or a magnet, never the indexer link), queue and control requests | acts as a download client; the owner adds it in Settings › Downloaders, under From a plugin |
| `releases` | `sources.releases` | searches | returns results; files are fetched back through the plugin |
| `metadata` | `sources.metadata` | title lookups | returns extra title info, such as scores |
| `botcheck` | `sources.botcheck` | HolyArrs 1.3.2+: op `open`, `{"url", "proxy"}`, an Indexer's page behind a bot check (key included) | opens it in a browser (FlareSolverr, for example) within 75 seconds and answers `{"url", "status", "body", "cookies": [{"name", "value"}], "user_agent"}`; HolyArrs checks the site and keeps the cookies |
| `subtitles` | `sources.subtitles` | HolyArrs 1.3.11+: op `search`, the title, wanted `languages` and the video's `folder` and `path` in the plugin's own folders; op `make`, the chosen offer's `key` and `language` with the same `file_id`, `folder` and `path` | search answers within 30 seconds with up to 20 offers `[{"key", "language", "hearing_impaired", "forced", "format"}]`; make answers within an hour with `{"format", "body"}` (base64, up to 8 MB), saved as machine-made. The owner adds a subtitle site of kind Plugin, `plugin://<id>`. A plugin that also asks for `files.subtitles.change` (to sync subtitles, say) shows that permission's own red warning as well, so the owner sees both. Details in the app's [plugin docs](https://github.com/HolyArrs/HolyArrs/blob/main/docs/dev/plugins.md#subtitle-site-hook) |
| `tools` | `assistant.tools` | tool calls, each with a short token limited to what the tool declared and the person holds | answers the call; declare tools first with `PUT /api/v1/plugin-hooks/tools` (`[{"name", "about", "scopes", "input"}]`, every tool needs at least one scope). Tools show as `plugin.<plugin id>.<name>` and their output is marked as untrusted plugin text |
| `pages` | `pages.add` | page file requests | serves the files; declare pages with `PUT /api/v1/plugin-hooks/pages` (`[{"id", "title", "file"}]`). HolyArrs 1.4.0+: a page entry can add `"on_titles": ["movie", "show"]` (one or both) to also appear in the More menu of those titles in the library. It then opens with `title_id` and `kind` added to its address (`pick.html?theme=dark&title_id=123&kind=movie`); opened elsewhere it has neither, so handle that. Older versions answer `400` and save none of the list: send it again without `on_titles`. Pages run in a sandboxed frame with no cookies and talk to HolyArrs only by `postMessage`: send `{"id", "method", "path", "body"}` (`path` starts with `/api/v1/`) to the parent window, which replies `{"id", "status", "body"}` |
| `sections` | `pages.title-section` | a `title_id` when someone opens a title page | returns a card `{"title", "rows": [{"text", "sub", "title_id", "link"}]}`, and a row can add a `value` (see the Home widget row below); the install screen says the plugin sees which titles people open |
| `events` | `alerts.events.subscribe` | events, only for areas the plugin can read, with ids only and no IPs or sign-in data | reacts; no answer needed |

**One-shot calls:**

| Route | Permission | Body | Does |
|---|---|---|---|
| `PUT /api/v1/plugin-hooks/home-widget` | `pages.home-widget` | a card `{"title", "rows": [{"value", "text", "sub", "link"}]}` | shows a widget on Home, drawn by HolyArrs. A row with a `value` is drawn as a big figure like the Home tiles, with `text` beside it as the caption and `sub` under it. `value` is plain text on one line, 1 to 12 characters, not only spaces, so send `233` or `4.2 TB`, not a sentence. A row without `value` is drawn as before (HolyArrs 1.3.19+) |
| `POST /api/v1/plugin-hooks/artwork` | `library.artwork.set` | `{"title_id": 12, "kind": "poster", "image": "<base64 JPEG or PNG>"}` | saves artwork for a title |
| `POST /api/v1/plugin-hooks/notify` | `alerts.webhooks.send` | `{"subject", "text"}` | sends through the alerts the owner set up |
| `POST /api/v1/plugin-hooks/stream` | `media.stream` | `{"file_id": 123}`, a file in a folder granted to the plugin | returns a short-lived link that only plays in a signed-in browser on the same network path (no proxy), never from elsewhere |
| `GET /api/v1/plugin-hooks/users` | `requests.users.read` | | lists the names of people on the server, nothing else |
| `POST /api/v1/plugin-hooks/link` | `requests.users.read` | | returns a code; the person enters it under Linked plugins on their Account page |

**Playing media from a plugin page.** The page never gets a stream link. HolyArrs draws its own player; the page drives it with `postMessage` to its parent window. HolyArrs checks `media.stream`, `pages.add`, that the file is in a folder granted to the plugin and that the viewer is the owner (only the owner can play from plugin pages in 1.3.0).

Page to HolyArrs (`id` is a string or number you choose, required; a message that doesn't match is ignored):

```js
{ id, player: "play", file_id: 123 }      // a positive integer
{ id, player: "pause" }
{ id, player: "resume" }
{ id, player: "seek", time: 42.5 }        // seconds, a finite number >= 0
{ id, player: "close" }
```

HolyArrs answers each one with `{ id, status: 200 | 403, body: null }`. Only `play` can return `403` (refused); `pause`, `resume` and `seek` answer `200` even when no video is open.

HolyArrs to the page, as things happen:

```js
{ player: "event", type: "play" }
{ player: "event", type: "pause" }
{ player: "event", type: "ended" }
{ player: "event", type: "closed" }       // the person closed it, or the page sent close
{ player: "event", type: "time", time: 12.3, duration: 5400 }   // seconds; duration 0 if unknown
{ player: "event", type: "error", reason: "refused" }           // or "media"
```

**Acting for a person.** After a person links, send `X-Holyarrs-For-User: <their user id>` (from `GET /api/v1/plugin-hooks/users`) on request, request limit and follow calls. Each call needs the plugin's permission and that person's own; it follows their limits and auto-approve and is recorded as made through the plugin. Without a link those calls answer 403.

**Limits.** About 600 calls a minute per plugin (heavy routes like a full search count more) and 8 at once. Over that answers `429`. Every call shows in the plugin's activity log.
