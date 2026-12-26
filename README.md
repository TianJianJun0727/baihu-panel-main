# 白虎面板 · 单机版

基于 [engigu/baihu-panel](https://github.com/engigu/baihu-panel) 的 Go 单机分支。所有任务仅在本机运行，移除了 AI/MCP、应用安装、远程执行和互联管理。

在「任务管理」中创建脚本任务，选择定时、Webhook 或服务启动触发。Webhook 支持延迟 0 到 86400 秒，详见[任务配置和调用示例](docs/guide/tasks.md)。在「环境变量」中管理普通变量和加密变量。

## 多人使用

在「系统设置 → 账号管理」新建账号。成员共享脚本、任务和环境变量，账号之间没有文件系统隔离。

| 角色 | 可用功能 |
| --- | --- |
| 管理员 | 全部功能，包括成员管理、系统设置、终端、备份和操作日志 |
| 操作员 | 管理任务、脚本、环境变量和标签，运行任务并查看执行日志 |
| 只读用户 | 查看任务概况和执行日志，不能修改或启动任务 |

请只向可信成员授予操作员权限。脚本以面板进程的权限运行，可以访问本机文件和密钥。只读用户也能看到脚本输出，请避免记录敏感信息。

成员可以修改自己的密码、启用两步验证并绑定管理员已配置的 OIDC 或 OAuth2 服务。绑定后使用第三方身份登录会沿用本地角色。修改角色、重置密码或停用账号会让旧会话在下次请求时失效。停用账号不会停止共享任务。

在「任务管理」中使用「标签管理」整理标签，或通过「新建订阅」从 Git 仓库或单文件链接更新脚本。请只订阅可信来源。

## 项目来由

多少和青龙面板有点关系，我自己也是青龙面板的使用者，但是现在的青龙面板性能我觉得有点难以接受。以我自己的使用（`机器1C2G`）为例，一个`python`的`requests`脚本每隔`30s`执行一次，有时候cpu执行的时候能跳变到`50%`以上。可以看看下面gif图片（如果不动，点击图片查看）

![qinglong.gif](https://f.pz.al/pzal/2025/12/24/2d245b0a77f26.gif)

我觉得一个内存和性能占用低的面板更合适自己，所以做了这个项目。

如果你和我一样需要一个性能和内存占用低的定时面板，这个项目你可以体验下。

同样的定时场景和代码，这个项目的情况如下（cpu执行定时跳变不超过`20%`）：

![baihu.gif](https://f.pz.al/pzal/2025/12/24/f0d171f9a686d.gif)

如果项目有用，请帮忙点个star。

## 特色

- **轻量级：** docker/compose部署，无需复杂配置，开箱即用
- **任务调度：** 支持标准 Cron 表达式，常用时间规则快捷选择。日志不落文件，没有磁盘频繁io的问题
- **脚本管理：** 在线代码编辑器，支持文件上传、压缩包解压
- **在线终端：** WebSocket 实时终端，命令执行结果实时输出
- **消息推送：** 内置强大消息推送与通知引擎，无缝兼容主流渠道，支持系统级事件告警
- **加密变量管理：** **(New)** 类似 GitHub Secrets 的安全存储，支持 AES-GCM 加密，日志自动打码，仅在调度时注入
- **环境变量：** 存储普通配置，任务执行时自动注入
- **现代UI：** 响应式设计，深色/浅色主题切换
- **移动端：** 适配移动小屏样式
- **多语言支持：** 深度集成 Mise，支持几乎所有主流编程语言的动态安装、多版本切换及依赖管理
- **内建助手库：** **(New)** 为 Python/Node.js 提供零配置助手库，简单 import 即可实现一键推信，无需手动管理 API Token 和 URL

## 功能特性 

<details>
<summary><b>点击展开查看详细功能</b></summary>

### 任务管理
- 支持标准 Cron 表达式调度
- 常用时间规则快捷选择
- 任务启用/禁用状态切换
- 手动触发执行
- 任务超时控制

### 脚本文件管理
- 在线代码编辑器
- 文件树形结构展示
- 支持创建、重命名、删除文件/文件夹
- 支持压缩包上传解压
- 支持多文件批量上传

### 在线终端
- WebSocket 实时终端
- 支持常用 Shell 命令
- 命令执行结果实时输出

### 执行日志
- 任务执行历史记录
- 执行状态追踪（成功/失败/超时）
- 执行耗时统计
- 日志内容压缩存储
- 日志自动清理

### 消息推送与系统通知
- 原生内置各大主流平台渠道（钉钉、企业微信、Telegram、Server酱等）
- 支持系统级事件条件触发通知（例如任务失败报警、服务下线提醒）
- 自动生成跨语言调用 API 示例代码供脚本集成

### 环境变量
- 支持普通环境变量与加密变量（Secret）分类管理
- 加密变量使用 **AES-GCM** 加密存储，数据库不存明文
- 秘钥仅在内存中留存，启动读取后立即销毁（Unset）
- 执行日志自动搜索并**屏蔽(********)**敏感加密变量内容
- 严格权限隔离：加密变量仅在任务调度时注入，终端/测试环境不可见

### 脚本订阅
- 支持 青龙 仓库命令格式快捷导入
- 自动解析脚本注释中的 Cron 表达式和环境变量名
- 支持基于正则表达式的白名单、黑名单文件筛选
- 支持脚本依赖文件的识别与保留
- 自动同步远程 Git 仓库变更，增量更新面板任务

### 系统设置
- 站点标题、标语、图标自定义
- 分页大小、Cookie 有效期配置
- 调度参数热重载
- 数据备份与恢复

</details>

## 支持语言脚本和依赖

<details>
<summary><b>点击展开查看已支持的语言及依赖管理详情</b></summary>

### 脚本运行环境
白虎面板原生支持以下脚本的定时执行：
- **Python3**, **Node.js**, **Bash** (标准版镜像内置环境)
- 通过 **Mise** 扩展：支持几乎所有主流编程语言的动态安装与切换。
- **Minimal 版**：不预置 Python/Node，仅内置 Mise 底座，由用户按需安装。

### 依赖管理支持
系统内置了高度集成的跨语言依赖管理器，支持自动化安装和管理以下语言的依赖项，并确保在容器内全局可用：

| 语言 | 包管理器 | 功能说明 |
| :--- | :--- | :--- |
| **Python** | pip | 自动使用内置虚拟环境，支持清华源 |
| **Node.js** | npm | 全局安装模式，自动配置 npmmirror 镜像 |
| **Go** | go install | 通过 `go install` 安装二进制工具 |
| **Rust** | cargo | 通过 `cargo install` 安装 Rust 依赖 |
| **Ruby** | gem | 支持 `gem install` 本地安装 |
| **Bun** | bun | 支持 `bun add -g` 全局模式 |
| **PHP** | composer | 支持 `composer global require` |
| **Deno** | deno | 支持 `deno install -g` |
| **.NET** | dotnet | 支持 `dotnet tool install -g` |
| **Elixir/Erlang** | mix | 支持 `mix archive.install` |
| **Lua** | luarocks | 通过 `luarocks` 管理 Lua 包 |
| **Nim** | nimble | 支持 `nimble install` |
| **Dart/Flutter** | pub | 支持 `pub global activate` |
| **Perl** | cpanm | 简单的 `cpanm` 安装支持 |
| **Crystal** | shards | `shards` 项目级别或工具安装 |

### 使用方法
1. **安装环境**：进入「编程语言」页面，使用 `mise` 一键安装所需的语言及版本。
2. **依赖管理**：在已安装列表点击「依赖管理」，输入名称（可选版本）即可自动在对应环境内完成安装。
3. **隔离机制**：系统基于 `mise exec` 实现了完善的环境隔离，不同版本的依赖包互不冲突。

</details>

## 效果图 

![baihu-display.gif](https://raw.githubusercontent.com/engigu/resources/refs/heads/images/baihu-display.gif)
<!-- TODO: 添加效果图 -->

## 快速部署

使用此分支源码构建。上游发布的二进制和镜像不包含单机版改动。首次运行请使用独立的数据目录和数据库，避免与旧版共用任务表。

本机安装 Go、Node.js 和 npm 后，在项目根目录执行以下命令。

```sh
make release
BH_SERVER_HOST=127.0.0.1 BH_SERVER_PORT=8052 ./bin/baihu server
```

也可在项目根目录执行 `docker compose up -d --build`，用 `docker compose logs baihu` 查看启动日志。

打开 http://127.0.0.1:8052 ，用 `admin` 和首次启动日志中的随机密码登录并修改密码。启用加密变量前请设置并妥善保存环境变量 `BAIHU_SECRET_KEY`。

## 配置说明

<details>
<summary><b>点击展开查看配置详情</b></summary>

### 配置文件

配置文件路径：`configs/config.ini`

```ini
[server]
port = 8052
host = 0.0.0.0
url_prefix =

[database]
type = sqlite
host = localhost
port = 3306
user = root
password = 
dbname = bh_panel
table_prefix = baihu_
```

### 环境变量

所有配置项都支持通过环境变量覆盖，环境变量优先级高于配置文件：

| 环境变量 | 对应配置 | 说明 | 默认值 |
|----------|----------|------|--------|
| `BH_SERVER_PORT` | server.port | 服务端口 | 8052 |
| `BH_SERVER_HOST` | server.host | 监听地址 | 0.0.0.0 |
| `BH_SERVER_URL_PREFIX` | server.url_prefix | URL 前缀，用于反向代理子路径部署 | - |
| `BH_COOKIE_NAME` | server.cookie_name | 全局会话 Cookie 名称 | BHToken |
| `BH_DB_TYPE` | database.type | 数据库类型 (sqlite/mysql) | sqlite |
| `BH_DB_HOST` | database.host | 数据库地址 | localhost |
| `BH_DB_PORT` | database.port | 数据库端口 | 3306 |
| `BH_DB_USER` | database.user | 数据库用户 | root |
| `BH_DB_PASSWORD` | database.password | 数据库密码 | - |
| `BH_DB_NAME` | database.dbname | 数据库名称 | bh_panel |
| `BH_DB_PATH` | database.path | SQLite 文件路径 | ./data/baihu.db |
| `BH_DB_TABLE_PREFIX` | database.table_prefix | 表前缀 | baihu_ |
| `BAIHU_SECRET_KEY` | - | 系统加密秘钥，用于加密变量功能（**注：仅支持环境变量设置，不支持配置文件**） | - |

### URL 前缀配置

如果需要通过反向代理（如 Nginx）将白虎面板部署在子路径下，可以配置 URL 前缀。

**配置方式：**

```bash
# 方式一：配置文件
[server]
url_prefix = /baihu

# 方式二：环境变量
-e BH_SERVER_URL_PREFIX=/baihu
```

**配置效果：**

配置 `url_prefix = /baihu` 后，访问路径变为：

| 类型 | 路径示例 |
|------|---------|
| 前端页面 | `http://your-domain.com/baihu/` |
| 登录页面 | `http://your-domain.com/baihu/login` |
| 任务管理 | `http://your-domain.com/baihu/tasks` |
| API 接口 | `http://your-domain.com/baihu/api/v1/*` |
| WebSocket | `ws://your-domain.com/baihu/api/v1/terminal/ws` |

**Nginx 反向代理配置示例：**

```nginx
location /baihu/ {
    proxy_pass http://localhost:8052/baihu/;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_set_header Host $http_host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

**MySQL 示例：**

参考上方「方式一：环境变量部署」中的 MySQL 配置示例。

### 调度设置

系统采用 Worker Pool + 任务队列的架构来控制任务执行，可在「系统设置 > 调度设置」中配置：

| 设置项 | 说明 | 默认值 |
|--------|------|--------|
| Worker 数量 | 并发执行任务的 worker 数量 | 4 |
| 队列大小 | 任务队列缓冲区大小 | 100 |
| 速率间隔 | 任务启动间隔（毫秒） | 200 |

修改调度设置后立即生效，无需重启服务。

</details>

## 免责声明

> [!CAUTION]
> **重要免责条款**：
> 
> 白虎面板（Baihu Panel）仅作为一个轻量级的任务托管与调度平台，本项目及相关代码**不提供、不内置任何具有实际业务逻辑的第三方脚本**。
> 
> 在使用本项目时，请您务必知悉并同意以下条款：
> 
> 1. **脚本来源审核**：请勿轻易执行任何来源不明或不可信的外部脚本。所有在平台上运行的脚本及代码均需由用户自行添加或配置，用户必须在执行前仔细阅读并审核其源代码，确保其安全性。
> 2. **安全责任自负**：本项目作为基础调度工具，**无法且不保证任何被执行任务的安全性**。因运行不安全、违规脚本带来的一切数据泄露、系统损坏、财产损失及法律责任等后果，均由使用者自行承担，与本项目及开发者无关。
> 3. **软件按“原样”提供**：本项目为业余开源开发，按“原样”提供，**不保证不存在 Bug 或漏洞**。开发者不对因使用本项目而引起的任何直接或间接损失负责。

## 贡献者

感谢所有为白虎面板做出贡献的开发者们！大家的 Star 和 Pull Request 是项目持续迭代的动力！

<p align="center">
  <a href="https://github.com/engigu/baihu-panel/graphs/contributors">
    <img src="https://contrib.rocks/image?repo=engigu/baihu-panel" alt="Contributors" />
  </a>
</p>

## 社区交流

欢迎加入白虎面板交流社区，与开发者和用户共同探讨、交流经验与反馈建议！

| 社区反馈与指引 | QQ 交流群 |
| :--- | :---: |
| <ul><li>**问题反馈 (Bug Report)**：如果在使用中遇到问题，欢迎提交 <a href="https://github.com/engigu/baihu-panel/issues">GitHub Issues</a></li><li>**功能建议 (Feature Request)**：有新的想法或需求，随时发起讨论</li><li>**代码贡献 (Pull Request)**：非常欢迎提交 PR 参与共建</li><li>**使用文档 (Documentation)**：遇到配置与使用疑问可查阅 <a href="https://engigu.github.io/baihu-panel/">官方文档中心</a></li></ul> | <img src="https://f.pz.al/pzal/2026/01/07/83be93eb4e2a3.png" width="180" alt="baihuPanel交流群" /><br/><b>QQ 群号：468870216</b> |

## 鸣谢

- Windows 安装包的简体中文语言包使用了由 [Zhenghan Yang (Kira)](https://github.com/kira-96) 维护的开源项目 [Inno-Setup-Chinese-Simplified-Translation](https://github.com/kira-96/Inno-Setup-Chinese-Simplified-Translation)，特此致谢。

## 许可证 


本项目采用 [Apache License 2.0](LICENSE) 协议发布，并包含额外的 [NOTICE](NOTICE) 说明。

**强制要求：** 在任何分发、修改或二次开发中，**必须完整保留原作者署名及项目名称**（详见 NOTICE 文件）。
