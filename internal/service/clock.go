package service

import "time"

// now 单独封装，方便后续在测试中替换。
var now = func() time.Time { return time.Now() }
