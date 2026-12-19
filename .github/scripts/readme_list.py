"""Writes the plugin list page for the published branch: the gallery and a table of the plugins people can
install, the listings in plugins/*/active/<id>/listing.json whose id is on the live signed list (the
record in state/lists.json on the published branch, written after every publish, block or removal). An
active plugin that isn't published yet doesn't show. Language packs
(plugins/official/active/language-packs/listing.json) links to HolyArrs-Languages. It also writes badges/plugins.json and badges/downloads.json, the shields.io
endpoint files the README on main reads, so main never needs a commit when the list changes.

    python .github/scripts/readme_list.py --out DIR [--state DIR/state/lists.json] [--stats stats.json]

The gallery shows the first 3 plugins, then a "See all N plugins" fold with the rest. stats.json has no
total, so the downloads badge is the sum of the downloads of the plugins on the live list.

The table sits between <!-- plugins:start --> and <!-- plugins:end -->, the gallery picture between
<!-- gallery:start --> and <!-- gallery:end -->.
The logo is <id>.png or .svg next to the listing when checked in, else our own plugin's icon in its
folder, else the icon_file from the plugin's own
holyarrs-plugin.json at the entry's pinned commit (raw.githubusercontent.com), used only when it loads,
so the row never shows a broken picture; with no logo the generic docs/assets/plugin-glyph.svg shows.
The table is plain HTML with nowrap cells (GitHub keeps nowrap), so picture and name never wrap apart.
"""
import json
import pathlib
import re
import sys
import urllib.request

root = pathlib.Path(__file__).resolve().parents[2]
START, END = "<!-- plugins:start -->", "<!-- plugins:end -->"
GSTART, GEND = "<!-- gallery:start -->", "<!-- gallery:end -->"
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import gallery  # noqa: E402


def fetch(url):
    """The bytes at url, or None. Raw commit links never change."""
    try:
        with urllib.request.urlopen(url, timeout=15) as r:
            return r.read() if r.status == 200 else None
    except Exception:
        return None


def remote_logo(e):
    """The raw link of icon_file at the entry's pinned commit, when it loads."""
    m = re.fullmatch(r"https://github\.com/([A-Za-z0-9-]+/[A-Za-z0-9._-]+?)(\.git)?", str(e.get("repo") or ""))
    commit, path = str(e.get("commit") or ""), str(e.get("path") or "").strip("/")
    if not m or not re.fullmatch(r"[0-9a-f]{40}", commit) or ".." in path.split("/"):
        return ""
    base = f"https://raw.githubusercontent.com/{m.group(1)}/{commit}/" + (path + "/" if path else "")
    try:
        icon = str(json.loads(fetch(base + "holyarrs-plugin.json") or b"{}").get("icon_file") or "")
    except ValueError:
        return ""
    if not re.fullmatch(r"[A-Za-z0-9._/-]+\.(svg|png)", icon) or ".." in icon.split("/"):
        return ""
    return base + icon if fetch(base + icon) else ""


GLYPH = "docs/assets/plugin-glyph.svg"


def esc(s):
    return str(s).replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;").replace('"', "&quot;").replace("\n", " ").strip()


def pic(src, alt):
    return f'<img src="{src}" width="20" height="20" align="absmiddle" alt="{alt}">'


def item(href, src, alt, text):
    """Picture and name in one link, in a nowrap cell, so they always stay on one line."""
    return f'<a href="{href}">{pic(src, alt)}&nbsp;{text}</a>'


def rel(folder, f):
    """f as a link from the repo root (from folder when f is outside the repo)."""
    f = pathlib.Path(f)
    return f.relative_to(root).as_posix() if f.is_relative_to(root) else f.relative_to(folder).as_posix()


def own_logo(folder, f):
    """Our own plugins live in this repo, next to their listing.json: link their icon here."""
    if f.name != gallery.LISTING:
        return ""
    own = f.parent
    try:
        name = str(json.loads((own / "holyarrs-plugin.json").read_text(encoding="utf-8")).get("icon_file") or "")
    except Exception:
        name = ""
    for n in ([name] if name and ".." not in name.split("/") else []) + ["icon.svg", "icon.png"]:
        if (own / n).is_file():
            return rel(folder, own / n)
    return ""


