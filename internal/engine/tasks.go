// SPDX-License-Identifier: AGPL-3.0-only
package engine

import (
	"fmt"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

type Task struct {
	ID, Group, Name string
	Detail          string
	Options         []string
	Value           string
	Selected        bool
	Unavailable     string
}

func Tasks(arch string) []Task {
	hostname, _ := os.Hostname()
	tasks := []Task{
		{ID: "mirror", Group: "系统", Name: "软件源", Detail: "切换 BaseOS、AppStream 和 CRB 镜像，备份原配置并验证元数据。", Options: []string{"清华 TUNA", "阿里云", "CentOS 官方"}},
		{ID: "upgrade", Group: "系统", Name: "系统更新", Detail: "使用 DNF 更新全部软件包。内核更新后请自行安排重启。"},
		{ID: "tools", Group: "系统", Name: "常用工具", Detail: "安装 Git、Vim、jq、tar、unzip、rsync 和 bash-completion。", Selected: true},
		{ID: "hostname", Group: "系统", Name: "主机名", Detail: "使用 hostnamectl 设置静态主机名。", Value: hostname},
		{ID: "timezone", Group: "系统", Name: "系统时区", Detail: "通过 timedatectl 设置本机时区。", Options: []string{"Asia/Shanghai", "UTC", "Asia/Hong_Kong", "Asia/Tokyo", "Asia/Singapore", "Europe/London", "America/New_York"}, Selected: true},
		{ID: "chrony", Group: "系统", Name: "时间同步", Detail: "安装 chrony，启动 chronyd 并设置开机自启。", Selected: true},
		{ID: "swap", Group: "性能", Name: "交换空间", Detail: "在根分区新建 /swapfile 并写入 fstab。已有活动 Swap 时跳过。", Options: []string{"1 GiB", "2 GiB", "4 GiB", "8 GiB", "16 GiB"}, Value: "2 GiB"},
		{ID: "bbr", Group: "性能", Name: "TCP BBR", Detail: "检查内核支持，启用 BBR 拥塞控制和 fq 队列并持久化。"},
		{ID: "ssh", Group: "安全", Name: "SSH 加固", Detail: "禁止空密码和 X11 转发，限制认证次数与超时。校验通过后重载 sshd。"},
		{ID: "firewall", Group: "安全", Name: "防火墙", Detail: "为运行中的 firewalld 追加 SSH 监听端口，可选放行 Web 服务。", Options: []string{"SSH", "SSH + HTTP/HTTPS"}},
		{ID: "docker", Group: "服务", Name: "Docker CE", Detail: "使用 Docker 官方源安装引擎、Buildx 和 Compose，启动并设置自启。"},
		{ID: "nginx", Group: "服务", Name: "Nginx", Detail: "安装 Nginx，校验配置并启动服务，默认监听 80 端口。"},
	}
	for i := range tasks {
		t := &tasks[i]
		if len(t.Options) > 0 && t.Value == "" {
			t.Value = t.Options[0]
		}
		if t.ID == "docker" && arch == "s390x" {
			t.Unavailable = "Docker 官方 CentOS 10 仓库未提供 s390x 软件包。"
		}
	}
	return tasks
}

func (t Task) Editable() bool { return len(t.Options) > 0 || t.ID == "hostname" }

var hostnamePattern = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?$`)

func ValidateHostname(s string) error {
	if len(s) > 63 {
		return fmt.Errorf("主机名最多 63 个字符")
	}
	for _, part := range strings.Split(s, ".") {
		if !hostnamePattern.MatchString(part) {
			return fmt.Errorf("使用字母、数字、连字符和点，每段首尾须为字母或数字")
		}
	}
	return nil
}

func (t Task) Validate() error {
	if t.Unavailable != "" {
		return fmt.Errorf("%s", t.Unavailable)
	}
	if t.ID == "hostname" {
		return ValidateHostname(t.Value)
	}
	if len(t.Options) > 0 && !slices.Contains(t.Options, t.Value) {
		return fmt.Errorf("%s 参数无效", t.Name)
	}
	return nil
}

func CheckHost() error {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil || runtime.GOOS != "linux" || !isStream10(string(data)) {
		return fmt.Errorf("仅适用于 CentOS Stream 10。使用 --dry-run 可预览")
	}
	if os.Geteuid() != 0 {
		return fmt.Errorf("应用系统变更需要 root 权限，请用 sudo 运行")
	}
	return nil
}

func isStream10(data string) bool {
	fields := map[string]string{}
	for line := range strings.Lines(data) {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			fields[k] = strings.Trim(v, "\"'")
		}
	}
	return fields["ID"] == "centos" && fields["VERSION_ID"] == "10" && fields["NAME"] == "CentOS Stream"
}
