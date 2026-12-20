# PS4 Games Server Plus

[English](README.md) · [GitHub 下载](https://github.com/a3538333/PS4-Games-Server-Plus/releases) · [PS4 客户端 Plus](https://github.com/a3538333/PS4-Games-Installer-Plus)

把 PS4 的 PKG 放在电脑或 NAS 上，由服务端扫描和发布。你可以用浏览器查看游戏库、游戏详情和下载文件，也可以让 PS4 通过局域网订阅游戏库。

要在 **PS4 上浏览和安装游戏**，需要配套使用两个程序。服务端在电脑或 NAS 上扫描和共享 PKG，PS4 上的客户端读取游戏库并将安装包加入队列。只用浏览器浏览和下载时，部署服务端即可。

| 组件 | 下载和安装 |
| --- | --- |
| 电脑或 NAS 上的服务端 | [下载 Server Plus](https://github.com/a3538333/PS4-Games-Server-Plus/releases) · [本机安装](#本机下载安装) · [Docker / 群晖安装](#docker--群晖安装) |
| PS4 上的客户端 | [下载 PS4 客户端 PKG](https://github.com/a3538333/PS4-Games-Installer-Plus/releases/latest) · [从源码打包客户端](https://github.com/a3538333/PS4-Games-Installer-Plus/blob/main/DEVELOPMENT.md#build-on-linux) |

客户端 Plus 成品尚未发布，现在可按开发指南从源码生成 PS4 安装包。

## Plus 增强了什么

- **中英双语网页**，支持封面、搜索、按类型筛选。安装包详情分列展示同一游戏的本体、更新和 DLC，选配 IGDB 可补充简介、截图等资料。
- **账号与权限**，管理员可维护用户、重置其他账号密码，每个账号都可修改自己的密码。网页下载需要登录，技术元数据、扫描进度和日志放在管理员入口。
- **目录扫描**，可添加多个目录，分别启停，支持手动、批量和定时扫描。未变化的 PKG 复用已有扫描记录，失败记录包含路径、原因和次数。关闭的目录会停止对外展示和下载。
- **包类型识别**，优先按 PKG 自身元数据分类。识别不出时，才用库根目录下第一级的 Games、Updates 或 DLC 兜底。
- **自动解压**，内置 7-Zip，无需另装，可处理 ZIP、7z 和常见单卷或分卷 RAR。按目录开启后，只保留 PKG 以及 JSON、SHN、MC4 金手指文件，验证并发布成功后删除源压缩包。中断后复用已校验的输出。
- **持久化数据**，扫描元数据、包之间的关联和 IGDB 缓存存入 SQLite，附加网页账号也保存在 SQLite。Docker 用单个 /data 挂载保存应用数据。

## 界面截图

| 登录页 | 网页游戏库 |
| --- | --- |
| ![简体中文登录](docs/screenshots/login.png) | ![带封面和筛选的游戏库](docs/screenshots/library.png) |
| **安装包详情** | **管理员的安装包目录** |
| ![本体、更新和 DLC](docs/screenshots/game-details.png) | ![目录开关与扫描操作](docs/screenshots/admin.png) |

## 本机下载安装

1. 打开 [GitHub 发布页](https://github.com/a3538333/PS4-Games-Server-Plus/releases)，在 Assets 下载成品。Windows 选 ZIP，Linux 或 macOS 选 tar.gz。Intel / AMD 电脑用 **amd64**，Apple Silicon 或其他 64 位 ARM 设备用 **arm64**。
2. 解压。Windows 双击 **ps4-server.exe**，Linux 或 macOS 在解压目录运行 **./ps4-server**。保持程序运行，在浏览器访问 [http://localhost:8080](http://localhost:8080)。
3. 全新部署用 **admin / admin123** 登录，登录后可在右上角修改密码。
4. 打开 **设置 → 安装包目录**，添加你的 PKG 文件夹并扫描。如果导入失败，在「扫描日志」查看具体原因。

本机应用数据默认放在 **~/.ps4-server-data**。启动配置文件是 **config.json**，可以用 **-config /绝对路径/config.json** 指定其他文件。PKG 不必调整目录结构。想为未知类型加兜底时，可直接在库目录下建 **Games**、**Updates**、**DLC** 三个一级子目录。

## Docker / 群晖安装

1. 从 [GitHub 发布页](https://github.com/a3538333/PS4-Games-Server-Plus/releases) 下载对应架构的 Docker 镜像 tar。群晖如果是 Intel / AMD 处理器就选 amd64，不确定时在 DSM 信息中心查 CPU，或在 SSH 运行 **uname -m**。用容器管理器导入，或执行 **docker load -i <镜像文件.tar>**，镜像名为 **ps4-games-server-plus:local**。
2. 修改 [群晖 Compose 示例](examples/compose.nas.yml) 中的数据路径、游戏路径、局域网地址和 **user**。群晖在 Container Manager 的「项目」上传该文件，Web Station 可以跳过。终端用户可以将其保存为 **compose.yaml** 并运行 **docker compose up -d**。
3. 使用 **15050:8080** 时，容器监听 8080，电脑和 PS4 访问 **http://你的群晖IP:15050**。将 **PS4_PUBLIC_URL** 填为同一个局域网地址。已有 **/data/config.json** 如果设置了 **public_url**，也要更新该值，已保存的配置优先生效。
4. 宿主的数据目录挂到 **/data**，负责保存账号、配置、数据库和封面。游戏目录挂到 **/packages**。启动后在网页登录，把 **/packages** 添加到安装包目录。

只扫描游戏时，**/packages** 可以只读。需要自动解压时，挂载须可写，在对应目录的编辑页开启「扫描时自动解压」。**user** 最好使用下载器创建文件夹时对应的实际 UID/GID，可在群晖 SSH 用 **id 群晖用户名** 查看。程序用户也需要有权写入 **/data**。

解压失败或缺卷时会保留原压缩包。大型 RAR 字典可能需要较多内存，以实际 7-Zip 日志为准。

### 从源码构建 Docker 镜像

~~~sh
git clone https://github.com/a3538333/PS4-Games-Server-Plus.git
cd PS4-Games-Server-Plus
docker build -t ps4-games-server-plus:local .
~~~

构建好后仍用上面的 Compose 启动。

## 接入 PS4 客户端

1. 启动服务端并完成 PKG 目录扫描。用管理员账号登录网页游戏库，展开 **连接 PS4**，复制 **服务器地址**。如果旧版服务端显示的是游戏订阅链接，可以填写服务端局域网地址和端口，也可以复制完整链接。
2. 下载 [Installer Plus 客户端 PKG](https://github.com/a3538333/PS4-Games-Installer-Plus/releases/latest)，并安装到能运行自制程序的 PS4。在客户端打开 **设置 → 服务器**，添加名称和复制的地址，例如 `http://192.168.1.20:15050`。
3. 选择 **测试连接**，保存服务器，在列表按 × 选中要使用的服务器，再按 **OPTIONS** 保存并应用。回到「游戏库」浏览。使用 PS4 能访问的局域网 IP 和端口。

## 打包及 GitHub 发布

在仓库运行 **make build** 可构建内置 7-Zip 的程序，运行 **make release VERSION=1.0.0** 可打包 Windows、macOS、Linux 的 amd64 / arm64 成品。

推送像 **v1.0.0** 这样的版本标签会触发 [GitHub Actions 发布流程](.github/workflows/release.yml)。测试和打包通过后，会把原生压缩包、两种架构的 Docker 镜像 tar、Compose 示例及 SHA-256 校验文件放进 GitHub Release 草稿，供维护者检查和发布。

[配置项说明](docs/configuration.md) · [开发和发布说明](DEVELOPER.md) · [Windows 指南](WINDOWS.md) · [许可证](LICENSE)

## 原作者与致谢

服务端基于 [e1z0 的原版 PS4 Games Server](https://github.com/e1z0/PS4-Games-Server)。配套客户端基于 [e1z0 的原版 PS4 Games Installer](https://github.com/e1z0/PS4-Games-Installer)。其余组件和许可证见 [第三方声明](THIRD_PARTY_NOTICES.md)。
