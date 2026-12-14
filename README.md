# OverTheSkins

Minecraft skin API written in Go. Skin sources (providers) and skin types are plugins that register themselves; the core never names a concrete one. Everything is cached in memory, there is no external store.

## Run

```bash
docker compose up --build        # http://localhost:8080
# or
go run ./cmd/overtheskins
```

## Endpoints

Image types: `avatar`, `bust`, `body`, `pfp`, `3dpfp`, `isohead`, `isobust`, `isobody`, `mini`, `drops`.

```
GET /{type}/{username|uuid}[/{size}][.png]  size 8-512 (or ?size=); a UUID works with or without dashes
GET /{username}/{size}                    shorthand for avatar
GET /3d/{username}                        interactive 3D viewer (?animation=walk|run|idle|wave|fly|crouch|none, rotate=false, bg=transparent|RRGGBB)
GET /skin/{username}                      raw texture, X-Skin-Model: slim|classic
GET /download/{username}                  raw texture as a file
GET /cape/{username}                      raw cape texture (404 when none; 3D viewer shows it, ?cape=false hides it)
GET /capefront/{username}[/{size}]        the outside of the cape as an image
GET /providers                            sources with priority digit, capabilities and recent health
GET /metrics                              Prometheus metrics
GET /health
```

Defaults: avatar 64, bust and body 100, pfp/mini/drops 128, 3dpfp and iso types 256.

Query parameters:

- `scale` (0.1-4), `x`, `y` (-2048..2048 px): zoom and move the figure inside the image.
- `model=slim|classic`: override the arm model (body, bust, 3D, mini, drops).
- `view=front|back`, `mirror=left|right`: bust, body, pfp, mini, drops.
- `yaw` (-360..360), `pitch` (-90..90): camera for 3dpfp and iso types.
- `hat`, `jacket`, `sleeves`, `pants`, `lsleeve`, `rsleeve`, `lpants`, `rpants` (`0` hides): bust, body, pfp, 3D, mini, drops. `aa` (off, or 1-4): 3D, mini, drops.
- `priority=213`: provider order by digit (1 Mojang, 2 Ely.by, 3 TLauncher, 4 SKMedix, 5 Drasl, 6 Blessing Skin, 7 LittleSkin); unlisted providers follow as fallbacks.
- `default=404`: 404 for unknown players instead of the bundled Steve skin.

HD skins (128x128, 256x256, ... up to 512x512, as served by LittleSkin and Blessing Skin) are rendered at full detail by avatar, bust, body and the 3D/iso types; pfp, mini and drops are pixel-art styles and sample them down to 64x64. `skin` and `download` return the original texture.

UUID lookups are answered by Mojang, SKMedix, Drasl, Blessing Skin and LittleSkin; Ely.by and TLauncher only know names and are skipped. Offline-mode UUIDs resolve only on SKMedix.

`tid:123` (as the player) serves skin library texture 123 from LittleSkin or Blessing Skin; capes and private textures are 404.

Responses carry `Cache-Control` and `ETag` (304 on match). Limits: 120 requests/min per IP (429), render queue overflow returns 503.

## Configuration

| Variable | Default |
|---|---|
| `PORT` | `8080` |
| `PROVIDERS` (default order) | `mojang,elyby,skmedix,tlauncher,drasl,blessingskin,littleskin` |
| `RATE_LIMIT_PER_MINUTE` (0 = off) | `120` |
| `RENDER_MAX_CONCURRENCY` | CPU count |
| `RENDER_MAX_QUEUE` | 16 x concurrency |
| `DRASL_URL` (base URL of your Drasl instance; Drasl is disabled when unset) | unset |
| `EXTRA_BLESSING_SITES` (up to two more Blessing Skin server URLs, comma separated; priority 8 and 9, added last) | unset |
| `CACHE_DIR` (persistent cache, empty = memory only) | `cache` (`/data/cache` in Docker, a volume) |
| `CACHE_MAX_MB` (oldest entries are deleted above this) | `512` |
| `PROVIDER_STAGGER_MS` (head start before the next source is asked too) | `300` |
| `LOG_FORMAT` (`json` for structured logs) | text |
| `TRUST_PROXY` (use rightmost `X-Forwarded-For`) | `true` |

Lookups: sources are asked in priority order, but the next one is also started after `PROVIDER_STAGGER_MS`, or at once when the previous says "not found". The first source in order that has a skin wins, so the answer is the same as asking one by one, only faster. Results are kept in memory (10 minutes for skins, 2 for misses) and on disk; when every source is down, an older copy on disk is served instead of an error.

## Adding a provider

1. Create `internal/provider/<name>/` with a type implementing `provider.Provider` (`Name`, `ID`, `Fetch`).
2. Call `provider.Register` in its `init()`.
3. Add one blank import to `internal/provider/all/all.go`.

## Adding a skin type

Implement `skintype.Renderer` (an image) or `skintype.Page` (custom response), call `skintype.Register` in `init()`, and add a blank import to `internal/skintype/all/all.go`. The API layer handles size, framing, caching, scheduling and ETags for renderers.

## Credits

The 3D renderer and pfp style are ported from [tinybrickboy/mcskin-api](https://github.com/tinybrickboy/mcskin-api) (MIT). The 3D viewer page loads [skinview3d](https://github.com/bs-community/skinview3d) (MIT). Not affiliated with Mojang, Microsoft or the skin providers.
