# Active plugins

One `<id>.json` file per plugin that HolyArrs can install. How to add one: [docs/making-a-plugin.md](../../docs/making-a-plugin.md).

## Languages

Translating your plugin is not required, but it is encouraged. Write it in English; when we list a plugin, we translate its catalog description into every HolyArrs language. If you'd like, you can also translate your plugin's own text; anything left untranslated shows in English.

Whoever merges a catalog pull request adds the translations (`descriptions`, with `descriptions_for` set to the English line). If `description` changes later, the check fails until the translations are redone or removed, so a stale translation is never shown.
