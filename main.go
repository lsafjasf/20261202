package main

import (
	"flag"
	"log"
	"net/http"
	"time"
)

func main() {
	addr := flag.String("addr", ":8090", "监听地址")
	flag.Parse()
	store, err := OpenStore("data/state.json")
	if err != nil {
		log.Fatalf("打开状态文件失败: %v", err)
	}
	if len(store.snapshot().Interviews) == 0 {
		seed(store)
	}
	srv := NewServer(store)
	log.Printf("面试反馈汇总服务已启动: http://localhost%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, srv.routes()))
}

// seed 写入演示数据：一场面试、三位面试官，其中一人使用旧版评分标准且评分冲突。
func seed(store *FileStore) {
	now := time.Now()
	iv := Interview{
		ID: "iv-001", Candidate: "张晓", Position: "高级后端工程师",
		Feedbacks: []Feedback{
			{
				ID: "fb-seed-1", InterviewID: "iv-001", Interviewer: "李雷", Role: "interviewer",
				RubricVersion: "v2.1",
				Scores:        map[string]int{"系统设计": 5, "编码能力": 4, "沟通协作": 4, "问题排查": 2},
				Comment:       "系统设计思路清晰，缓存与分库分表方案讲得很透。编码规范，测试意识好。问题排查环节对线上故障定位思路混乱。",
				SubmittedAt:   now.Add(-48 * time.Hour),
			},
			{
				ID: "fb-seed-2", InterviewID: "iv-001", Interviewer: "韩梅", Role: "interviewer",
				RubricVersion: "v2.1",
				Scores:        map[string]int{"系统设计": 4, "编码能力": 5, "沟通协作": 2, "问题排查": 2},
				Comment:       "编码能力突出，现场重构很快。但沟通中多次打断面试官，协作意愿存疑。问题排查缺乏系统性方法。",
				SubmittedAt:   now.Add(-24 * time.Hour),
			},
			{
				ID: "fb-seed-3", InterviewID: "iv-001", Interviewer: "王芳", Role: "interviewer",
				RubricVersion: "v1.0",
				Scores:        map[string]int{"系统设计": 2},
				Comment:       "按旧版标准评估：架构设计未达到资深要求，只评了系统设计一项。",
				SubmittedAt:   now.Add(-6 * time.Hour),
			},
		},
	}
	iv.Aggregate = BuildAggregate(&iv)
	iv.Summary = &Summary{
		InterviewID: iv.ID, Conclusion: DraftConclusion(&iv, iv.Aggregate),
		UpdatedBy: "system", UpdatedAt: now, Version: 1,
	}
	if err := store.Update(func(st *Store) error {
		st.Interviews = append(st.Interviews, iv)
		return nil
	}); err != nil {
		log.Fatalf("写入种子数据失败: %v", err)
	}
}
