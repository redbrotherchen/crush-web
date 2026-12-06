// Package auth 提供密码文件的生成/持久化与 Basic Auth 中间件。
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// LoadOrCreate 返回用于 Basic Auth 的明文密码,优先级:
// CRUSH_WEB_PASSWORD 环境变量 > 密码文件 > 生成 16 位 hex 并写入 passwordFile。
// 新生成的密码持久化到 passwordFile(0o600,Windows 上权限位尽力而为),
// 保证进程重启后密码不变。
func LoadOrCreate(passwordFile string) (string, error) {
	if pw := strings.TrimSpace(os.Getenv("CRUSH_WEB_PASSWORD")); pw != "" {
		return pw, nil
	}

	data, err := os.ReadFile(passwordFile)
	if err == nil {
		pw := strings.TrimSpace(string(data))
		if pw == "" {
			return "", fmt.Errorf("Password file %s is empty", passwordFile)
		}
		return pw, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("Read password file %s: %w", passwordFile, err)
	}

	pw, err := generatePassword()
	if err != nil {
		return "", fmt.Errorf("Generate password: %w", err)
	}
	if err := writePasswordFile(passwordFile, pw); err != nil {
		return "", fmt.Errorf("Write password file: %w", err)
	}
	return pw, nil
}

// generatePassword 生成 16 位 hex 随机密码(8 个随机字节)。
func generatePassword() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// writePasswordFile 创建父目录并以 0o600 写入密码。
func writePasswordFile(path, password string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(password), 0o600)
}