def table(folder, live=None, langs=""):
    rows = []
    lang = gallery.language_entry(folder, langs)
    for f in gallery.listings(folder) + ([None] if lang else []):
        if f is None:
            rows.append(f'<tr><td nowrap><b>{item("https://github.com/HolyArrs/HolyArrs-Languages", own_logo(folder, gallery.lang_file(folder)) or GLYPH, lang["name"], lang["name"])}</b></td>'
                        f"<td>{esc(lang['description'])}</td>"
                        f'<td nowrap>{item("https://github.com/CoderLuii", "https://github.com/CoderLuii.png?size=40", "", "CoderLuii")}</td>'
                        f"<td nowrap><code>{esc(lang['tag'])}</code></td></tr>")
            continue
        try:
            e = json.loads(f.read_text(encoding="utf-8"))
        except Exception:
            continue
        if not isinstance(e, dict):
            continue
        if live is not None and e.get("id", gallery.pid(f)) not in live:
            continue
        who = ", ".join(item(f"https://github.com/{esc(a)}", f"https://github.com/{esc(a)}.png?size=40", "", esc(a))
                        for a in e.get("authors") or [])
        name = esc(e.get("name", gallery.pid(f)))
        logo = next((rel(folder, p) for p in (f.parent / f"{gallery.pid(f)}.png", f.parent / f"{gallery.pid(f)}.svg")
                     if p.exists()), "") or own_logo(folder, f) or remote_logo(e) or GLYPH
        rows.append(f'<tr><td nowrap><b>{item(rel(folder, f), logo, name, name)}</b></td>'
                    f"<td>{esc(e.get('description', ''))}</td><td nowrap>{who}</td>"
                    f"<td nowrap><code>{esc(gallery.version(e))}</code></td></tr>")
    if not rows:
        rows.append('<tr><td colspan="4">No plugins yet</td></tr>')
    return ("<table>\n<tr><th>Plugin</th><th>What it does</th><th>Made by</th><th>Version</th></tr>\n"
            + "\n".join(rows) + "\n</table>")


def sources(stem):
    return ('<source media="(max-width: 600px) and (prefers-color-scheme: light)" srcset="docs/assets/' + stem + '-light-narrow.svg">'
            '<source media="(max-width: 600px)" srcset="docs/assets/' + stem + '-dark-narrow.svg">'
            '<source media="(prefers-color-scheme: light)" srcset="docs/assets/' + stem + '-light.svg">')


def picture(plugins):
    """The first plugins as a picture, then a "See all" fold with the rest."""
    first, rest = plugins[:gallery.FIRST], plugins[gallery.FIRST:]
    alt = gallery.alt(first).replace('"', "&quot;")
    out = ('<a href="plugins/"><picture>' + sources("plugins")
           + f'<img src="docs/assets/plugins-dark.svg" width="100%" alt="{alt}"></picture></a>')
    if rest:
        more = gallery.alt(rest, "More plugins").replace('"', "&quot;")
        out += (f'\n\n<details>\n<summary><b>See all {len(plugins)} plugins</b></summary>\n\n'
                '<a href="plugins/"><picture>' + sources("plugins-more")
                + f'<img src="docs/assets/plugins-more-dark.svg" width="100%" alt="{more}"></picture></a>\n\n</details>')
    return out


def badges(text, n, downloads=None):
    """The plugins count badge, and with downloads the downloads badge."""
    text = re.sub(r"badge/plugins-\d+-", f"badge/plugins-{n}-", text)
    text = re.sub(r'alt="plugins: \d+"', f'alt="plugins: {n}"', text)
    if downloads is not None:
        d = f"{downloads:,}"
        text = re.sub(r"badge/downloads-[0-9%C]+-", "badge/downloads-" + d.replace(",", "%2C") + "-", text)
        text = re.sub(r'alt="downloads: [0-9,]+"', f'alt="downloads: {d}"', text)
    return text


