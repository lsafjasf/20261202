package store

import "expenseclassifier/internal/domain"

// DefaultRules seeds the local mock model with deterministic demo rules.
func DefaultRules() domain.RuleSet {
	return domain.RuleSet{
		Version:   "v1",
		UpdatedAt: Now(),
		MerchantRules: []domain.MerchantRule{
			{Name: "星巴克", Contains: "星巴克", Category: "餐饮", Project: "日常运营", Score: 0.95},
			{Name: "Starbucks", Contains: "starbucks", Category: "餐饮", Project: "日常运营", Score: 0.95},
			{Name: "滴滴出行", Contains: "滴滴", Category: "交通", Project: "差旅", Score: 0.93},
			{Name: "携程", Contains: "携程", Category: "差旅", Project: "差旅", Score: 0.9},
			{Name: "京东", Contains: "京东", Category: "办公用品", Project: "行政采购", Score: 0.88},
			{Name: "顺丰", Contains: "顺丰", Category: "物流", Project: "日常运营", Score: 0.9},
		},
		KeywordRules: []domain.KeywordRule{
			{Keyword: "咖啡", Category: "餐饮", Project: "日常运营", Score: 0.82},
			{Keyword: "打车", Category: "交通", Project: "差旅", Score: 0.8},
			{Keyword: "高铁", Category: "交通", Project: "差旅", Score: 0.85},
			{Keyword: "酒店", Category: "差旅", Project: "差旅", Score: 0.83},
			{Keyword: "打印", Category: "办公用品", Project: "行政采购", Score: 0.78},
			{Keyword: "服务器", Category: "IT 费用", Project: "技术基建", Score: 0.84},
		},
		BudgetRules: []domain.BudgetRule{
			{MinAmount: 5000, Category: "大额采购", Project: "专项预算", Score: 0.72},
			{MinAmount: 1000, Category: "中等支出", Project: "部门预算", Score: 0.68},
		},
	}
}

func defaultState() *State {
	return &State{
		Rows:      []*domain.Row{},
		Batches:   []*domain.ConfirmBatch{},
		Rules:     DefaultRules(),
		Imports:   []ImportMeta{},
		LowThresh: 0.7,
		NextSeq:   1,
	}
}

// FindRow locates a row by id; returns nil when absent.
func FindRow(st *State, id string) *domain.Row {
	for _, row := range st.Rows {
		if row.ID == id {
			return row
		}
	}
	return nil
}
