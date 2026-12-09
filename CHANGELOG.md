# Changelog

本项目遵循 [Semantic Versioning](https://semver.org/)。

## Unreleased

后续版本变更将在此记录。

## v0.0.5（2026-12-09）

### Added

- **校验和支持 sha256|sha512 双算法**：客户端按快照声明的 `algorithm` 选择流式哈希（`checksum_algorithm` 进入 JSON 输出）；上游只有 SHA-512 的来源（如 Apache 官方 `.sha512`）从此可以接入目录。未知算法仍拒绝快照——配合目录端 `min_client_version` 协调发布。缓存元数据新增 `digest`/`digest_algorithm` 字段并向后兼容读取旧 `sha256` 条目。

后续版本变更将在此记录。

## v0.0.4（2026-12-09）

### Added

- **Catalog 通用工具支持**：候选工具集合改为「内置表 + 本机可信签名 Catalog 快照」合并解析。Catalog 数据 PR 新增兼容工具后，`install`、`use`、`default`、`env`、`current`、补全、`.jkvrc` 校验和 `clean` 即生效，无需升级 jkv。激活变量使用快照声明的 `home_env`（优先于内置映射），未声明 `home_env` 的非内置工具会明确报错，而不是输出无效 shell 命令。
- 新增 `jkv exec [工具 [版本]] -- <命令>`：以 jkv 管理的环境（`*_HOME`、`JKV_CURRENT_*`、`PATH`）运行单条命令，无需 shell hook；子命令退出码原样传播。适合脚本、IDE 运行配置和 CI。
- 新增 `jkv init <shell> --auto-env`（bash/zsh/fish）：进入含 `.jkvrc` 的目录自动应用项目版本，离开时恢复默认版本；未安装的条目被跳过且不影响其他工具（手动 apply 输出跳过警告，auto-env 下静默）。PowerShell 暂不支持并明确报错。
- `jkv env apply --file <路径>`：应用其他 key=value 版本文件（如 SDKMAN! 迁移的 `.sdkmanrc`）。
- CI 冒烟覆盖三 shell 的 `--auto-env` 与 `jkv exec`。

### Changed

- **信任根内置于所有构建**（含 `go install`/源码构建）：源码构建与官方发布二进制行为一致，可直接验证签名 Catalog；`JKV_CATALOG_KEY_ID`/`JKV_CATALOG_PUBLIC_KEY` 环境变量仍可覆盖，显式置空表示禁用。
- 缓存命中安装改为硬链接暂存（失败回退复制），不再重复拷贝整个安装包。
- 下载 User-Agent 携带真实版本号（此前固定 `jkv/0.2`）。
- 「签名 catalog 未配置可信公钥」错误提示给出可操作指引（仅出现在信任变量被显式置空或包含无效公钥时）。
- `internal/catalog` 版本比较与稳定版判断的预编译正则，避免每次调用重新编译。

### Fixed

- `install <工具>`（省略版本）与前缀选择改为取数值最高版本（java 优先 Temurin）：Catalog sequence ≤23 的快照按字符串排序，live catalog 曾让 `install java` 解析到 Temurin 8。旧可信缓存用户在 Catalog 修复发布前也保持正确。
- `jkv exec` 可执行文件按 jkv 注入的子进程 PATH 解析，jkv 管理的工具不在父 PATH 上也可直接调用。
- `jkv exec java -- <命令>`（省略版本）正确回退默认版本；信号终止的子命令以 128+N 退出码传播。
- `env apply` 遇到未安装条目跳过并警告，不再阻塞其余工具。
- `docs/catalog.md` 移除指向不存在文档的链接，改指 jkv-catalog 的 schema 与维护指南。

## v0.0.3

### Breaking

- 移除内置镜像抓取 provider 与 `JKV_LEGACY_PROVIDER`、`JKV_EXPERIMENTAL_CATALOG` 环境变量；签名 Catalog 成为唯一版本来源。源码构建无编译期信任密钥，`list <工具>`/`install` 需配置 `JKV_CATALOG_KEY_ID` 与 `JKV_CATALOG_PUBLIC_KEY`。
- `jkv clean` 的 `catalog` 类型移除；裸 `jkv clean` 清理下载缓存并顺带清理旧版遗留的每工具缓存，可信 Catalog 状态（`cache/trusted-catalog.json`）不再被清理（此前裸清理会将其删除）。
- `jkv doctor --json` 移除 `catalog` 字段（遗留 per-工具缓存检查）；`catalog_trust` 保留。

### Changed

- 用户可见文案统一使用「工具」，不再暴露 "candidate" 术语；任一命令支持 `-h`/`--help` 单项用法。
- `list <工具>` 默认精简为 `VERSION/STATUS/AVAILABLE` 三列，`--verbose` 追加 `TIER/INTEGRITY/SOURCE`；`--json` 输出不变。
- `install` 版本前缀命中多个发行商时固定优先 Temurin，与省略版本时的选择一致；`21-dragonwell` 等显式后缀行为不变。
- `env clear` 现在输出真正的撤销命令（unset 各 `*_HOME` 与 `JKV_CURRENT_*`、从 `PATH` 移除 jkv 管理目录；保留 `JKV_DIR`），此前与不带参数的 `env` 行为重复。
- `mirror maven` 不带 `--apply` 不再预写 `settings-jkv.xml`，与 gradle 一致：预览只打印内容与目标路径，`--apply` 才落盘。
- 退出码改为类型化错误判定（usage/notFound/state/integrity + store 哨兵），不再依赖错误文本匹配；退出码表不变。
- `install.sh` 与 `install.ps1` 支持 `--help`/`-Help` 查看安装器用法；未知选项错误提示帮助入口。

### Removed

- 删除每日 `mirror-health` 工作流；provider 镜像健康检查按路线图归 jkv-catalog 仓库负责。

## v0.0.2

### Added

- 新增 `jkv self update`（`jkv s up`）和 `jkv self uninstall`（`jkv s rm`）。
- 安装器写入 schema v1 所有权收据；普通卸载保留 candidates、默认值、配置和缓存，`--purge` 提供确认与危险路径保护。
- `list` 合并 Catalog 与本地安装；Catalog 已下架的 Java、Spring Boot 和其他 candidate 版本仍可见、可切换。
- `list --json` 新增 `in_catalog`；仅本地版本使用 `availability_status="installed-only"`。

### Security

- 自身更新只管理 `$JKV_DIR/bin/jkv[.exe]`，拒绝开发版、非受管路径和版本回滚。
- CNB 发现失败后回退 GitHub Latest；CNB 资产传输失败后回退同 tag GitHub。严格校验资产名和 SHA-256，校验失败不回退、不替换。
- 自身卸载在任何删除前验证所有受管 profile block；重复、残缺或跨 `JKV_DIR` block 会终止。purge 永不接受 root、HOME 或 HOME 祖先目录。

### Upgrade

`v0.0.1` 用户需先运行一次 `v0.0.2` 安装器，写入所有权收据。之后可使用 `jkv self update`。

### Representative output

```text
$ jkv version
jkv v0.0.2

$ jkv s up
jkv 已是最新版: v0.0.2

$ jkv list springboot
本地安装
----------------------------------------------------------------------------------------------------
VERSION                          STATUS      TIER     INTEGRITY   AVAILABLE  SOURCE
2.7.18                           installed   local    unknown     -          local
```

## v0.0.1

重置 jkv 发布基线，发布首个 `jkv (Java Kit Version)` 版本。

### Added

- 将 jkv 定位为 Java 生态及开发者工具版本管理器，覆盖 Java、Maven、Gradle、Ant、Groovy、JMeter、Tomcat 和 Spring Boot CLI。
- GitHub 与 CNB 使用同一套六平台二进制、安装器、校验文件、SPDX SBOM 和 provenance 资产。
- 正式发布版本内置 Catalog 信任根，并消费 `catalog-v1-000004` 签名 Snapshot。

### Representative output

```text
$ jkv version
jkv v0.0.1
```

## v0.2.0-beta.1（历史）

### Added

- Apache-2.0 许可证与正式项目治理文档。
- Fish shell 支持。
- JSON、quiet、verbose 基础选项与 `doctor`、`repair` 命令。
- 严格 checksum 模式、缓存 dry-run、下载续传和重试。
- 国内优先、GitHub fallback 的 `jkv` 自身安装链路。

### Changed

- Go module 使用完整 GitHub 路径。
- 安装器使用可升级 managed profile block，并写入实际安装目录。
- 安装和本地状态变更增加并发保护。
- Release 增加 SPDX SBOM、artifact attestation 和固定 Action commit。

### Security

- 加强 ZIP/TAR 路径、链接、特殊文件与展开资源限制。
- `.jkvrc` 拒绝路径型版本值。
- checksum 失败不再尝试其他来源。

### Known issues

- Beta 仍需 10 名以上非作者完成真实六平台种子测试；CI 结果不能替代用户验证。
- Dragonwell、BiSheng 与其他 beta provider 的制品平台覆盖不完整，镜像目录变化可能短期影响发现。
- 多数第三方镜像未提供同源 checksum；需要强完整性保证时使用严格模式。

### Upgrade

`v0.1.0` 用户可直接覆盖安装 jkv 二进制。安装器会把旧的单行 `# jkv init` 配置迁移为受管 block；candidates、下载缓存和默认版本保留。卸载默认也保留这些数据。

### Representative output

```text
$ jkv version
jkv v0.2.0-beta.1

$ jkv list
CANDIDATE    说明                                 国内源                 平台
java         JDK：Temurin、Alibaba Dragonwell…   清华 / 阿里 OSS / 华为云 按发行商
```

## v0.1.0

- 首个原生六平台 Release。
