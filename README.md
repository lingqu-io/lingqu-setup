<a href="https://lingqu.io/?utm_source=github&amp;utm_medium=readme&amp;utm_campaign=setup">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/banner/zh-dark.svg">
    <img src=".github/banner/zh-light.svg" width="100%" alt="灵渠，可验真的 AI 网关。美国本地自有渠道，Claude、GPT、Gemini 带官方原厂签名，可自行验证。支持 Claude Code、Codex 和 Antigravity CLI。">
  </picture>
</a>

# 灵渠接入向导

[English](README.en.md) · [Русский](README.ru.md)

[灵渠官网](https://lingqu.io/?utm_source=github&utm_medium=readme&utm_campaign=setup) · [模型与定价](https://lingqu.io/models?utm_source=github&utm_medium=readme&utm_campaign=setup) · [套餐](https://lingqu.io/plans?utm_source=github&utm_medium=readme&utm_campaign=setup) · [企业方案](https://lingqu.io/dedicated?utm_source=github&utm_medium=readme&utm_campaign=setup) · [接入指南](https://lingqu.io/guide?utm_source=github&utm_medium=readme&utm_campaign=setup) · [注册账号](https://lingqu.io/register?utm_source=github&utm_medium=readme&utm_campaign=setup)

[灵渠（lingqu.io）](https://lingqu.io/?utm_source=github&utm_medium=readme&utm_campaign=setup)是面向个人开发者与企业团队的**可验真 AI 网关**：美国本地自有渠道，提供官方渠道的 Claude、GPT 与 Gemini，真实美元明码标价、无倍率换算，不收集提示词。

运行下面一条命令，即可自动安装、配置并测通 Claude Code、Codex 和 Antigravity CLI（及对应桌面版）；修改前自动备份，随时可无损还原。

macOS / Linux：

```sh
curl -fsSL https://lingqu.io/setup.sh | sh
```

Windows（PowerShell）：

```powershell
irm https://lingqu.io/setup.ps1 | iex
```

## 为什么选灵渠（lingqu.io）

- **美国本地自有源头渠道**：在美国本地直接向各模型官方开通上游账号和 API Key 并自行维护，不经多层转手；各分组按渠道隔离、互不混流，缺货如实显示。
- **原厂模型，一条命令自行验真**：`Claude (官方)` 0 注入现签（Claude Code 请求不添加系统指令，签名由 Anthropic 当场签发）；`Claude (官方)` 与 `OpenAI (官方)` 保留原厂签发的加密推理块，改动任意一个字符即被上游拒收，可在[接入指南](https://lingqu.io/guide?utm_source=github&utm_medium=readme&utm_campaign=setup)用自有密钥运行公开脚本自行核对。
- **真实美元明码标价，没有倍率**：余额按真实美元计价，[模型与定价](https://lingqu.io/models?utm_source=github&utm_medium=readme&utm_campaign=setup)页标出的每百万 token 单价就是最终扣费价，没有分组倍率或模型倍率；每次请求均可在工作台查看明细并导出 CSV 对账。
- **长上下文缓存持续命中**：完整保留官方提示词缓存折扣，同一会话固定经由同一上游凭据处理；在 Claude Code、Codex 长会话中，重复上下文按缓存价计费。
- **不收集提示词，个人与团队都能用**：服务端不收集、不出售提示词正文。个人用户[注册](https://lingqu.io/register?utm_source=github&utm_medium=readme&utm_campaign=setup)即可按量付费或选购[套餐](https://lingqu.io/plans?utm_source=github&utm_medium=readme&utm_campaign=setup)，支持支付宝、USDT（TRC-20 / TON）与门罗币 XMR 充值；企业团队可按用量洽谈[独立隔离资源与企业方案](https://lingqu.io/dedicated?utm_source=github&utm_medium=readme&utm_campaign=setup)（支持按月付费与开票，付款前请先联系我们）。

## 接入向导做什么

- **免手改、连上即测**：交互式选择模型与权限，自动排查冲突环境变量；写入前列出完整改动清单，确认后用官方客户端实测连通。
- **缺客户端自动安装**：未安装时调用厂商官方安装命令；在中国大陆访问时，Claude Code 和 Codex 自动切换国内 npm 镜像，核对 npm 签名与 SHA-512。
- **不破坏原配置，随时还原**：只修改接入必需字段，保留原有设置、注释和顺序；改前自动备份，`lingqu restore` 或 `lingqu uninstall` 随时恢复。
- **源码公开、逐字节可核对**：安装脚本固定 SHA-256，发布包带 GitHub Actions 构建证明（`gh attestation verify`）并支持本地复现构建；密钥仅存本机，只发往 `api.lingqu.io`。

```
 灵渠接入向导                                                       1/4  选择
 ────────────────────────────────────────────────────────────────────────────
 你想用哪个？
 可多选，各用一把密钥；改前自动备份，随时可还原。

 ❯ ○ Claude   推荐
   ○ Codex    推荐
   ○ Antigravity (Gemini)
   ○ Claude (Kiro)
```

## 怎么用

1. 选你想用的：Claude、Codex 或 Antigravity (Gemini)，可以多选。
2. 粘贴对应分组的密钥。没有密钥就在向导里打开工作台创建，没有账号可以先[注册](https://lingqu.io/register?utm_source=github&utm_medium=readme&utm_campaign=setup)。
3. 选模型和权限。
4. 看一遍要改的内容，确认后写入，再用客户端发一句话测试。

没装客户端时，向导会用厂商自己的安装命令装好。在中国大陆，Claude Code 和 Codex 改从 npm 的国内镜像下载。

也支持桌面版。Codex（在 ChatGPT 桌面版里）和 Antigravity 桌面版与命令行版共用配置，重新打开就生效，不用登录账号。Claude 桌面版需手动导入一次：向导生成导入文件并列出步骤。只装了桌面版时，向导会询问是否同时安装命令行版。向导会自动识别 macOS 和 Windows 上的桌面版，但不会安装它们。

之后随时运行 `lingqu`，可以切换分组、更换模型或密钥、检查配置，或恢复原有配置。界面支持中文、英文和俄文，按 `L` 切换。

| 命令 | 作用 |
|---|---|
| `lingqu` | 打开向导 |
| `lingqu restore` | 恢复到使用灵渠之前的配置 |
| `lingqu update` | 更新向导 |
| `lingqu uninstall` | 恢复配置，再删除向导 |
| `lingqu --plain` | 逐条问答，不用全屏界面，适合读屏软件 |
| `lingqu version` | 显示版本 |
| `lingqu license` | 显示许可协议和第三方组件的声明 |

## 会改哪些文件

| 分组 | 客户端 | 文件 |
|---|---|---|
| Claude (官方)、Claude (Kiro) | Claude Code | `~/.claude/settings.json` |
| Claude (官方)、Claude (Kiro) | Claude 桌面版 | `~/.config/lingqu/claude-desktop.json`，由你在应用里导入 |
| OpenAI (官方) | Codex | `~/.codex/config.toml`，密钥单独存放 |
| Antigravity (官方) | Antigravity CLI | `~/.gemini/config/config.json`、`~/.gemini/antigravity-cli/settings.json` |

- 只改接入需要的几项，其他设置、注释和顺序都保留。
- 接入 Codex 时，向导默认移除 `config.toml` 顶层的 `model` 设置，让 Codex 自己选模型。你指定了模型，向导才会把它写入这一项；再次运行时，默认沿用现在的模型。
- 如果终端启动文件或 Windows 用户环境变量里有会影响新配置的变量，向导会列出来，你同意后才关闭。
- 原文件、改动记录、Codex 的密钥和 Claude 桌面版的导入文件放在 `~/.config/lingqu/`，Windows 是 `%APPDATA%\lingqu`。
- 恢复时，你自己后来改过的设置会保留。如果改的正是向导写过的项，或文件已经删了，原文件的备份也会留下，向导会告诉你位置。
- 已经导入 Claude 桌面版的配置，向导改不了。要停用，在应用的 Developer → Configure Third-Party Inference… 里删除。

## Claude Code 的权限

向导会关闭 Claude Code 的 auto mode，再让你二选一：

- **跳过确认**（推荐）：Claude Code 直接运行命令、修改和删除文件，不再逐个问你。请只在信任的项目里用，并先提交 git。
- **每次询问**：运行命令和改文件前先问你。

以 root 身份运行时，Claude Code 只允许每次询问。Antigravity CLI 设为由你确认。Codex 的确认请求交给你本人，不交给自动审核；你原来设过的 `approval_policy` 和沙盒不变。

## 密钥和网络

- 密钥只保存在你的电脑上，只发给 `api.lingqu.io`。
- 终端里如果设了 `ANTHROPIC_API_KEY`，Claude Code 会把它一起发出去。向导在 Claude Code 的设置里把这一项写成空值。
- 安装脚本从本仓库的 GitHub 发布页下载程序。脚本里写着每个文件的 SHA-256，对不上就不安装。
- 从中国大陆访问时，向导从 npm 的国内镜像下载 Claude Code 和 Codex。那是厂商发布到 npm 的同一份程序，向导核对 npm 的签名和 SHA-512，对不上就不安装。是否来自中国大陆由 `lingqu.io` 按访问线路判断。Antigravity CLI 没有发布到 npm，仍用官方安装命令。
- Claude 桌面版导入后改走灵渠，不再用你登录的 Claude 账号。它第一次用时从 `downloads.claude.ai` 下载组件，在中国大陆可能连不上。
- 打开向导时，它从 `lingqu.io` 读取同一个安装脚本，看有没有新版本。你同意更新，或自己运行 `lingqu update`，才会运行这个脚本；下载和核对的方式与安装时相同。
- 发布页上的程序由本仓库的 GitHub Actions 构建。可以自己核对装好的程序：

  ```sh
  gh attestation verify ~/.local/bin/lingqu --repo lingqu-io/lingqu-setup
  ```

## 更新

有新版本时，向导会问你要不要更新，可以跳过。也可以自己运行：

```sh
lingqu update
```

只更换向导程序，不改你的配置。没有新版本时什么也不做。Windows 上，旧程序会移到临时文件夹，下次更新或卸载时删除。

1.2.0 和更早的版本不会主动询问。1.0.0 版也没有这个命令，重新运行开头的安装命令即可更新。

## 卸载

```sh
lingqu uninstall
```

确认后，向导先恢复到使用灵渠之前的配置，再删除自己。客户端不会卸载。有文件没能恢复时，向导会说明原因，程序也会留下，处理好再运行一次。

Windows 不能删除正在运行的程序，所以程序会移到临时文件夹，向导会告诉你位置，可以随时删掉。

1.0.0 版没有这个命令：先运行 `lingqu restore`，再删除 `~/.local/bin/lingqu`，Windows 上是 `%USERPROFILE%\.local\bin\lingqu.exe`。

安装脚本加进 PATH 的 `~/.local/bin` 会留下，因为客户端自己的安装程序也用这个目录。不需要时，从终端启动文件或 Windows 的用户 Path 里删掉它。

## 从源码构建

需要 `go.mod` 里写的 Go 版本。

```sh
go build -o lingqu .
go test ./...
```

### 核对装好的程序

同一份源码、同一个 Go 版本，编译出的文件逐字节相同，所以可以自己确认装好的程序是由公开的源码编译的。在 macOS、Linux 或 WSL 里运行，把 `1.0.0` 换成 `lingqu version` 显示的版本：

```sh
v=1.0.0
git clone --branch "v$v" https://github.com/lingqu-io/lingqu-setup
cd lingqu-setup
scripts/build.sh "$v" dist
cat dist/checksums.txt
```

再运行 `shasum -a 256 ~/.local/bin/lingqu`（Linux 用 `sha256sum`，Windows 用 `Get-FileHash`），结果应与 `dist/checksums.txt` 里对应你系统的那一行相同。安装脚本里写的也是这些值。Go 版本与 `go.mod` 不同时，结果也会不同。

## 报告安全问题

请通过本仓库的 [Report a vulnerability](https://github.com/lingqu-io/lingqu-setup/security/advisories/new) 私下报告，不要发公开 issue。报告和截图里不要带完整的密钥。

## 说明

本项目只用于接入灵渠。灵渠与 Anthropic、OpenAI、Google 没有隶属关系，Claude Code、Codex 和 Antigravity 是各自公司的产品。

使用中遇到问题，见[接入指南](https://lingqu.io/guide?utm_source=github&utm_medium=readme&utm_campaign=setup)。

## 许可

源码公开，供你查看、编译和核对，但这不是开源软件。你可以用它把自己的客户端接入灵渠，也可以为此自己修改。未经书面许可，不能用它接入其他服务，不能用在与灵渠竞争的产品里，也不能再次发布原版或修改版。完整条款见[许可协议](LICENSE)，第三方组件见 [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt)。