def swap(text, start, end, body):
    a, b = text.find(start), text.find(end)
    if a < 0 or b < a:
        raise SystemExit(f"README.md needs {start} and {end}")
    return text[:a + len(start)] + "\n" + body + "\n" + text[b:]


def render(text, folder, live=None, langs="", stats=None):
    text = swap(text, START, END, table(folder, live, langs))
    plugins = gallery.load(folder, {}, live, langs)
    if GSTART in text:
        text = swap(text, GSTART, GEND, picture(plugins))
    return badges(text, len(plugins), downloads(stats, live) if stats is not None else None)


def downloads(stats, live):
    """All downloads of the plugins on the live list (language packs count in HolyArrs-Languages)."""
    ids = live if live is not None else stats.keys()
    return sum(v.get("downloads", 0) for k, v in stats.items()
               if k in ids and k != "language-packs" and isinstance(v, dict) and isinstance(v.get("downloads"), int))


REPO = "https://github.com/HolyArrs/HolyArrs-Plugins"
MAIN_RAW = "https://raw.githubusercontent.com/HolyArrs/HolyArrs-Plugins/main/"
PAGE = """# Plugins you can install

<p>
  <img src="https://img.shields.io/badge/downloads-0-e5484d?style=flat-square" alt="downloads: 0">
  <img src="https://img.shields.io/badge/plugins-0-24292f?style=flat-square" alt="plugins: 0">
</p>

This branch is written by the publish workflow after every publish, block or removal: the record of the
live signed lists (`state/lists.json`), the gallery pictures (`assets/`), the README badges (`badges/`)
and this page. Nothing here is edited by hand, and `main` never changes from a workflow.
The plugins themselves are in [`main`](""" + REPO + """).

<!-- gallery:start -->
<!-- gallery:end -->

<!-- plugins:start -->
<!-- plugins:end -->
"""


def page(folder, live, langs, stats):
    """The published branch's README.md: the gallery and the table of the plugins on the live list.
    The rows link to main; the pictures are next to the page in assets/."""
    text = render(PAGE, folder, live, langs, stats or {})
    text = text.replace('href="plugins/', f'href="{REPO}/tree/main/plugins/')
    text = re.sub(r'src="(plugins/|docs/assets/plugin-glyph)', lambda m: f'src="{MAIN_RAW}{m.group(1)}', text)
    return text.replace('srcset="docs/assets/', 'srcset="assets/').replace('src="docs/assets/', 'src="assets/')


def badge_files(plugins, downloads_total):
    """shields.io endpoint files for the main README's badges."""
    return {
        "plugins.json": {"schemaVersion": 1, "label": "plugins", "message": str(plugins), "color": "24292f"},
        "downloads.json": {"schemaVersion": 1, "label": "downloads", "message": f"{downloads_total:,}", "color": "e5484d"},
    }


def main():
    """Writes the list page and the badge files into --out (the published branch checkout)."""
    a = sys.argv[1:]
    opt = lambda k: a[a.index(k) + 1] if k in a[:-1] else None
    out = pathlib.Path(opt("--out") or "published")
    state = opt("--state") or gallery.STATE
    stats = {}
    if opt("--stats"):
        try:
            stats = json.loads(pathlib.Path(opt("--stats")).read_text(encoding="utf-8"))
        except Exception:
            stats = {}
        if not isinstance(stats, dict):
            stats = {}
    live = gallery.live_ids(state)
    folder = root / "plugins"
    out.mkdir(parents=True, exist_ok=True)
    (out / "README.md").write_text(page(folder, live, True, stats), encoding="utf-8", newline="\n")
    (out / "badges").mkdir(exist_ok=True)
    n = len(gallery.load(folder, {}, live, True))
    for name, body in badge_files(n, downloads(stats, live)).items():
        (out / "badges" / name).write_text(json.dumps(body) + "\n", encoding="utf-8", newline="\n")
    print(f"list page and badges written to {out}: {n} plugin(s)")


if __name__ == "__main__":
    main()
