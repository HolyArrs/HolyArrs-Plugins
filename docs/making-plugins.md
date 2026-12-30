# Making a plugin

Plugins arrive with HolyArrs 1.3.0. A HolyArrs plugin is one small Go program (pure Go, no cgo) in your own public GitHub repo. We build it from your source, sign it and host it. HolyArrs will download it, check its fingerprint and run it in a sandbox on Linux (the Docker image included) on amd64, arm64 and armv7.

- How the pieces fit, and what a plugin can and can't do: [how plugins work](how-plugins-work.md).
- Working with a coding assistant? Give it [for-ai-assistants.md](for-ai-assistants.md).

## The steps

1. Write the program and its `holyarrs-plugin.json`.
2. Test it on your machine.
3. Tag a release.
4. Add your entry file to this repo.
5. Run our check.
6. Open a pull request.

After step 3 you can use [the form on holyarrs.com](https://holyarrs.com/add-ons/plugins/submit/) instead. Sign in with GitHub, pick your repository and tag, and run the check. When you press Submit, it writes the entry file and opens the pull request from your account, so steps 4 to 6 are done.

## 1. Write it

Your plugin folder sits at the root of your repo or in a subfolder. It holds:

```
go.mod
main.go               (and any other .go files)
holyarrs-plugin.json
icon.svg              (your logo, .svg or .png, required)
LICENSE               (at the repo root is fine)
```

No links (symlinks) anywhere in the repo, not even outside the plugin folder, and no special files. No compiled programs or libraries either, except FFmpeg and what we agreed on first: see [Compiled programs](#compiled-programs).

### The program

- Read your data folder from `HOLYARRS_PLUGIN_DATA`. It's the only place you can write.
- Read settings from `HOLYARRS_PLUGIN_SETTING_<KEY>`, with the key in capitals. A setting with key `api_key` arrives as `HOLYARRS_PLUGIN_SETTING_API_KEY`.
- Write logs to stdout or stderr. They show up in the HolyArrs log under your plugin's id.
- Stop cleanly on SIGTERM.
- Call only the websites you list in `access.hosts`.

A small start:

```go
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	data := os.Getenv("HOLYARRS_PLUGIN_DATA")
	mode := os.Getenv("HOLYARRS_PLUGIN_SETTING_MODE")
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	log.Printf("started, data in %s, mode %q", data, mode)
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Print("stopping")
			return
		case <-t.C:
			// your work here
		}
	}
}
```

### Compiled programs

A plugin may carry FFmpeg. Any other compiled program or library needs our OK first: open an issue before the pull request. It makes no difference whether it sits in your repo or comes in through a Go module. For all of them, FFmpeg included:

- A public workflow builds it from pinned versions, and the file has a [build attestation](https://docs.github.com/en/actions/concepts/security/artifact-attestations). Unchanged packages from a Linux distribution are fine too.
- `SOURCES.md` in your repo lists every file, and any ready-made build image, with its exact source, licence and SHA-256. The licence texts are next to it.
- Your `long_description` says what you carry and links that `SOURCES.md` at the version you use.
- Everyone may share it freely, and nothing in it breaks copy protection.
- You update it when a security problem in it is fixed. If that doesn't happen, we stop offering the plugin.

### holyarrs-plugin.json, in full

```json
{
  "id": "my-plugin",
  "name": "My Plugin",
  "version": "1.0.0",
  "author": "your-github-name",
  "description": "One line that says what it does.",
  "long_description": "A few sentences for the plugin's own page. What it does, what it needs, and anything people should know first.",
  "how_it_works": [
    "Install the plugin and open its settings.",
    "Paste your API key from example.com.",
    "Start it. It checks every hour."
  ],
  "whats_new": "First release.",
  "category": "Alerts",
  "developers": ["your-github-name"],
  "licence": "MIT",
  "repo": "https://github.com/your-github-name/holyarrs-my-plugin",
  "support_email": "me@example.com",
  "support_url": "https://github.com/your-github-name/holyarrs-my-plugin/issues",
  "icon_file": "icon.svg",
  "min_app_version": "1.3.0",
  "access": { "hosts": ["api.example.com"], "folders": [], "actions": [] },
  "settings": [
    { "key": "api_key", "label": "API key", "type": "secret", "help": "From your example.com account page." },
    { "key": "mode", "label": "Mode", "type": "select", "options": ["fast", "careful"], "default": "careful" },
    { "key": "every", "label": "Check every (minutes)", "type": "number", "default": 60 },
    { "key": "quiet", "label": "Quiet at night", "type": "toggle", "default": false },
    { "key": "tag", "label": "Tag to add", "type": "text" }
  ]
}
```

| Field | Needed | Rules |
|---|---|---|
| `id` | Yes | Lowercase letters, digits and dashes, up to 64. Same as your entry file's folder name |
| `name` | Yes | Up to 40 characters |
| `version` | Yes | The same number as your release tag, like `1.0.0`, with no `v` |
| `author` | Yes | Up to 40 characters |
| `description` | Yes | One line, up to 160 characters |
| `licence` | Yes | Like `MIT` or `AGPL-3.0` |
| `support_email` | Yes | An email address people can reach you at |
| `min_app_version` | Yes | `x.y.z`, 1.3.0 for new plugins |
| `access` | Yes | `hosts`, `folders`, `actions`. Can be empty lists |
| `long_description` | Yes | Up to 2000 characters |
| `how_it_works` | Yes | 1 to 8 steps, 160 characters each |
| `whats_new` | No | Up to 300 characters |
| `category` | Yes | One of: Downloads, Sources, Library, Subtitles, Media servers, Alerts, Remote access |
| `developers` | No | Up to 5 GitHub user names |
| `repo` | Yes | https link to your public repo |
| `support_url` | No | https link |
| `icon_file` or `icon_url` | Yes | Your logo: a `.svg` or `.png` in the folder, or an https link |
| `settings` | No | Up to 100, see below |

All text is plain text. `<` and `>` aren't allowed.

**category**: the group your plugin sits under on the Plugins page. Pick the closest one and write it exactly like this:

| Category | For plugins that |
|---|---|
| `Downloads` | download files or connect a download app |
| `Sources` | add places to search, or help reach them |
| `Library` | check, fix, sort or add to what people own |
| `Subtitles` | find, make or fix subtitles |
| `Media servers` | connect a media server or player |
| `Alerts` | send news out: chat, notifications, home automation |
| `Remote access` | let people reach HolyArrs from outside |

**access**

- `hosts`: every website the code calls.
- `folders`: extra folders the owner approves, as a name (read-only) or `{"name", "mode": "read" | "read_write", "why", "required"}`.
- `actions`: the HolyArrs permissions it needs (1.3.0+), from [.github/scopes.json](../.github/scopes.json). Can be `[]`.

The rules for each list are in the [plugin reference](plugin-api.md#the-access-lists).

**resources** (optional, HolyArrs 1.4.25+): ask for more than the defaults of 512 MiB memory, 1 CPU, 256 processes and 1024 open files. For example `"resources": {"memory_mib": 2048, "cpus": 2}`. The keys are `memory_mib`, `cpus`, `processes` and `open_files`, all whole numbers. The owner sees anything above the defaults at install and approves it, and can change it later. HolyArrs won't give more than the server has. Set `min_app_version` to `1.4.25` or newer when you use it.

**settings**: up to 100. The rules for each field are in the [plugin reference](plugin-api.md#settings).

**Leave out** `sha256`, `platforms`, `size` and `icon`. We fill them in when we publish.

**Keep `version`** and set it to your tag's number. Publishing uses the tag either way, but developer mode reads your file as it is and refuses it without `version`. Change it whenever you tag a new release.

## 2. Test it

```sh
go vet ./...
mkdir -p /tmp/plugin-data
HOLYARRS_PLUGIN_DATA=/tmp/plugin-data HOLYARRS_PLUGIN_SETTING_MODE=fast go run .
```

On Windows PowerShell, set the variables first: `$env:HOLYARRS_PLUGIN_DATA="$env:TEMP\plugin-data"; $env:HOLYARRS_PLUGIN_SETTING_MODE="fast"; go run .`

Press Ctrl+C and check it stops cleanly. Then make sure it builds for all three CPU types the way we build it:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -mod=readonly -o build/amd64/plugin .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -mod=readonly -o build/arm64/plugin .
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -mod=readonly -o build/armv7/plugin .
```

Keep `go.sum` in the repo so the build needs nothing outside it. Make sure it only writes inside `HOLYARRS_PLUGIN_DATA`, since the sandbox blocks everything else.

To try it inside HolyArrs before you submit, use [developer mode](https://github.com/HolyArrs/HolyArrs/blob/main/docs/dev/plugins.md#developer-mode) (HolyArrs 1.3.1 and newer). It runs your own build, unsigned, on your own server. The sandbox will refuse three things that work on your machine: writing outside `HOLYARRS_PLUGIN_DATA` and approved folders, calling a host that isn't in `access.hosts`, and UDP or listening for connections.

## 3. Tag a release

Use a plain version tag like `1.0.0`, with no `v`, up to 16 characters. That number is the version people see. (A tag like `v1.0.0` still works; we drop the `v`.)

```sh
git tag 1.0.0
git push origin 1.0.0
git rev-parse "1.0.0^{commit}"
```

The last line prints the full commit. Keep it for the next step. Never move a tag after you submit it.

## 4. Add your entry file

Your code stays in your own repo; `plugins/community/` only lists it, the same way `plugins/official/` lists the plugins we make. Fork this repo and copy [`template/plugin.json`](template/plugin.json) to `plugins/community/active/<id>/listing.json`. The folder name must match `id`. A full entry:

```json
{
  "id": "my-plugin",
  "name": "My Plugin",
  "description": "One line that says what it does.",
  "authors": ["your-github-name"],
  "repo": "https://github.com/your-github-name/holyarrs-my-plugin",
  "path": "plugin",
  "tag": "1.0.0",
  "commit": "3f9c2a7e1b4d5c6a8e0f1a2b3c4d5e6f7a8b9c0d",
  "icon_url": "https://raw.githubusercontent.com/your-github-name/holyarrs-my-plugin/1.0.0/plugin/icon.png",
  "min_app_version": "1.3.0"
}
```

| Field | What goes in it |
|---|---|
| `id` | Same as in `holyarrs-plugin.json` |
| `name` | Shown on the Plugins page, 2 to 40 characters |
| `description` | One line, 10 to 160 characters, in English |
| `descriptions` | Optional. The same line in other languages, by app language code: `{"de": "...", "pt-br": "..."}`. Not required: we add them for you when we list the plugin (you're welcome to write your own). Set `descriptions_for` to the English line they translate. Each 10 to 160 characters; any language left out shows the English line |
| `authors` | Your GitHub user names, at least one |
| `repo` | `https://github.com/<owner>/<repo>`, public |
| `path` | Optional. The plugin folder, if it isn't the repo root |
| `tag` | The release tag, up to 16 characters |
| `commit` | The full 40-character commit of that tag |
| `icon_url` | A direct https link to your logo, pinned to the commit |
| `min_app_version` | The oldest HolyArrs it needs. 1.3.0 for new plugins |

No other keys are allowed, `version` included: your tag is the version. A repo that holds several plugins can tag each one as `<id>-v1.0.0` (our own plugins in [`plugins/official/`](../plugins/official/) do). The template values are fake on purpose, and the check refuses them. The rules for this file live in [`template/plugin.schema.json`](template/plugin.schema.json); see [how the schema is used](template/README.md#how-the-schema-is-used).

The logo can be PNG, JPEG, WebP or SVG, 16 to 4096 px a side, up to 2 MB. Square at 256 x 256 or larger looks best. We copy it to api.holyarrs.com/addons/plugins, so HolyArrs never loads it from your link.

You don't touch the README: the plugin list and its pictures are redrawn on the [`published` branch](https://github.com/HolyArrs/HolyArrs-Plugins/tree/published) when your plugin goes live.

## 5. Run the check

From your fork, check your entry file and your plugin folder together. The check on your pull request looks at both too, so this saves you a round:

```sh
pip install "jsonschema==4.23.0"
python .github/scripts/check.py plugins/community/active/<id>/listing.json --src /path/to/your/plugin
```

Fix every line it prints until it passes.

## 6. Open a pull request

One plugin per pull request. We read your code at that exact commit and check:

- every website the code calls is in `access.hosts`
- nothing downloads code at run time, or runs anything but your program and the [compiled programs](#compiled-programs) we allow
- no hidden tracking or keys
- the repo has a licence

We start publishing after the merge. Our publish workflow checks out your repo at that commit (the tag must still point there), builds all three CPU types, keeps a source archive, signs the list and uploads it to api.holyarrs.com/addons/plugins. It then writes the record of the live lists, the plugin list page and the README pictures to the [`published` branch](https://github.com/HolyArrs/HolyArrs-Plugins/tree/published). No workflow ever commits to `main`; it only changes through pull requests.

## Updates

- **New version.** Push a new tag, then send it with [the form](https://holyarrs.com/add-ons/plugins/submit/), or open a pull request that changes `tag` and `commit` in your entry file. Update `whats_new` in `holyarrs-plugin.json` too (up to 300 characters). Our check reads that file from your repo at the pinned commit, so a mistake there fails the pull request; fix it, move the tag and update `commit`.
- **Published versions never change.** A fix always gets a new tag.
- **People update from the Plugins page.** Installing again takes the newest listed version.
- **Needs a newer HolyArrs?** Raise `min_app_version`. Older HolyArrs then won't offer that version.

## Pulling a plugin

To pull your own plugin, open an issue or a pull request that moves its folder to `plugins/community/inactive/`. [What inactive and blocked mean](../plugins/README.md#inactive-plugins).

## When the check fails

| The check says | What to do |
|---|---|
| `the folder name must be <id>` | Rename the plugin's folder to match `id` |
| `id is still the template value` (or `repo`, `commit`) | Put in your own values |
| `commit is a placeholder` | Use the full commit from `git rev-parse "<tag>^{commit}"` |
| `does not match '^[0-9a-f]{40}$'` | The commit must be 40 lowercase hex characters, not a short one |
| `Additional properties are not allowed` | Remove keys the entry file doesn't know, like `$schema` or `version` |
| `min_app_version must be 1.2.1 or newer` | Set it to `1.2.1` or later, as `x.y.z` |
| `name is 41 characters; the most is 40` | Shorten that field. The same message covers every length limit |
| `has < or >; plain text only` | Remove HTML or angle brackets from the text |
| `remove 'sha256'; we fill it in when publishing` | Drop `sha256`, `platforms`, `size` and `icon` from `holyarrs-plugin.json` |
| `warning: … category '…' is not one of` | Only a warning, it doesn't fail the check. Use one of the [seven categories](#holyarrs-pluginjson-in-full) |
| `access is required` | Add `"access": {"hosts": [], "folders": [], "actions": []}` |
| `unknown permission` | Use a name from `.github/scopes.json` |
| `access.actions needs min_app_version 1.3.0` | Set `min_app_version` to `1.3.0` |
| `key must match ^[a-z][a-z0-9_]{0,39}$` | Use a lowercase setting key that starts with a letter |
| `a secret can't have a default` | Remove `default` from that setting |
| `default is not one of its options` | Make the select's default one of `options` |
| `links are not allowed` | Replace every symlink in the repo with a real file |
| `go.mod: missing` | The folder must hold the Go program's `go.mod` |
| `id '…' is not the entry's '…'` | Use the same `id` in both files |

Still stuck? Ask on the [HolyArrs Community](https://community.holyarrs.com/c/help/6), [Discord](https://discord.com/invite/mthsvesKpC) or [open an issue](https://github.com/HolyArrs/HolyArrs-Plugins/issues).

## Languages

Translating your plugin is not required, but it is encouraged. Write it in English; when we list a plugin, we translate its listing description into every HolyArrs language. If you'd like, you can also translate your plugin's own text; anything left untranslated shows in English.
