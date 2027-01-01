#!/usr/bin/env python3
# SPDX-License-Identifier: AGPL-3.0-only
"""Exercise a real PTY without authorizing a system change."""
import fcntl
import os
import pty
import select
import signal
import struct
import sys
import termios
import time


def exercise(argv):
    pid, master = pty.fork()
    if pid == 0:
        fcntl.ioctl(0, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 84, 0, 0))
        os.environ["TERM"] = "xterm-256color"
        os.execvp(argv[0], argv)

    def wait_for(label):
        output = b""
        deadline = time.monotonic() + 15
        while time.monotonic() < deadline:
            if not select.select([master], [], [], 0.2)[0]:
                continue
            try:
                block = os.read(master, 8192)
            except OSError:
                break
            if not block:
                break
            output += block
            if label.encode() in output:
                return
        raise RuntimeError(f"expected {label!r}, received {output[-1200:]!r}")

    def send(key):
        os.write(master, key)
        time.sleep(0.12)

    try:
        wait_for("选择初始化任务")
        send(b"\t")
        send(b"\x1b[C")
        wait_for("编辑参数")
        send(b"\x1b[B")
        send(b"\r")
        wait_for("已选中")
        send(b"\r")
        wait_for("确认计划")
        if "--dry-run" in argv:
            send(b"\x1b[C")
            send(b"\r")
            wait_for("预演完成")
            send(b"\r")
        else:
            send(b"\x1b")
            wait_for("选择初始化任务")
            send(b"\x1b")
        for _ in range(60):
            done, status = os.waitpid(pid, os.WNOHANG)
            if done:
                pid = None
                if status:
                    raise RuntimeError(f"terminal exited with status {status}")
                print("Terminal navigation passed")
                return
            time.sleep(0.1)
        raise TimeoutError("terminal did not exit")
    finally:
        os.close(master)
        if pid:
            try:
                os.kill(pid, signal.SIGTERM)
            except ProcessLookupError:
                pass
            os.waitpid(pid, 0)


if __name__ == "__main__":
    exercise(sys.argv[1:])
