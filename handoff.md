# Handoff

> 最后更新：2026-12-09（新任 orchestrator 会话）。接手者请先读本文件，再看 `AGENTS.md` 与 `docs/`。

## 1. 项目是什么

`jkv`（Java Kit Version）：中国网络友好、跨平台（六平台原生二进制）的 Java 生态工具版本管理器，Go 实现，单文件 CLI。对标 SDKMAN!（bash 生态、无 Windows）、mise（Rust、通用）、jabba（JDK only）——jkv 的差异化是：**签名数据目录 + 国内镜像 + 原生 Windows 支持**三者的唯一交集。

- 客户端仓库：`github.com/fishandsheep/jkv`（本仓库）
- 数据仓库：`github.com/fishandsheep/jkv-catalog`（本地 `~/code/jkv-catalog`）：声明式版本数据 + Ed25519 签名快照 + 撤销 + 每周自动发现（周一 03:17 Asia/Shanghai 自动 PR、CI 通过自动合并、自动签名发布）

### 当前发布

v0.0.3（已发布）。Catalog 已发布 sequence 19（2026-11-15），CNB/GitHub 双端点均可达（已验证）。

### 质量基建（已就位，勿回退）

CI（`.github/workflows/ci.yml`）：gofmt、vet、staticcheck、govulncheck、actionlint、shellcheck、四包覆盖率下限（cmd 60 / catalog 70 / store 70 / selfmanage 70）、fish+zsh+bash 运行时冒烟、PSScriptAnalyzer、六平台交叉编译。Release 流水线注入信任密钥（ldflags）并出 SBOM/attestation。

## 2. 本次（2026-12-09）完成的工作

### A. Catalog 通用工具支持（README 路线图 #2，旗舰缺口，已完成）

此前客户端把 8 个内置工具硬编码在 6 处：`homeVars`、`catalog.IsCandidate`（`.jkvrc`、completion、clean）、`catalog.Candidates`（current、completion、list 回退）。Catalog 新增工具可安装但**无法激活**（`use kotlin` 会输出坏的 `export =` 行）、无法补全、`.jkvrc` 拒收。`home_env` 字段在 `internal/catalog` 解析校验但从未被使用。

实现（`cmd/jkv/runtime_catalog.go`）：`loadRuntimeCatalog` 离线解析「内置表 + 可信快照」合并的候选注册表（只读本机可信缓存并验签，不触网；快照不可用时行为与旧版完全一致）。快照的 `home_env` 优先于内置映射（签名 Catalog 是权威）。接入点：`printEnv`/`printClearEnv`（激活）、`readEnvFile`（`.jkvrc`）、`cmdCurrent`、completion、`cmdClean`。防篡改：快照字节被改则整体回退内置表（有测试覆盖）。

配套：`jkv-catalog` 仓库已加上全部 8 个工具的 `home_env`（含 `assemble.go` 修复——**关键发现**：每周自动发现会用 `initialCandidates` 重新生成 `catalog-input.json`，原本会剥掉手加的 `home_env`；现已进生成表并有回归测试 `TestAssembleWithKeepsCandidateHomeEnv`）。**该仓库的改动未提交，等维护者审查后走 Publish catalog 工作流发布。**

### B. 新命令与 UX（对标 mise/SDKMAN 的最高价值差距）

- `jkv exec [工具 [版本]] -- <命令>`：hookless 环境注入，退出码传播（`childExitError`；信号映射 128+N，`commands_exec_signal_unix.go` 提取信号号）。**可执行文件按子进程 PATH 解析**（临时换 PATH 复用 `exec.LookPath`，Windows PATHEXT 兼容），所以 jkv 管理的工具不在父 PATH 上也能直接调用——这是冒烟测试一度掩盖的真 bug（review 抓到），已有回归测试。
- `jkv init <shell> --auto-env`（bash/zsh/fish）：进目录自动应用 `.jkvrc`、离开恢复默认；坏条目跳过不阻塞其余工具。已与 starship/zoxide 等真实 shell 配置共存验证（PROMPT_COMMAND 数组追加正确）。
- `jkv env apply --file <路径>`：兼容 `.sdkmanrc` 等 key=value 文件，降低迁移门槛。
- 激活语义分两级：`use`/`default --shell` 单工具严格失败；`env defaults`/`apply` 多工具按条目跳过并 stderr 警告（auto-env 的 2>/dev/null 下即静默）——文档描述与实现一致。

