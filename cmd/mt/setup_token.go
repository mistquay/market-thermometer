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

// prepareSetupToken 在尚未设置管理员口令时生成一次性初始化令牌并写入 <dataDir>/setup-token（0600）。
// 令牌本身绝不写入日志（AGENTS.md：Token 不得出现在日志），日志只提示文件路径。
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
		log.Printf("写入初始化令牌文件 %s 失败：%v；本次启动只能从本机回环直连初始化口令（-setup-loopback），或修复数据目录权限后重启", path, err)
		return "", ""
	}
	log.Printf("首次启动：尚未设置管理员口令。请浏览器访问 http://%s ，填写初始化令牌完成初始化；令牌保存在 %s（权限 0600，Docker 部署可在宿主机读取挂载卷中的同名文件，初始化成功后自动删除）", listen, path)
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
