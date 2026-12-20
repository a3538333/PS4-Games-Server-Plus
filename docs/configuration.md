# Configuration reference

For advanced setup and maintenance, start with [EXPERT.md](../EXPERT.md). This page is the complete field reference.

One versioned JSON file stores all runtime configuration. Null values and unknown configuration fields are rejected. Use `-config /absolute/path/config.json` on every CLI command to select it. Additional web accounts are saved in `users.sqlite` under the application data directory. The existing primary administrator remains in the JSON configuration for upgrades and offline password recovery. `config.example.json` is a readable starting point; starting without a file allows all environment seeds. Copying an example with empty fields makes those fields present and therefore prevents their environment seeds from replacing them.

| JSON field | Default / meaning | Environment seed |
| --- | --- | --- |
| `version` | `1`, required supported schema | none |
| `configured` | false; automatically true when administrator credentials are valid | none |
| `listen` | `:8080`, main host:port | `PS4_LISTEN` |
| `download_listen` | empty; optional separate download host:port | `PS4_DOWNLOAD_LISTEN` |
| `public_url` | derived from the web listener at startup; explicit HTTP(S) origin for port forwarding or a reverse proxy | `PS4_PUBLIC_URL` |
| `download_url` | derived from the separate download listener when set; otherwise uses public_url | `PS4_DOWNLOAD_URL` |
| `data_dir` | `~/.ps4-server-data` by default; `/data` in Docker | `PS4_DATA_DIR` |
| `accounts_dir` | Normally omitted. Can point to the existing account database directory when moving media data. | none |
| `background` | empty; server-native PNG/JPEG file | `PS4_BACKGROUND` |
| `rar_dictionary_mib` | Accepted for compatibility with existing configs. 7-Zip manages decoder memory. | `PS4_RAR_DICTIONARY_MIB` |
| `mappings` | `[]`, array of directory mappings | `PS4_MAPPINGS` (JSON array) |
| `scan.startup` | true | `PS4_SCAN_STARTUP` |
| `scan.interval_minutes` | 0; periodic interval, zero disables | `PS4_SCAN_INTERVAL_MINUTES` |
| `admin.username` | `admin` is suggested during setup. Existing configured usernames are preserved. | `PS4_ADMIN_USERNAME` |
| `admin.name` | Display name of the primary administrator, defaults to username. | none |
| `admin.password` | write-only plaintext input, 12–1024 bytes; removed before persistence | `PS4_ADMIN_PASSWORD` |
| `admin.password_hash` | salted PBKDF2-SHA256, 210000 iterations | none |
| `igdb.enabled` | false | `PS4_IGDB_ENABLED` |
| `igdb.client_id` | empty | `PS4_IGDB_CLIENT_ID` |
| `igdb.client_secret` | empty; redacted from API | `PS4_IGDB_CLIENT_SECRET` |
| `igdb.positive_days` | 30 | `PS4_IGDB_POSITIVE_DAYS` |
| `igdb.negative_days` | 7 | `PS4_IGDB_NEGATIVE_DAYS` |
| `igdb.interval_ms` | 300, request spacing | `PS4_IGDB_INTERVAL_MS` |

These are all supported application environment variables. Docker/Make additionally use `PACKAGES_PATH`, `PORT`, `BIND_ADDRESS`, `PUID`, `PGID`, `IMAGE`, `TAG`, `VERSION`, `BUILDER` and `STABLE`; those configure deployment/build tools, not JSON fields. Compose forwards the common seeds explicitly; add any other supported `PS4_*` variable to its `environment` section to use it inside the container.

Environment values **only seed absent JSON keys**. False, zero, empty strings and empty arrays count as present. Seeds are persisted immediately on server startup, `scan` and `init`. Later web edits survive restarts and win over seeds. Explicit seeds are validated even when an existing key wins. Booleans use Go boolean syntax (prefer `true`/`false`); intervals are nonnegative integers. URLs must be HTTP(S) origins without credentials, paths, queries or fragments, and cannot be wildcard hosts. Use externally supplied secrets; the application does not log them. A persisted password hash prevents password environment reseeding. On the first server start, an installation with no administrator credentials initializes `admin` / `admin123`. Explicit credentials and existing password hashes take precedence. An incomplete custom administrator configuration opens the token-protected setup wizard.