三个特性都过了真实 shell 端到端冒烟（bash 5.3 / zsh 5.9 / fish 4.9，本机已装），并进入 CI 冒烟。注意：**本地跑冒烟必须用 `--norc --noprofile` / `zsh -f` / `fish --no-config`**，本机 shell 配置里的 jkv 函数会遮蔽被测二进制（已踩过两次）。

### C. 生产细节

缓存命中安装改硬链接暂存（省一次整包拷贝）；User-Agent 带真实版本；缺信任密钥的可操作报错（`trustRootMissingMessage` 常量，两处复用）；`internal/catalog` 预编译正则；`env apply` 缺文件给出 exit 3 + 指引；修复 `docs/catalog.md` 死链。

### 评审轮（2026-12-09，Standards+Spec 双轴独立评审）修复项

- exec 默认版本形式 `exec java -- cmd` 永远失败（want 未取 defaults）→ 修复 + 回归测试。
- exec 解析不到子进程 PATH 里的受管工具 → 子进程 PATH 解析 + 回归测试。
- printEnv 一条坏条目阻塞全部 → 分级 strict/lenient + 回归测试。
- exec 信号退出码压成 1 → 128+N。
- `exec` 帮助文本 `[--]` 形式未实现 → 从帮助移除（`-- mvn -v` 无工具形式本就支持）。
- 错误文本匹配改 `errors.Is(exec.ErrNotFound)`（六平台可移植）。
- runtimeCatalog 成员资格与可激活性分离（`known` vs `homeEnvs`）：无 home_env 的快照工具可列/装/校验，仅激活时报清晰错误。
- init 帮助补 `--auto-env`。

### 验证状态（最终）

gofmt/vet/staticcheck/actionlint 全绿；`go test -short ./...` 与 `go test ./...` 全绿；覆盖率 cmd 76.9 / catalog 76.2 / store 74.1 / selfmanage 73.5（全部高于 CI 下限 60/70/70/70）；六平台交叉编译通过；三 shell 冒烟 + 全命令面 CLI 冒烟通过。已提交：`5c04abd`（通用候选 + exec + auto-env）、排序防御 fix、`handoff.md`。

### 已知取舍（记录在案）

- completion/use/env 每次进程内验签 + 解析可信快照（真实目录约 50ms 级），换来本地文件防篡改；目录显著增长后可改为「落盘时验签 + 读取时校验存取哈希」。
- `execEnv` 生成的子进程 PATH 可能含重复前缀（bash 语义无害，fish 自动去重）。
- `jkv-catalog` 的 `home_env` 数据改动未提交，发布依赖维护者签名环境。

## 3. 待维护者决策（阻塞项）

1. **信任根进源码**：`go install`/源码构建因无编译期信任密钥不可用（报错已改为可操作指引）。密钥值在 GitHub Actions repo variables（`CATALOG_KEY_ID`、`CATALOG_ED25519_PUBLIC_KEY_BASE64`，API 未认证读不到）。**公开公钥无安全风险**（release 二进制已内置同一值）；拿到值后注入 `cmd/jkv/main.go` 的 `catalogKeyID`/`catalogPublicKeyBase64` 默认值即可，env 覆盖路径不变。
2. **发布 jkv-catalog sequence 24**：`~/code/jkv-catalog` 本地已就绪（home_env + newest-first 排序 + checksum 1115/1352 + 发布链修复），推送合并到 main 即触发 publish（或手动 dispatch）。**注意该仓库有一个并行 orchestrator 会话在工作**（详见 §3.5）。
3. **发版**：本仓库合入后按 `docs/release.md` 出 v0.0.4；`CHANGELOG.md` Unreleased 已写好。
4. **CHANGELOG 增补**：latest/prefix 数值取新修复应并入 v0.0.4 说明（fix 条目已在提交信息中）。
5. **并行会话协调**（2026-12-09 发现）：jkv-catalog 有另一个 orchestrator 会话在跑——它做了 catalog 审计并修复了 P0 发布链断裂（11-15 起用户一直收 seq 19）、**严重排序 bug（live catalog 让 `install java` 装 Java 8）**、checksum 收割、liveness 检查；它提交并推送了 origin 的 #41–43 数据刷新，其未提交残余被本会话的 commit 收拢（`bf89a72`，两股工作已验证合一且全绿）。会话仍活跃（工作区持续变化）——**接手者在该仓库动手前先 `git status`/`git log` 确认没有并发写入**。

