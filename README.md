# PS4 Games Server Plus

[简体中文](README.zh-CN.md) · [Downloads](https://github.com/a3538333/PS4-Games-Server-Plus/releases) · [PS4 companion app](https://github.com/a3538333/PS4-Games-Installer-Plus)

Keep your PS4 PKG files on a PC or NAS. Browse and download them from the web library, or connect PS4 Games Installer Plus to your server over the LAN.

To browse and install packages **on your PS4**, set up both components. The server scans and shares your PKG library from a PC or NAS. The companion app on the PS4 reads that library and queues packages for installation. For browser-only use, the server works by itself.

| Component | Get started |
| --- | --- |
| Server for PC or NAS | [Download Server Plus](https://github.com/a3538333/PS4-Games-Server-Plus/releases) · [PC setup](#run-on-a-pc) · [Docker and Synology setup](#run-with-docker-or-synology-container-manager) |
| Companion app for PS4 | [Download the PS4 client PKG](https://github.com/a3538333/PS4-Games-Installer-Plus/releases/latest) · [Build the PS4 app from source](https://github.com/a3538333/PS4-Games-Installer-Plus/blob/main/DEVELOPMENT.md#build-on-linux) |

The PS4 app has no Plus release package yet. To use it now, follow the source build guide.

## What Plus adds

- **Web library in English and Simplified Chinese** with covers, search, package-type filters and detail pages that group related base games, updates and DLC. Optional IGDB data adds descriptions and screenshots.
- **Administrator and regular accounts** with password changes and administrator password resets. Web downloads require sign-in. Technical PKG metadata and scan activity are available in administrator views.
- **Folder-based scanning** with individual switches, manual and batch scans, scheduling, progress and failure history. Disabled folders are hidden from the library and downloads. Classification uses PKG metadata first, then the first-level folder name Games, Updates or DLC if applicable.
- **Optional archive import** with bundled 7-Zip. ZIP, 7z and supported single or multipart RAR files can be extracted during scanning. The importer keeps PKG and JSON, SHN and MC4 cheat files, checkpoints verified outputs, and deletes the source archives after successful verification and publication.
- **Persistent application data** with SQLite for scan records, package relationships, IGDB data and additional accounts. Native packages include 7-Zip. Docker keeps its files under a single /data mount.

## Screenshots

| Sign-in | Game library |
| --- | --- |
| ![Sign-in](docs/screenshots/login.png) | ![Library and covers](docs/screenshots/library.png) |
| **Related packages** | **Administrator package folders** |
| ![Base game, updates and DLC](docs/screenshots/game-details.png) | ![Folder switches and scan actions](docs/screenshots/admin.png) |

## Run on a PC

1. Open [Releases](https://github.com/a3538333/PS4-Games-Server-Plus/releases). Download the ZIP for Windows or the tar.gz for macOS or Linux. Choose **amd64** for Intel and AMD or **arm64** for Apple Silicon and other 64-bit ARM systems.
2. Unpack it and run **ps4-server.exe** on Windows or **./ps4-server** on Linux or macOS. Keep it running and open [http://localhost:8080](http://localhost:8080).
3. On a fresh install, sign in with **admin / admin123**. Use the account menu if you want to change the password.
4. Open **Settings → Package folders**, add the folder that holds your PKGs, and scan it. Check **Scan logs** if an import fails.

Application data defaults to **~/.ps4-server-data**. Startup options are read from **config.json**. Pass **-config /absolute/path/config.json** to use another file. Loose PKGs work in any folder layout. If you want folder-based classification for packages with unknown metadata, place them in **Games**, **Updates** or **DLC** directly beneath the configured library root.

## Run with Docker or Synology Container Manager

1. Get the **Docker image tar** for your CPU from [Releases](https://github.com/a3538333/PS4-Games-Server-Plus/releases). For Intel/AMD Synology models, choose amd64. Import it through your container manager or run **docker load -i <image-file.tar>**. The imported image is **ps4-games-server-plus:local**.
2. Save and adapt the [NAS Compose example](examples/compose.nas.yml). Set the host directories, LAN IP and **user** for your own system. For Synology, create a **Project** with this file. You can skip the Web Station portal.
3. Start the project or run **docker compose up -d** in the Compose directory. With **15050:8080**, browse to **http://your-nas-ip:15050**. Set **PS4_PUBLIC_URL** to that LAN URL so the generated PS4 links use the mapped port. If **/data/config.json** already sets **public_url**, update it there too.
4. Mount persistent application data at **/data** and the library at **/packages**. Add **/packages** in the server's web settings. The running UID/GID must be able to write to **/data**.

Only scanning loose PKGs works with a read-only package mount. To use automatic extraction, give the container's user write access to the package directories and enable **Automatically extract archives during scans** on the folder. Source archives remain in place if extraction or verification fails. Large RAR dictionaries can require more container memory.

To build an image yourself:

~~~sh
git clone https://github.com/a3538333/PS4-Games-Server-Plus.git
cd PS4-Games-Server-Plus
docker build -t ps4-games-server-plus:local .
~~~

## Connect a PS4

1. Start the server and scan your PKG folder. Sign in to the web library as an administrator, expand **Connect PS4** and copy the **Server address**. If your server build displays a Games feed link, use the server’s LAN host and port or copy that full link.
2. Download the [Installer Plus PKG](https://github.com/a3538333/PS4-Games-Installer-Plus/releases/latest) and install it on your homebrew-enabled PS4. In the app, open **Settings → Servers**, add a name and the copied address, for example `http://192.168.1.20:15050`.
3. Choose **Test connection**, then **Save server**. In the server list, use Cross to select the server and press **OPTIONS** to save and apply. Open **Game library** to browse the catalog. Use the server's LAN IP and exposed port so the PS4 can reach both the feed and the PKG links it contains.

[Configuration reference](docs/configuration.md)

## Build and release

Use **make build** for a local executable or **make release VERSION=1.0.0** to package Windows, macOS and Linux for both supported architectures. The [GitHub release workflow](.github/workflows/release.yml) builds native archives and amd64/arm64 Docker images after a version tag such as **v1.0.0** is pushed. It attaches the binaries, Docker tars, Compose example and checksums to a draft release for review.

[Development](DEVELOPER.md) · [Windows guide](WINDOWS.md) · [Configuration](docs/configuration.md) · [License](LICENSE)

## Upstream and credits

Based on [e1z0's original PS4 Games Server](https://github.com/e1z0/PS4-Games-Server). The companion app is based on [e1z0's PS4 Games Installer](https://github.com/e1z0/PS4-Games-Installer). See [third-party notices](THIRD_PARTY_NOTICES.md) for dependencies and licenses.
