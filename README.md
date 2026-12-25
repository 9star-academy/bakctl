<div align="center">

<img src="docs/assets/hero-banner.svg" alt="bakctl — 文件、SQLite、PostgreSQL 加密冷备与按日恢复" width="100%">

<p>
  <a href="#安装">安装</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="#云存储与数据库">云存储与数据库</a> ·
  <a href="#恢复与验收">恢复验收</a> ·
  <a href="#配置与排查">配置排查</a> ·
  <a href="#九星学院运维套件">九星套件</a>
</p>

</div>

---

Go 编写，**无第三方 Go 依赖**，支持 Linux 与 macOS（`amd64` / `arm64`）。流式打包压缩与可选 **AES-256-GCM** 端到端加密，支持本地磁盘、AWS S3 与 Cloudflare R2，内置交互式金库菜单与试恢复校验。

| 能力 | 说明 |
| --- | --- |
| **多源安全备份** | 文件、目录（支持 `--exclude` 排除与相对符号链接校验）、SQLite WAL 在线热备、PostgreSQL 导出 |
| **加密与存储** | 流式 gzip 压缩 + 可选 AES-256-GCM 加密；支持本地目录、AWS S3 与 Cloudflare R2，配 `target test` 测通 |
| **可靠恢复与校验** | `run --verify` 自动拉回试恢复校验；`restore` 绝不覆盖已有路径；`recover` 支持无配置独立灾备还原 |
| **交互菜单与脚本化** | `sudo bakctl` 打开中文金库菜单，首页直览各任务状态与加密标识；`list --json` 便于脚本采集 |

<p align="center">
  <img src="docs/assets/preview-cli.svg" alt="bakctl 终端实机示例：存储测通、试恢复校验与任务总览" width="100%">
</p>

