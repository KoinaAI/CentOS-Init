// SPDX-License-Identifier: AGPL-3.0-only
package engine

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

//go:embed actions.sh
var actions string

var ErrSkipped = errors.New("已跳过")

// A session owns the host lock and a private directory for the whole plan.
type Session struct {
	Dir       string
	lock, log *os.File
}

func Start() (*Session, error) {
	if err := CheckHost(); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile("/run/centos-init.lock", os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, fmt.Errorf("无法获取运行锁，请检查其他初始化进程 (%w)", err)
	}
	dir, err := os.MkdirTemp("/var/log", time.Now().Format("centos-init-20060102-150405-"))
	if err != nil {
		lock.Close()
		return nil, err
	}
	log, err := os.OpenFile(filepath.Join(dir, "run.log"), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		lock.Close()
		return nil, err
	}
	return &Session{Dir: dir, log: log, lock: lock}, nil
}

func (s *Session) Close() {
	s.log.Close()
	s.lock.Close()
}

// Tail reads with a separate offset so painting the screen never moves the writer.
func (s *Session) Tail() []string {
	info, err := s.log.Stat()
	if err != nil {
		return nil
	}
	offset := max(0, info.Size()-16384)
	data, err := io.ReadAll(io.NewSectionReader(s.log, offset, info.Size()-offset))
	if err != nil || len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSpace(strings.ReplaceAll(string(data), "\r", "\n")), "\n")
}

func (s *Session) Run(t Task) error {
	if err := t.Validate(); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(s.log, "\n[%s] %s %s\n", time.Now().Format(time.RFC3339), t.Name, t.Value); err != nil {
		return err
	}
	cmd := exec.Command("/bin/bash", "--noprofile", "--norc", "-c", actions, "centos-init", t.ID, t.Value, s.Dir)
	// The child also holds the lock if an SSH disconnect terminates the TUI.
	cmd.ExtraFiles = []*os.File{s.lock}
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C.UTF-8", "HOME=/root", "TERM=dumb", "SYSTEMD_PAGER=cat"}
	for _, k := range []string{"https_proxy", "http_proxy", "no_proxy", "HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY"} {
		if v, ok := os.LookupEnv(k); ok {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	cmd.Stdout, cmd.Stderr = s.log, s.log
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if t.ID == "swap" && errors.As(err, &exit) && exit.ExitCode() == 77 {
			return ErrSkipped
		}
		return fmt.Errorf("%s 执行失败 (%w)", t.Name, err)
	}
	return nil
}
