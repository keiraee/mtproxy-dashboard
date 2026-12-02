package server

import (
	"errors"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// checkPassword 用 bcrypt 校验面板密码。cost 由哈希自带。
func checkPassword(password, hash string) bool {
	if hash == "" || password == "" {
		return false
	}
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	// 兼容 bcrypt 密码长度上限（72 字节）报错——视作校验失败，不 panic
	if err != nil && !errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return false
	}
	return err == nil
}

// HashPassword 生成 bcrypt 哈希，install.sh 与 CLI 用。
func HashPassword(password string) (string, error) {
	if strings.TrimSpace(password) == "" {
		return "", errors.New("empty password")
	}
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}