Each mapping has `id`, `path`, `enabled`, and optionally a display `name`. An existing `category` chooses the feed address; leaving it out uses `games`. Paths must be absolute. IDs must be unique; IDs and explicitly configured categories match `[A-Za-z0-9][A-Za-z0-9_-]{0,79}`. The web editor generates and preserves the identifier. A recognized SFO type takes precedence. For unrecognized types, the first directory under the mapping root can supply a fallback if its name is `Games`, `DLC`, or `Updates`, case-insensitively. Packages with neither signal are Unknown. Overlaps are resolved in sorted mapping ID order by canonical path. Keep mapping IDs and paths stable for cache reuse. Files are fingerprinted by mapping-relative path, size, modification time and available stat change timestamps. File content is never fully hashed. Package file byte size is a decimal string in feeds. Release uses file modification date in `MM-DD-YYYY` format because portable Go file creation dates are unavailable.

Set `auto_extract` to `true` on a directory mapping to process ZIP, RAR and 7z archives during scans. It defaults to false and requires write access to the mapped folder. The setting applies to enabled subdirectories within that mapping.

Application data includes the following files and directories.

- `library.sqlite`: scanned package metadata, indexed game associations, IGDB cache and overrides. The PS4 feed at `/feeds/<category>` still returns FPKGi JSON over HTTP.
- `users.sqlite`: additional web accounts.
- `covers/<category>/...`: extracted/custom PNG/JPEG covers.
- `covers/igdb/screenshots/<TitleID>/...`: local screenshots, repaired when invalid.
- `exclusions.json`: shared client-side package exclusions; web browsing and feeds keep these packages.

The server imports existing `scan-cache.json`, `metadata-cache.json` and `metadata-overrides.json` into SQLite on first use. Existing application data directories are kept when configured.

Atomic temporary-file replacement protects persistent writes and preserves unchanged timestamps. Configuration is mode 0600 and generated directories 0700 on systems honoring Unix permissions. Use filesystem ACLs on Windows. IGDB secrets must remain usable for API requests and are stored in the protected configuration file. No internal JSON file is exposed by static routing.

The image uses `PS4_CONFIG_PATH=/data/config.json` and `PS4_DATA_DIR=/data`. An explicit `-config` flag takes precedence. Existing containers that still mount a legacy `/config/config.json` use that file until `/data/config.json` exists. Stop the server before copying it into the data directory.

CLI: run `ps4-server` to start the server; `scan [-force]`; `init` (refuses overwrite); `validate` (read-only); `password-reset` (stdin); `health [-url http://host:port]`; `version`; `help`. All accept `-config`. Health defaults to the main listener's loopback address when it binds all interfaces.

The server holds OS-backed writer locks in `<config-file>.lock` and `<data_dir>/.writer.lock`. A concurrent server, scan or password-reset process fails before changing the active configuration/data. Locks are released by the OS after exit, including crashes; their empty sidecar files remain and must not be removed while a writer is running. The data directory and listener addresses are selected at startup. Read-only validate/health commands remain available.

Live mapping edits publish with the next completed scan, preserving existing downloads while a job finishes. On restart, cached entries whose mapping is disabled or points elsewhere are hidden immediately, and subsequent scans update the stored package list. The incremental key remains mapping ID plus relative path; a canonical path hint only deduplicates retained entries when an overlapping mapping becomes unavailable.

Feed links copied from the UI use `/feeds/<category>`, so names such as `admin` do not conflict with application pages. Existing `/<category>` and `/<category>.json` aliases remain available where they do not collide with a page route. Images are limited to 32 MiB and 16 megapixels; screenshots use a 25 MiB download limit. Request spacing and cache/schedule intervals must fit a Go duration; configuration rejects integer values that would overflow.

For FPKGi clients, choose at most 32 sources including games, labels of at most 32 characters, distinct labels ignoring case, and no reserved ps5 label. Individual Game feed URLs can be copied into selected client labels. PS4 Games Installer uses the public server address in **Settings → Servers**. It opens the default `games` feed automatically. Add other categories under the selected server’s advanced settings when using separate feeds.

Windows services: `service install [-config config.json]`, `service start`, `service stop`, `service status`, `service uninstall`. Service commands use an elevated terminal. Installation requires completed setup, captures absolute EXE/config paths and the current working directory, and registers Automatic (Delayed Start) under Local Service. Grant folder access before starting. See [WINDOWS.md](../WINDOWS.md). Running the Windows EXE with no arguments uses its own folder; explicit CLI arguments use the terminal working directory.
