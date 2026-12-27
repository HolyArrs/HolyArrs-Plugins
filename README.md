<p align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/banner-plugins-light.gif">
    <img src="docs/assets/banner-plugins-dark.gif" alt="HolyArrs Plugins: add-ons you install from inside HolyArrs" width="100%">
  </picture>
</p>

<p align="center"><a href="https://holyarrs.com"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/HolyArrs/.github/main/profile/btn-site-dark.png"><img src="https://raw.githubusercontent.com/HolyArrs/.github/main/profile/btn-site-light.png" height="34" alt="HolyArrs.com" /></picture></a>&nbsp;<a href="https://holyarrs.com/roadmap/"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/HolyArrs/.github/main/profile/btn-roadmap-dark.png"><img src="https://raw.githubusercontent.com/HolyArrs/.github/main/profile/btn-roadmap-light.png" height="34" alt="Roadmap" /></picture></a>&nbsp;<a href="https://holyarrs.com/whats-new/"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/HolyArrs/.github/main/profile/btn-news-dark.png"><img src="https://raw.githubusercontent.com/HolyArrs/.github/main/profile/btn-news-light.png" height="34" alt="What's new" /></picture></a>&nbsp;<a href="https://community.holyarrs.com"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/HolyArrs/.github/main/profile/btn-community-dark.png"><img src="https://raw.githubusercontent.com/HolyArrs/.github/main/profile/btn-community-light.png" height="34" alt="Community" /></picture></a></p>

<p align="center">
  <a href="https://api.holyarrs.com/addons/plugins/stats.json"><img src="https://img.shields.io/endpoint?style=flat-square&url=https%3A%2F%2Fraw.githubusercontent.com%2FHolyArrs%2FHolyArrs-Plugins%2Fpublished%2Fbadges%2Fdownloads.json" alt="downloads"></a>
  <a href="#list"><img src="https://img.shields.io/endpoint?style=flat-square&url=https%3A%2F%2Fraw.githubusercontent.com%2FHolyArrs%2FHolyArrs-Plugins%2Fpublished%2Fbadges%2Fplugins.json" alt="plugins"></a>
  <img src="https://img.shields.io/badge/HolyArrs-1.4.7%2B-555?style=flat-square" alt="HolyArrs: 1.4.7+">
  <a href="LICENSE"><img src="https://img.shields.io/badge/licence-AGPL--3.0-3b82f6?style=flat-square" alt="Licence: AGPL-3.0"></a>
</p>

<h3 align="center">Extras for HolyArrs, checked by us and walled off from your library.</h3>

<p align="center"><a href="https://github.com/HolyArrs/HolyArrs">HolyArrs</a> is one self-hosted app for finding, downloading and organising films, shows and music. Plugins add things it doesn't do on its own.</p>

<p align="center">
  <a href="#use">Install</a> ·
  <a href="#list">Available plugins</a> ·
  <a href="#what">How it works</a> ·
  <a href="#reach">Updates</a> ·
  <a href="#make">Contributing</a> ·
  <a href="#help">Help</a>
</p>

