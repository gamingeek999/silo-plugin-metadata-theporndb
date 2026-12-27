# ThePornDB metadata for Silo

Finds studio scenes on [ThePornDB](https://theporndb.net) and fills in title, description, date, studio,
performers with photos, directors, tags and artwork. Needs a free API key.

It matches names like `Studio #123 - Title`, `Studio - Title` and `studio.26.12.20.names`. Files marked
"PimpBunny" or carrying a Pornhub video ID are left to the plugins for those sites.

The site refuses requests that come faster than about one in five seconds, so a large library takes hours;
Silo retries what did not fit. Another plugin using ThePornDB from the same address shares that limit.

## Install

1. In Silo's admin plugin page, add this repository:
   `https://raw.githubusercontent.com/gamingeek999/silo-plugin-metadata-theporndb/main/index.json`
2. Install **ThePornDB Metadata** from the catalog. Silo then updates it from here.
3. Create an API key on theporndb.net, under your account's API page, and paste it in the plugin's settings.
4. In the library's movie provider chain, turn it on and turn TMDB, TVDB and other general providers off.
   If one of them returns anything at all for a file, Silo ignores this plugin's results.
5. Refresh the library's unmatched items.

It is off by default in other libraries.

## Related plugins

They divide the files by name, so they can be on in the same library.

- [Pornhub](https://github.com/gamingeek999/silo-plugin-metadata-pornhub)
- [PimpBunny](https://github.com/gamingeek999/silo-plugin-metadata-pimpbunny)
- [JAV](https://github.com/gamingeek999/silo-plugin-metadata-jav)

## Develop

`go test ./...` runs offline. `sh build.sh` builds `dist/` and writes `index.json`, the catalog Silo reads.
To release, raise `version` in `manifest.json`, commit, and run `sh release.sh`.
