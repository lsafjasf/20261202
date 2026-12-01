package supervision

import (
	"bytes"
	"encoding/csv"
	"strconv"
	"strings"

	"trainingsupervision/internal/model"
)

func fold(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func containsFold(s, sub string) bool {
	return strings.Contains(fold(s), sub)
}

var statusLabels = map[string]string{
	model.StatusNormal:      "正常",
	model.StatusLagging:     "滞后",
	model.StatusInterrupted: "中断",
}

// StatusLabel maps an internal status to a Chinese label.
func StatusLabel(status string) string {
	if label, ok := statusLabels[status]; ok {
		return label
	}
	return status
}

// ExportProgress builds a UTF-8 BOM CSV of the current progress list.
func (s *Service) ExportProgress(keyword, status string) ([]byte, error) {
	students := s.Search(keyword, status)
	full := s.store.Snapshot()
	courseName := map[string]string{}
	for _, c := range full.Courses {
		courseName[c.ID] = c.Name
	}

	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF") // Excel UTF-8 BOM
	w := csv.NewWriter(&buf)
	header := []string{"学员编号", "姓名", "课程", "负责人", "进度(%)", "状态", "联系建议", "暂停", "最近活动"}
	if err := w.Write(header); err != nil {
		return nil, err
	}
	for _, stu := range students {
		row := []string{
			stu.ID,
			stu.Name,
			courseName[stu.CourseID],
			stu.Owner,
			formatPercent(stu.Progress),
			StatusLabel(stu.Status),
			stu.ContactAdvice,
			boolCN(stu.Paused),
			stu.LastActivityAt,
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func formatPercent(p float64) string {
	return strings.TrimRight(strings.TrimRight(
		strconv.FormatFloat(p*100, 'f', 1, 64), "0"), ".")
}

func boolCN(b bool) string {
	if b {
		return "是"
	}
	return "否"
}
