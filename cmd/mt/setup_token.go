package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"os"
	"path/filepath"
)

// setupTokenFileName 是首次初始化令牌在数据目录下的文件名（权限 0600，初始化成功后由 Web 端删除）。
const setupTokenFileName = "setup-token"

type passwordHashLoader interface {
	LoadAdminPasswordHash(ctx context.Context) (string, error)
}

// prepareSetupToken 在尚未设置管理员口令时生成一次性初始化令牌：写入日志与 <dataDir>/setup-token（0600）。
// 已有口令时删除遗留的令牌文件并返回空值。令牌只在本进程内存中有效，重启会重新生成。
func prepareSetupToken(ctx context.Context, st passwordHashLoader, configHash, dataDir, listen string) (token, path string) {
	path = filepath.Join(dataDir, setupTokenFileName)
	if configHash != "" {
		removeSetupTokenFile(path)
		return "", ""
	}
	hash, err := st.LoadAdminPasswordHash(ctx)
	if err != nil {
		log.Printf("读取管理员口令状态失败，暂不生成初始化令牌：%v", err)
		return "", ""
	}
	if hash != "" {
		removeSetupTokenFile(path)
		return "", ""
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		log.Printf("生成初始化令牌失败：%v", err)
		return "", ""
	}
	token = hex.EncodeToString(b)
	if err := writeSetupTokenFile(path, token); err != nil {
		log.Printf("写入 %s 失败（令牌仍可从本日志获取）：%v", path, err)
		path = ""
	}
	// 令牌一次性、初始化成功即失效，按 WP-3 方案写入日志以便 docker logs 获取。
	log.Printf("首次启动：尚未设置管理员口令。请浏览器访问 http://%s 完成初始化，初始化令牌：%s", listen, token)
	if path != "" {
		log.Printf("初始化令牌同时保存在 %s（权限 0600，初始化成功后自动删除）", path)
	}
	return token, path
}

func writeSetupTokenFile(path, token string) error {
	removeSetupTokenFile(path)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(token + "\n"); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func removeSetupTokenFile(path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("删除遗留的初始化令牌文件失败：%v", err)
	}
}