## 3.5 客户端兼容性影响（catalog 排序修复的客户端侧）

jkv-catalog seq ≤23 的快照按字符串排序，temurin 首个 release 是 8u512b09——live catalog（seq 19）直到今天都让 `install java` 装 Java 8。客户端已在 `selectRelease` 防御：latest/前缀选择取数值最高版本（java 优先 Temurin），旧可信缓存用户也正确。`list` 展示仍保持 catalog 顺序（契约不变）。

## 4. 路线图（按用户价值排序，源自 2026-12 竞品调研）

竞品事实速览：SDKMAN! ~79 个工具但无原生 Windows、元数据无签名（2026-05 有 eval 注入 advisory GHSA-jh7h-4x3r-f89r）、启动联网健康检查拖慢；mise 原生 Windows（x64+arm64）、`mise exec`、目录自动切换、自带 java vendor 目录（**无 BiSheng**）；jabba 社区 fork 健在但 JDK-only；Gradle toolchains 自动发现 SDKMAN!/jabba/asdf/IntelliJ 但**不认识 jkv**。jkv 已独占：签名不可变目录+撤销+防回滚、BiSheng/Dragonwell、国内镜像、原生 Windows arm64、下架版本继续可用。

1. **Gradle/Maven toolchains 集成**：`doctor` 输出 `org.gradle.java.installations.paths` 指引、生成 `~/.m2/toolchains.xml`、向 Gradle 上游提 PR 把 `~/.jkv/candidates` 加入自动发现（布局与 SDKMAN 类似，补丁很小）。
2. **包管理器分发**：Scoop manifest（Windows 是 jkv 最强平台）、winget、Homebrew。
3. **Catalog 扩容**：Kotlin、Scala、mvnd、JBang（均有国内可达源）——通用工具支持已就绪，纯数据工作。
4. **`jkv link`**：注册外部 JDK（jabba/SDKMAN/mise 都有），同时喂给 #1 的 toolchains 发现。
5. **离线安装**：`--from-archive` / 从下载缓存重装（断网/内网场景，现有缓存机制的自然延伸）。
6. **`--require-checksum` 对 core 工具默认开启**（等 catalog checksum 覆盖率达标）。
7. 自身发布链对齐 mise：签名 checksum / Sigstore attestation（已有 SBOM）。
8. **启动延迟预算**：hook 零网络，可在 CI 里做毫秒级断言并写进 README（SDKMAN 官方文档承认联网健康检查拖慢）。

技术债（小）：`execEnv` 在 PATH 上重复前缀无去重（bash 语义无害）；completion 顶层候补不含 `doctor` 已含；`download()` 测试包装器仍在；`doctor` installed 计数硬编码 3 个 core 工具。

## 5. 关键设计事实（改动前必读）

- **签名 Catalog 是唯一版本来源**（v0.0.3 起）。客户端永不信任未验签数据；可信缓存 `cache/trusted-catalog.json` 是安全状态，`clean` 永不清它；sequence 只前进，同 sequence 不同字节拒绝。
- 信任决策在 `cmd/jkv/catalog_trust.go`（`loadSignedSnapshot`/`verifiedTrustedSnapshot`/`saveFetchedCatalog`）；网络回退只允许传输层错误（`catalog.DownloadError`），验签/格式错误绝不换端点重试。
- 安装/使用语义：安全解压（路径/链接/资源上限）、不覆盖已有安装、`repair` 原子替换、macOS java `Contents/Home`。
- 退出码是类型化错误（`errors.go`），禁止字符串匹配。
- 用户可见文案用中文「工具」术语；`catalog` 一词仅指数据仓库。
- 测试：`go test ./...` 离线可跑；快照 fixture 在 `internal/catalog/testdata/`；运行时目录测试用 `store.New(t.TempDir())`。

## 6. 快速上手（新接手者）

```sh
go build ./cmd/jkv && go test -short ./...   # 必绿
go run ./cmd/jkv --help
JKV_DIR=/tmp/opencode/jkv-dev ./jkv list     # 源码构建无信任密钥时走内置表回退
```
