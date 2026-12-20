# Plugins

Every plugin has one folder here, sorted by who makes it and whether it takes new installs:

```text
official/active/<id>/     plugins the HolyArrs team makes: listing.json and the code
official/inactive/<id>/
community/active/<id>/    everyone else's plugins: listing.json only, the code stays in the maker's repo
community/inactive/<id>/
```

`listing.json` is the plugin's listing: where its code lives and which tag and commit we build. The folder name is the plugin's id.

- [Our plugins](official/README.md)
- [Community plugins](community/README.md)

## Inactive plugins

Plugins in an `inactive/` folder take no new installs. A plugin's folder moves from `active/` to `inactive/` (inside the same `official/` or `community/` folder) when:

- it's retired, because its maker stopped work on it or we decommissioned it,
- its maker asks us to pull it, or
- it's blocked for a security hole or another serious problem.

We move the folder. Copies people already have keep running, unless a version is harmful.

A harmful version is also blocked. HolyArrs then refuses to install it and switches off running copies within 6 hours.
