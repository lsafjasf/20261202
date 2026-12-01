package check

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// reportID 生成类似 rpt-20261202-153012-a1b2 的报告编号。
func reportID() string {
	buf := make([]byte, 2)
	_, _ = rand.Read(buf)
	return "rpt-" + time.Now().Format("20060102-150405") + "-" + hex.EncodeToString(buf)
}
