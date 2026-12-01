package util

import (
	"crypto/rand"
	"encoding/hex"
)

// NewID 返回 16 字节的十六进制随机标识。
func NewID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
