//go:build !windows

package gitinfo

import "syscall"

// gitSysProcAttr is nil on platforms where the child inherits the parent's
// process group and no console handling is needed.
func gitSysProcAttr() *syscall.SysProcAttr {
	return nil
}