> [!NOTE]
> **支持边界**：数据库备份依赖系统 `sqlite3` / `pg_dump`，自动定时依赖 Linux `systemd`。尚未内置 MySQL/MariaDB、WebDAV、zstd 或内置 Webhook 推送——如需失败告警推送，可直接将 `bakctl run <任务名> --verify` 交给 [cronctl](https://github.com/9star-academy/cronctl) 托管调度。

<a id="安装"></a>

## 安装

```bash
curl -fsSL https://raw.githubusercontent.com/9star-academy/bakctl/main/scripts/install.sh | sudo bash
```

安装脚本自动校验 Release 的 `SHA256SUMS` 并原子替换二进制，下载或校验失败不会覆盖已有版本。

<details>
<summary><strong>更多安装方式：指定版本 / 个人目录 / 从源码构建</strong></summary>

```bash
# 指定正式版本安装到 /usr/local/bin
curl -fsSL https://raw.githubusercontent.com/9star-academy/bakctl/v1.1.0/scripts/install.sh -o /tmp/bakctl-install.sh
sudo env BAKCTL_VERSION=v1.1.0 bash /tmp/bakctl-install.sh
bakctl --version

# 安装到个人目录（无需 root）
BAKCTL_INSTALL_DIR="$HOME/.local/bin" bash /tmp/bakctl-install.sh

# 从源码构建（需要 Go 1.24+）
git clone https://github.com/9star-academy/bakctl.git
cd bakctl
go test ./...
go build -o bakctl ./cmd/bakctl
sudo install -m 0755 bakctl /usr/local/bin/bakctl
```

</details>

<a id="快速开始"></a>

## 快速开始

### 方式一：打开终端金库菜单（推荐）

- Linux 服务器（含 systemd 定时）：运行 `sudo bakctl`
- macOS 或普通用户（手动备份）：运行 `bakctl`

首次打开自动引导配置备份源、目标和加密密码，保存后可直接「立即备份并验证」。操作中输入 `/back` 返回首页，`0` 退出。

### 方式二：命令行 3 步完成备份与校验

```bash
# 1. 添加存储目标并实测读写删除权限
sudo bakctl target add local-disk --type local --path /var/backups/bakctl
sudo bakctl target test local-disk

# 2. 创建加密备份任务（目录支持 --exclude 排除大目录/日志）
sudo bakctl add uploads \
  --src /var/www/uploads \
  --to local-disk:uploads \
  --every 'day@03:00' \
  --exclude node_modules \
  --exclude '*.log' \
  --keep 14 \
  --encrypt-key '<请替换为高强度备份密码>'

# 3. 立即备份并拉回试恢复校验，查看状态与恢复
sudo bakctl run uploads --verify
sudo bakctl list          # 支持 --json
sudo bakctl restore uploads --to /var/tmp/uploads-restored
```

> [!TIP]
> 恢复目标 `--to`（兼容别名 `--dest`）必须是**尚不存在的路径**（含空目录或符号链接均拒绝），先在私有临时区解密校验后再发布，绝不覆盖线上文件。

<a id="云存储与数据库"></a>

## 云存储与数据库

<details>
<summary><strong>Cloudflare R2 / AWS S3 云存储配置</strong></summary>

**Cloudflare R2**
```bash
sudo bakctl target add my-r2 \
  --type s3 \
  --endpoint 'https://<account-id>.r2.cloudflarestorage.com' \
  --bucket backups \
  --access-key '<access-key-id>' \
  --secret-key '<secret-access-key>' \
  --region auto
sudo bakctl target test my-r2
```

**AWS S3**
```bash
sudo bakctl target add my-s3 \
  --type s3 \
  --endpoint 'https://s3.ap-southeast-1.amazonaws.com' \
  --bucket '<bucket-name>' \
  --access-key '<access-key-id>' \
  --secret-key '<secret-access-key>' \
  --region ap-southeast-1
sudo bakctl target test my-s3
```

目标存储需允许对象前缀的上传、下载、列举和删除；`--keep 0` 不自动清理旧快照。列表支持分页，清理与恢复严格按当前任务完整前缀匹配（`app` 不会误匹配 `app_db`）。

</details>

<details>
<summary><strong>SQLite（WAL 在线热备）与 PostgreSQL（pg_dump 导出）</strong></summary>

安装客户端工具（Debian/Ubuntu：`sudo apt-get install sqlite3 postgresql-client`）：

**SQLite 在线热备（使用 <code>sqlite3 .backup</code>）**
```bash
sudo bakctl add app-db \
  --src sqlite:///var/lib/myapp/data.db \
  --to my-r2:sqlite \
  --every '6h' --keep 14 \
  --encrypt-key '<备份密码>'
sudo bakctl run app-db --verify
sudo bakctl restore app-db --to /var/tmp/app-restored.db
sudo sqlite3 /var/tmp/app-restored.db 'PRAGMA integrity_check;'
```

**PostgreSQL 导出与隔离库验收**
```bash
sudo bakctl add pg-db \
  --src 'postgres://backup@127.0.0.1:5432/app' \
  --to my-r2:postgres --every 'day@03:00' --keep 14
sudo bakctl run pg-db --verify
sudo bakctl restore pg-db --to /var/tmp/app-restored.sql
sudo cat /var/tmp/app-restored.sql | psql --dbname=restore_test --set=ON_ERROR_STOP=1
```
`pg://` 与 `postgresql://` 均支持；建议使用 `.pgpass` 避免命令行暴露数据库密码。

</details>

<a id="恢复与验收"></a>

## 恢复与验收

```bash
# 查看历史对象键并恢复指定版本
sudo bakctl backups uploads
sudo bakctl restore uploads --backup '<完整对象键>' --to /var/tmp/uploads-restored

# 原机器或配置丢失时，直接从备份文件或 S3/R2 独立恢复
bakctl recover --file '/mnt/backup/<文件名>.bak.gz.enc' --to /var/tmp/restored --key "$BACKUP_PASSWORD"
bakctl recover --bucket backups --object "$BACKUP_OBJECT" \
  --endpoint 'https://<account-id>.r2.cloudflarestorage.com' --region auto \
  --to /var/tmp/restored --key "$BACKUP_PASSWORD"
```

<details>
<summary><strong>独立恢复凭据、v1 旧版兼容与一致性验收说明</strong></summary>

- `recover` 访问 S3/R2 时从环境变量 `AWS_ACCESS_KEY_ID` 和 `AWS_SECRET_ACCESS_KEY` 读取凭据；请保留加密文件的 `.enc` 后缀，未加密备份可省略 `--key`。
- 恢复 v1 旧版无类型头备份时，通过 `--legacy-type file|directory|raw` 显式指定源类型。
- 新格式全程流式处理与私有临时文件落盘，不占用等同数据集大小的内存；普通目录不提供多文件事务快照，请避开将本地目标或 `TMPDIR` 置于备份源内；绝对/循环/越界符号链接会被拒绝。
- **仅看到上传成功不能代替恢复验收**：上线前请核对文件内容/目录权限与符号链接/SQLite `integrity_check`/PG 隔离导入，详见 [验收指南](docs/testing.md)。

</details>

<a id="配置与排查"></a>

## 配置与排查

| 运行方式 | 配置文件（`0600` 权限） | 定时调度支持 |
| --- | --- | --- |
| root / `sudo` | `/etc/bakctl/config.json` | `day@03:00`、`daily`、`30m`、`6h`、`7d` |
| 普通用户 | `~/.config/bakctl/config.json` | 手动运行 |
| 自定义 | `BAKCTL_CONFIG=/abs/path/config.json` | unit 自动记录绝对路径 |

<details>
<summary><strong>systemd 定时排查、任务管理与并发锁规则</strong></summary>

```bash
systemctl list-timers 'bakctl-*'
systemctl status bakctl-uploads.timer
journalctl -u bakctl-uploads.service --since today
sudo bakctl target list
sudo bakctl rm uploads   # 仅删任务配置与 timer，保留已存储的远端备份
```

- 相同配置中的同一任务通过进程锁禁止并发备份/恢复/删除，systemd 使用 `run <任务名> --wait` 等待锁；不同任务可并行。
- 仍被任务引用的 target 禁止删除；重配任务时保持原 target、任务名、前缀与密码即可继续发现并恢复历史备份。
- 若旧配置遗留 `webhook_url` 字段，程序会明确报错提醒移除，不会静默假装发送成功。

</details>

## 九星学院运维套件

| 工具 | 职责 | 核心特点 |
| --- | --- | --- |
| [ShellReady](https://github.com/9star-academy/ShellReady) | 新机终端与 BBR | 一条命令配好 Zsh、Starship、Atuin、zoxide、trzsz 与 BBR |
| [servctl](https://github.com/9star-academy/servctl) | 常驻服务托管 | systemd service、原子回滚、持久化健康探活、环境变量增量管理 |
| **bakctl**（当前） | 加密冷备与恢复 | 文件 / SQLite / PostgreSQL、AES-256-GCM、本地 / S3 / R2、试恢复校验 |
| [cronctl](https://github.com/9star-academy/cronctl) | 定时调度与告警 | systemd timer、同环境试跑、7 次节拍趋势、Bark / TG / 飞书 / 钉钉推送 |

<a id="development"></a>

## 开发与验证

```bash
go test -race -coverprofile=coverage.out ./...
go vet ./...
bash -n scripts/install.sh
```

完整测试记录与部署验收步骤见 [docs/testing.md](docs/testing.md)。

---

基于 [MIT License](LICENSE) 开源 · [下载版本](https://github.com/9star-academy/bakctl/releases) · [反馈问题](https://github.com/9star-academy/bakctl/issues)
