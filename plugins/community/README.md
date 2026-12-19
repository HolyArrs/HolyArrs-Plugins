# Community plugins

One folder per plugin, `active/<id>/listing.json` for plugins HolyArrs can install and `inactive/<id>/listing.json` for plugins that take no new installs ([what that means](../README.md#inactive-plugins)). The code stays in each maker's own repo. How to add one: [docs/making-plugins.md](../../docs/making-plugins.md).

## Languages

Translating your plugin is not required, but it is encouraged. Write it in English; when we list a plugin, we translate its listing description into every HolyArrs language. If you'd like, you can also translate your plugin's own text; anything left untranslated shows in English.

Whoever merges a listing pull request adds the translations (`descriptions`, with `descriptions_for` set to the English line). If `description` changes later, the check fails until the translations are redone or removed, so a stale translation is never shown.
