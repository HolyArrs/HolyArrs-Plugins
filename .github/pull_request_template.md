## Plugin

- Id:
- Repo:
- Tag and commit:
- Websites it calls:

## Checklist

- [ ] One file, `plugins/community/active/<id>/listing.json` (the folder named after the id), copied from `docs/template/plugin.json`
- [ ] `commit` is the full commit the tag points to
- [ ] The repo is public and has a licence
- [ ] It carries no compiled program or library except FFmpeg, or we agreed on it first (link the issue)
- [ ] `access.hosts` lists every website the code calls (nothing else is reachable); each folder says its `mode` and `why`; `actions` lists only the permissions the code really uses
- [ ] `python .github/scripts/check.py plugins/community/active/<id>/listing.json --src <plugin folder>` passed (CI runs it on your pinned commit too; if you can't run it, say so). `whats_new` lives in your own `holyarrs-plugin.json`, up to 300 characters
- [ ] I ran it locally with `go run` and it stopped cleanly

Translations are not required, but encouraged: English is enough. We translate the listing description when we list it.
