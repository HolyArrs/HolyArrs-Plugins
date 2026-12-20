# Our plugins

This folder holds the plugins the HolyArrs team makes itself, one folder each under `active/` or `inactive/` (for example [`active/tailscale/`](active/tailscale/)).

We build, review and sign them the same way as everyone's. Each folder holds the plugin's code and its `listing.json`, the same listing file a community plugin has in [`../community/`](../community/).

Each of ours is released with its own tag, named after the folder and the version, like `tailscale-v1.0.0`. The listing points at that tag and its commit.

## Build and test one

Every plugin is one Go program. From its folder:

```sh
cd active/tailscale
go vet ./...
go test ./...
go build -trimpath .
```

To make your own, start with [making a plugin](../../docs/making-plugins.md).

## Languages

Translating your plugin is not required, but it is encouraged. Write it in English; when we list a plugin, we translate its listing description into every HolyArrs language. If you'd like, you can also translate your plugin's own text; anything left untranslated shows in English.