<a id="use"></a>
<a id="install"></a>
> [!NOTE]
> **HolyArrs is young and still in beta.** Run it next to your current setup and tell us what breaks on [Discord](https://discord.com/invite/mthsvesKpC) or in [an issue](https://github.com/HolyArrs/HolyArrs-Plugins/issues/new/choose).

## 📦 Install

Needs HolyArrs 1.4.7 or newer. Each plugin shows the version it needs.

You don't need any plugins. HolyArrs works fully without them.

1. Run HolyArrs 1.4.7 or newer on Linux, which includes the Docker image (amd64, arm64 or armv7). Windows and macOS installs can't run plugins.
2. Open **Add-ons › Plugins** in the HolyArrs menu. Only the owner sees it.
3. Press **Install** next to a plugin. Its window says what it does, and **Can access** lists the websites it calls, the folders it asks for and the HolyArrs permissions it needs. Anything that can delete, change your media files, forward HolyArrs or act as a download client is marked **Privacy** there.
4. If that's fine with you, press **Install** in the window.

Why you can trust them:

- We build every plugin ourselves from its public source code, after we've read that code. If a plugin carries a ready-made program such as FFmpeg, its page says so.
- Your HolyArrs checks our signature before it installs anything, and checks every 6 hours for versions we've blocked and switches them off.
- A plugin can only reach the websites it lists, the folders you approve and the HolyArrs permissions you approve, from 80+ in 8 groups. It can't see your other files or the HolyArrs database.
- Some parts are closed to every plugin: the plugin system, accounts and sign-in, passwords and connection secrets, and server settings and controls. [The full list](https://docs.holyarrs.com/run/plugin-permissions/).

<details>
<summary><b>Questions people ask</b></summary>

- **How do I remove one?** Open the plugin, press **⋯** (**More**) and pick **Remove**. That deletes the plugin and its own data. Folders you approved for it are left alone.
- **What do I answer when it asks to approve websites, folders or permissions?** Approve only if the reason makes sense for what the plugin does. You can say no and remove it.
- **What happens when an update asks for more?** The new version waits for your OK, and the one you have keeps running.
- **A plugin wants more memory or CPU?** It starts at 512 MiB, 1 CPU, 256 processes and 1024 open files. An author can ask for more; you see it at install and can change it under **Choices** in the plugin's window.
- **A plugin asks for a code?** Plugins that act for a person (request bots, list sync) show a code. Enter it under **Linked plugins** on your **Account** page, and the plugin can then act for you, within your own permissions and limits.
- **The Plugins page says this system can't lock plugin files, or can't keep plugins to their websites?** Your system is missing the file lock or the network lock the sandbox needs. The card asks once, for all your plugins, whether they may run anyway. Choose **Keep off** (or **Keep these plugins off**) unless you trust every plugin you install as much as HolyArrs itself. [What changes](docs/plugin-api.md#when-the-sandbox-is-weaker).
- **Will I know if a plugin gets blocked?** Yes. It stops, and the Plugins page shows it was turned off because it's on our blocklist.

</details>

<a id="list"></a>
<a id="plugins"></a>
## 🗂️ Available plugins

<!-- The pictures and the table are redrawn on the published branch after every publish, block or removal. -->
<a href="https://github.com/HolyArrs/HolyArrs-Plugins/tree/published#plugins-you-can-install"><picture><source media="(max-width: 600px) and (prefers-color-scheme: light)" srcset="https://raw.githubusercontent.com/HolyArrs/HolyArrs-Plugins/published/assets/plugins-light-narrow.svg"><source media="(max-width: 600px)" srcset="https://raw.githubusercontent.com/HolyArrs/HolyArrs-Plugins/published/assets/plugins-dark-narrow.svg"><source media="(prefers-color-scheme: light)" srcset="https://raw.githubusercontent.com/HolyArrs/HolyArrs-Plugins/published/assets/plugins-light.svg"><img src="https://raw.githubusercontent.com/HolyArrs/HolyArrs-Plugins/published/assets/plugins-dark.svg" width="100%" alt="Plugins you can install: the first three. The full list is in the table."></picture></a>

<details>
<summary><b>See all plugins</b></summary>

<a href="https://github.com/HolyArrs/HolyArrs-Plugins/tree/published#plugins-you-can-install"><picture><source media="(max-width: 600px) and (prefers-color-scheme: light)" srcset="https://raw.githubusercontent.com/HolyArrs/HolyArrs-Plugins/published/assets/plugins-more-light-narrow.svg"><source media="(max-width: 600px)" srcset="https://raw.githubusercontent.com/HolyArrs/HolyArrs-Plugins/published/assets/plugins-more-dark-narrow.svg"><source media="(prefers-color-scheme: light)" srcset="https://raw.githubusercontent.com/HolyArrs/HolyArrs-Plugins/published/assets/plugins-more-light.svg"><img src="https://raw.githubusercontent.com/HolyArrs/HolyArrs-Plugins/published/assets/plugins-more-dark.svg" width="100%" alt="More plugins"></picture></a>

</details>

<sub><a href="https://github.com/HolyArrs/HolyArrs-Plugins/tree/published#plugins-you-can-install">As a table, with versions</a></sub>

<sub>The version is the plugin's own; each plugin page in HolyArrs shows the HolyArrs version it needs (1.3.0 for Tailscale and Language Packs).</sub>

<a id="what"></a>
<a id="runs"></a>
## 🧩 How it works

<p align="center">
  <picture>
    <source media="(max-width: 600px) and (prefers-color-scheme: light)" srcset="docs/assets/plugin-runtime-light-narrow.svg">
    <source media="(max-width: 600px)" srcset="docs/assets/plugin-runtime-dark-narrow.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/plugin-runtime-light.svg">
    <img src="docs/assets/plugin-runtime-dark.svg" width="100%" alt="How a plugin runs: HolyArrs starts each plugin in its own sandbox and passes it its settings and the folders you approve; the plugin sends back its log. Every web request goes through a proxy that allows the websites it lists, plus up to 100 you add. It calls HolyArrs only through the permissions you approve. Folders you did not approve, the HolyArrs database, other plugins and other websites stay out of reach. On hosts with cgroups v2 it also gets at most 512 MiB, 1 CPU, 256 processes and 1024 open files.">
  </picture>
</p>

A plugin starts when you press Start and stays off if it stops or crashes. Saving its settings restarts it. It calls HolyArrs only through the permissions you approved, and every call goes in its activity log. The full rules are in [how plugins work](docs/how-plugins-work.md).

<a id="reach"></a>
<a id="signing"></a>
<a id="review"></a>
## 🔏 Updates

<p align="center">
  <picture>
    <source media="(max-width: 600px) and (prefers-color-scheme: light)" srcset="docs/assets/review-flow-light-narrow.svg">
    <source media="(max-width: 600px)" srcset="docs/assets/review-flow-dark-narrow.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/review-flow-light.svg">
    <img src="docs/assets/review-flow-dark.svg" width="100%" alt="How a plugin is reviewed and signed, in 7 steps. Your repo: 1. Your repo at a tag. This repo: 2. Our check. 3. We read the code. 4. Sealed build for 3 CPU types. 5. Sign and upload. Your HolyArrs: 6. HolyArrs checks the signature and fingerprint. 7. Every 6 hours it checks our blocklist and stops blocked versions.">
  </picture>
</p>

The signing key lives only in a separate job that never runs plugin code. How the build is locked down is in [how plugins work](docs/how-plugins-work.md#review).

<a id="make"></a>
## 🛠️ Contributing

A plugin is one small Go program in your own public GitHub repo. To list it, use [the form on holyarrs.com](https://holyarrs.com/add-ons/plugins/submit/), or fork this repo, add `plugins/community/active/<id>/listing.json` and open one pull request.

Every plugin has a folder in `plugins/`: `plugins/official/` holds the plugins we make ourselves, with their code; `plugins/community/` lists everyone else's, whose code stays in their authors' own repos. Every plugin, ours included, goes through the same review and signing.

With a coding assistant? Paste this prompt into it:

```text
Read https://raw.githubusercontent.com/HolyArrs/HolyArrs-Plugins/main/docs/for-ai-assistants.md and help me make a HolyArrs plugin. My idea: ...
```

<p align="center"><a href="docs/making-plugins.md"><img src="https://img.shields.io/badge/step%20by%20step-making%20plugins-3b82f6?style=for-the-badge" alt="Making plugins, step by step"></a>&nbsp;<a href="docs/how-plugins-work.md"><img src="https://img.shields.io/badge/reference-how%20plugins%20work-555?style=for-the-badge" alt="How plugins work"></a></p>

**Languages.** Translating your plugin is not required, but it is encouraged. Write it in English; when we list a plugin, we translate its listing description into every HolyArrs language. If you'd like, you can also translate your plugin's own text; anything left untranslated shows in English.

> [!TIP]
> **Questions about plugins?** Ask us here.
>
> | | |
> |:---:|---|
> | <a href="https://community.holyarrs.com/c/help/6"><img src="https://img.shields.io/badge/community-ask-3b82f6?style=flat-square&logo=discourse&logoColor=white" alt="HolyArrs Community"></a> | Ask and share plugin ideas on the [HolyArrs Community](https://community.holyarrs.com/c/help/6) |
> | <a href="https://discord.com/invite/mthsvesKpC"><img src="https://img.shields.io/badge/discord-join-5865F2?style=flat-square&logo=discord&logoColor=white" alt="Discord"></a> | Quick chat on [Discord](https://discord.com/invite/mthsvesKpC) |
> | <a href="https://reddit.com/r/HolyArrs"><img src="https://img.shields.io/badge/r%2FHolyArrs-join-ff4500?style=flat-square&logo=reddit&logoColor=white" alt="r/HolyArrs"></a> | Follow along on [r/HolyArrs](https://reddit.com/r/HolyArrs) |

<a id="help"></a>
## 🆘 Help

- Questions: [Community Help](https://community.holyarrs.com/c/help/6). Ideas: [Feature ideas](https://community.holyarrs.com/c/feature-ideas/10).
- Plugin problems: [open a report](https://github.com/HolyArrs/HolyArrs-Plugins/issues/new?template=report-a-plugin.yml).
- Security problems: report them privately, as [SECURITY.md](.github/SECURITY.md) explains.
- HolyArrs itself: [the main repo](https://github.com/HolyArrs/HolyArrs/issues).
- Guide: [Plugins in HolyArrs](https://github.com/HolyArrs/HolyArrs/blob/main/docs/run/plugins.md).

<details>
<summary><b>What's in here</b></summary>

```
plugins/official/   our own plugins: active/<id>/ and inactive/<id>/, each with listing.json
                    and the code (plus active/language-packs/ for Language Packs)
plugins/community/  everyone else's: active/<id>/listing.json and inactive/<id>/listing.json
                    (inactive plugins take no new installs)
docs/               the guides, the starter file and its rules
.github/            the workflows that check and publish plugins
```

</details>

## Licence

[AGPL-3.0](LICENSE), same as HolyArrs. Each plugin keeps its own licence.
