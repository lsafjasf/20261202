// Command formhelp 启动表单帮助文案工作台：Go 1.24 标准库 HTTP 服务、
// JSON 文件持久化、go:embed 原生 HTML/JS 前端与本地 Mock 模型。
package main

import (
	"embed"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"formhelp/internal/api"
	"formhelp/internal/engine"
	"formhelp/internal/mockgen"
	"formhelp/internal/model"
	"formhelp/internal/seed"
	"formhelp/internal/store"
)

//go:embed all:web
var webAssets embed.FS

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("formhelp ")

	dataDir := envOr("DATA_DIR", "data")
	if abs, err := filepath.Abs(dataDir); err == nil {
		dataDir = abs
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":" + envOr("PORT", "8080")
	}
	displayAddr := addr
	if host, port, err := net.SplitHostPort(addr); err == nil {
		if host == "" || host == "0.0.0.0" {
			displayAddr = "localhost:" + port
		} else {
			displayAddr = host + ":" + port
		}
	} else if len(addr) > 0 && addr[0] == ':' {
		displayAddr = "localhost" + addr
	}

	st, err := store.Open(dataDir)
	if err != nil {
		log.Fatalf("打开存储失败: %v", err)
	}

	gen := mockgen.New()
	if !st.HasState() {
		log.Printf("未发现 %s，载入内置示例工作区", filepath.Join(dataDir, store.StateFile))
		if err := st.Replace(seed.DefaultState()); err != nil {
			log.Fatalf("写入种子状态失败: %v", err)
		}
		var calls []model.ModelCall
		if err := st.Mutate(func(s *model.State) error {
			calls = engine.Bootstrap(s, gen)
			return nil
		}); err != nil {
			log.Fatalf("生成首版文案失败: %v", err)
		}
		for _, call := range calls {
			if err := st.AppendModelCall(call); err != nil {
				log.Printf("追加模型调用日志失败: %v", err)
			}
		}
	}

	webFS, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatalf("加载前端资源失败: %v", err)
	}
	srv := api.New(st, gen, webFS)

	log.Printf("表单帮助文案工作台已启动")
	log.Printf("  页面地址: http://%s/", displayAddr)
	log.Printf("  数据目录: %s", dataDir)
	log.Printf("  Mock 模型: %s（无外部网络依赖）", mockgen.ModelName)

	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10_000_000_000,
	}
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("HTTP 服务失败: %v", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
