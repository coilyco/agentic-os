# Media hosts

Per-host data for [the skill](../SKILL.md). Each entry was read through the fleet web fetch tool on 2026-12-27 with one public example.

## tenor

* **Landing host** - `tenor.com`. A search page answered 200 `text/html` and carries `og:image`, `og:video` (mp4 then webm) and `og:image:type`. A single-gif page at `tenor.com/view/<slug>-gif-<number>` was not fetched, so its tags are assumed to match the search page's.
* **Id** - the media id is the path segment after `/m/` in `og:image`. Example `aGj-frNYMFEAAAAC`.
* **Direct URL template** - `https://c.tenor.com/<media id>/<slug>.gif`. It answered 200 `image/gif`, 2,174,247 bytes.
* **Video** - `og:video` gives `https://media.tenor.com/<video id>/<slug>.mp4`. It answered 200 `video/mp4`, 82,396 bytes. The video id differs from the gif id, so take it from the tag.
* **Wrapper warning** - `https://media1.tenor.com/m/<media id>/<slug>.gif`, the `og:image` value, answered 200 `text/html` and not the file. Use `c.tenor.com`.

## giphy

* **Landing host** - `giphy.com`. `https://giphy.com/gifs/<id>` answered 200 `text/html` and redirected in content to the canonical `/gifs/<words>-<id>`. The tags carry `og:image` (webp then gif), `og:video` and `og:image:alt`.
* **Id** - the last hyphen-separated segment of the `/gifs/` path, or the whole segment when it has no words. Example `BYoRqTmcgzHcL9TCy1`.
* **Direct URL template** - `https://i.giphy.com/<id>.gif`. It answered 200 `image/gif`, 1,285,861 bytes.
* **Wrapper warning** - `media3.giphy.com/media/<id>/giphy.gif` and `media.giphy.com/media/<id>/giphy.mp4` both answered 200 `text/html`, a page titled with the gif's name. The `og:video` URL on `media3.giphy.com` is the same shape, so it is untested as a file.
* **Not tested** - an mp4 on `i.giphy.com`.

## imgur

* **Landing host** - `imgur.com`. The page is client-rendered. `imgur.com/t/gifs` answered 200 `text/html` with only the site logo in `og:image`, and its script redirects a browser elsewhere. No media tag exists in the static page, so the id comes from the link.
* **Id** - the last path segment of `imgur.com/<id>` or `imgur.com/gallery/<id>`. An album link at `/a/<id>` names many files and this data cannot list them.
* **Direct URL template** - `https://i.imgur.com/<id>.<ext>`, extension from the link or `.jpg` as a first try. A `.gifv` name is a wrapper page by known imgur behaviour, not tested here, so ask for `.mp4`.
* **Reach** - `i.imgur.com` answered 200 `image/png`, 503 bytes, for its public placeholder `removed.png`.
* **Gap** - no live imgur id was fetched, because search was throttled when this was written. The id-to-URL template is untested against a real file.
