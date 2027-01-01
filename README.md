# CentOS Init

面向 **CentOS Stream 10** 的中文终端初始化向导。用方向键浏览任务，按空格多选，执行前可修改参数并检查完整计划。Go 二进制内嵌 Bash 任务，界面使用 Bubble Tea、Huh 与 Lip Gloss。

## 快速开始

在有交互终端的 CentOS Stream 10 服务器上运行。需要 Bash、curl、awk 和 sha256sum。使用 SSH 时请分配终端。

```bash
curl -fsSL https://github.com/KoinaAI/CentOS-Init/releases/latest/download/install.sh | sudo bash
```

预演只校验参数，可用普通账号运行。

```bash
curl -fsSL https://github.com/KoinaAI/CentOS-Init/releases/latest/download/install.sh | bash -s -- --dry-run
```

安装器根据 CPU 架构从 [GitHub Releases](https://github.com/KoinaAI/CentOS-Init/releases) 下载二进制，核对同一版本的 `SHA256SUMS` 后启动，退出时清理临时文件。固定版本时可使用以下命令。

```bash
curl -fsSL https://github.com/KoinaAI/CentOS-Init/releases/download/v0.1.0/install.sh | sudo env CENTOS_INIT_VERSION=v0.1.0 bash
```

| 系统架构 | 二进制 |
| --- | --- |
| x86_64 | `centos-init-linux-amd64` |
| aarch64 / arm64 | `centos-init-linux-arm64` |
| ppc64le | `centos-init-linux-ppc64le` |
| s390x | `centos-init-linux-s390x` |

## 操作

| 页面 | 按键 |
| --- | --- |
| 选择任务 | ↑↓ 移动，Tab 换组，空格勾选，→ 编辑，Enter 预览，Esc 退出 |
| 编辑参数 | ↑↓ 选择或输入主机名，Enter 保存并选中任务，Esc 放弃修改 |
| 确认计划 | ↑↓ 查看任务说明，←→ 或 Tab 切换按钮，Enter 确认，Esc 返回 |
| 执行中 | Tab 切换日志，Esc 切换是否在当前任务结束后停止 |
| 结果 | Enter 退出，预演时 Esc 返回编辑 |

默认勾选常用工具、Asia/Shanghai 时区和 chrony 时间同步。其余任务按需选择。终端最小尺寸为 40 列 × 15 行。

- **系统**　可切换 BaseOS、AppStream 和 CRB 的下载地址，执行 DNF 全量更新、修改主机名。可选镜像为清华 TUNA、阿里云、CentOS 官方源。
- **性能**　支持 1 至 16 GiB 的 Swap 文件和 BBR。检测到活动 Swap 会跳过，遇到已有的 /swapfile 或对应 fstab 记录会停止。
- **安全**　SSH 加固通过配置片段调整空密码、X11 转发、认证次数和登录超时，校验后重载。防火墙任务要求 firewalld 已运行，在默认区域追加 SSH 端口，可选 HTTP 和 HTTPS。
- **服务**　安装并启动 Docker CE 和 Compose，或 Nginx。Docker 官方 CentOS 10 软件仓库缺少 s390x 软件包，该架构下向导会禁用 Docker 选项。

执行期间持有主机锁，任务按列表顺序运行。日志和配置备份位于 `/var/log/centos-init-*/`。遇错即停止，已完成的步骤、已安装的软件包和已添加的防火墙规则会保留。换源验证、SSH 配置校验等失败时，当前步骤会尝试恢复原配置。退出后按日志路径排查，再选择所需的任务重试。

## 构建和发布

使用 go.mod 指定的 Go 工具链和支持 SHA-256 仓库的 Git。

```bash
go run ./cmd/centos-init --dry-run
go test -race ./...
bash scripts/test-installer.sh
bash scripts/build.sh
```

`dist/` 包含四个静态 Linux 二进制、安装器和 SHA-256 清单。在该目录运行 `sha256sum -c SHA256SUMS` 可复核文件。二进制支持 `--version` 查看版本、架构和源码提交。

GitHub Actions 在主分支推送和拉取请求时执行检查、编译和终端测试。推送 `vMAJOR.MINOR.PATCH` 格式的附注标签会触发相同的检查，通过后自动创建 GitHub Release 并上传文件。标签说明作为发行说明。

## 许可证

[GNU Affero General Public License v3.0](LICENSE) · AGPL-3.0-only
