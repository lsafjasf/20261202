package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"scheduler/internal/mockmodel"
	"scheduler/internal/scheduler"
	"scheduler/internal/server"
	"scheduler/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	statePath := flag.String("state", "data/state.json", "JSON 状态文件路径")
	capacity := flag.Int("capacity", 480, "默认每日容量（分钟）")
	flag.Parse()

	defaultSettings := scheduler.Settings{
		StartDay:       time.Now().Format(scheduler.DateLayout),
		DailyMin:       *capacity,
		MaxHorizonDays: 60,
	}

	st, err := store.New(*statePath, defaultSettings)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}

	handler := server.New(st, scheduler.New(), mockmodel.New()).Handler()
	log.Printf("行动项排期服务已启动: http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}
