//go:build windows

package gitinfo

import "syscall"

// createNoWindow 是 Windows CreateProcess 的 CREATE_NO_WINDOW 标志
// (0x08000000):控制台程序运行时不创建可见窗口。crush-web 通常以
// 脱离会话的方式启动、没有可见控制台;不带标志 spawn 的控制台子程序
// (git.exe)会被系统分配一个新控制台窗口——git chip 每 15s 轮询一次,
// 于是每 15s 弹窗一次(曾造成"疯狂弹窗")。此标志让 git 使用隐藏
// 控制台。常量不依赖 x/sys,避免给本项目引入额外依赖。
const createNoWindow = 0x08000000

// gitSysProcAttr returns the SysProcAttr for the git subprocess with the
// console window hidden (see createNoWindow).
func gitSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: createNoWindow}
}
