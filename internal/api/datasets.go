package api

import (
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"csvquality/internal/csvx"
	"csvquality/internal/model"
	"csvquality/internal/quality"
)

const maxUploadBytes = 12 << 20 // 12 MiB

func (s *Server) handleListDatasets(w http.ResponseWriter, r *http.Request) {
	s.readJSON(w, r, func(st *model.State) (any, error) {
		order := append([]string{}, st.DatasetOrder...)
		seen := map[string]bool{}
		list := make([]datasetSummary, 0, len(st.Datasets))
		for _, id := range order {
			if ds, ok := st.Datasets[id]; ok {
				list = append(list, summarizeDataset(ds))
				seen[id] = true
			}
		}
		for id, ds := range st.Datasets {
			if !seen[id] {
				list = append(list, summarizeDataset(ds))
			}
		}
		return map[string]any{"datasets": list}, nil
	})
}

type createDatasetRequest struct {
	Name string `json:"name"`
	CSV  string `json:"csv"`
}

func (s *Server) handleCreateDataset(w http.ResponseWriter, r *http.Request) {
	name, filename, csvText, err := readCSVInput(w, r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	table, err := csvx.Parse(strings.NewReader(csvText))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	if name == "" {
		name = strings.TrimSuffix(filename, filepath.Ext(filename))
		if name == "" {
			name = "导入的表格"
		}
	}
	now := s.now()
	s.mutate(w, r, func(st *model.State) (any, error) {
		ds := buildDatasetFromTable(quality.NewID("ds"), name, filename, table, now)
		rec := quality.Run(ds, now, "import", false)
		st.Datasets[ds.ID] = ds
		st.DatasetOrder = append(st.DatasetOrder, ds.ID)
		st.AddAudit(model.AuditEvent{
			At: now, DatasetID: ds.ID, Actor: actorFrom(r, ""),
			Action: "dataset_import", TargetType: "dataset", TargetID: ds.ID,
			Summary: "导入表格「" + filename + "」：" + itoa(len(table.Header)) + " 列、" + itoa(len(table.Records)) + " 行",
			Detail:  map[string]any{"filename": filename, "columns": len(table.Header), "rows": len(table.Records), "trigger": "import"},
		})
		st.AddAudit(model.AuditEvent{
			At: now, DatasetID: ds.ID, Actor: "system",
			Action: "run", TargetType: "dataset", TargetID: ds.ID,
			Summary: "导入后自动检查：重跑 " + itoa(rec.Reran) + " 条规则，发现 " + itoa(rec.TotalIssues) + " 个问题",
			Detail:  map[string]any{"reranRules": rec.Reran, "reusedRules": rec.Reused, "totalIssues": rec.TotalIssues},
		})
		return detailView(ds, s.model.Name()), nil
	})
}

func (s *Server) handleGetDataset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.readJSON(w, r, func(st *model.State) (any, error) {
		ds, err := datasetFromState(st, id)
		if err != nil {
			return nil, err
		}
		return detailView(ds, s.model.Name()), nil
	})
}

func (s *Server) handleReimport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	_, filename, csvText, err := readCSVInput(w, r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	table, err := csvx.Parse(strings.NewReader(csvText))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	now := s.now()
	s.mutate(w, r, func(st *model.State) (any, error) {
		ds, err := datasetFromState(st, id)
		if err != nil {
			return nil, err
		}
		prevMapping := ds.Mapping
		rev := buildRevision("rev", filename, table, now)
		ds.Revision = rev
		ds.RevisionID = rev.ID
		entries := quality.AutoMapping(table, ds.Fields, prevMapping)
		version := 1
		if prevMapping != nil {
			version = prevMapping.Version + 1
		}
		ds.Mapping = &model.Mapping{Version: version, RevisionID: rev.ID, CommittedAt: now, Entries: entries}

		rec := quality.Run(ds, now, "reimport", false)
		bound := 0
		for _, e := range entries {
			if e.FieldID != "" {
				bound++
			}
		}
		st.AddAudit(model.AuditEvent{
			At: now, DatasetID: ds.ID, Actor: actorFrom(r, ""),
			Action: "dataset_reimport", TargetType: "dataset", TargetID: ds.ID,
			Summary: "重新导入「" + filename + "」：" + itoa(len(table.Header)) + " 列、" + itoa(len(table.Records)) + " 行；自动匹配稳定字段 " + itoa(bound) + "/" + itoa(len(entries)) + " 列",
			Detail:  map[string]any{"filename": filename, "columns": len(table.Header), "rows": len(table.Records), "mappingVersion": version, "boundColumns": bound},
		})
		st.AddAudit(model.AuditEvent{
			At: now, DatasetID: ds.ID, Actor: "system",
			Action: "run", TargetType: "dataset", TargetID: ds.ID,
			Summary: "重新导入后增量检查：重跑 " + itoa(rec.Reran) + " 条、复用 " + itoa(rec.Reused) + " 条，当前问题 " + itoa(rec.TotalIssues) + " 个",
			Detail:  map[string]any{"trigger": "reimport", "reranRules": rec.Reran, "reusedRules": rec.Reused, "totalIssues": rec.TotalIssues},
		})
		return map[string]any{"dataset": detailView(ds, s.model.Name()), "run": rec}, nil
	})
}

// readCSVInput accepts either multipart/form-data with a "file" field or
// JSON {"name","csv"}. It returns the display name, filename and CSV text.
func readCSVInput(w http.ResponseWriter, r *http.Request) (name, filename, csvText string, err error) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
			return "", "", "", httpError(http.StatusBadRequest, "上传表单解析失败："+err.Error())
		}
		file, header, ferr := r.FormFile("file")
		if ferr != nil {
			return "", "", "", httpError(http.StatusBadRequest, "缺少上传文件字段 file")
		}
		defer file.Close()
		data, rerr := io.ReadAll(io.LimitReader(file, maxUploadBytes))
		if rerr != nil {
			return "", "", "", httpError(http.StatusBadRequest, "读取上传文件失败："+rerr.Error())
		}
		return r.FormValue("name"), header.Filename, string(data), nil
	}
	var req createDatasetRequest
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return "", "", "", httpError(http.StatusBadRequest, "请求体不是合法 JSON："+err.Error())
	}
	if strings.TrimSpace(req.CSV) == "" {
		return "", "", "", httpError(http.StatusBadRequest, "CSV 内容为空（JSON 字段 csv）")
	}
	filename = req.Name
	if filename == "" {
		filename = "导入表格.csv"
	}
	if !strings.HasSuffix(strings.ToLower(filename), ".csv") {
		filename += ".csv"
	}
	return req.Name, filename, req.CSV, nil
}

func buildRevision(prefix, filename string, table *csvx.Table, now time.Time) *model.Revision {
	rev := &model.Revision{
		ID:         quality.NewID(prefix),
		Filename:   filename,
		UploadedAt: now,
		Header:     append([]string{}, table.Header...),
		RowCount:   len(table.Records),
		SHA256:     quality.HashString("header:"+strings.Join(table.Header, "\x1f"), "rows:"+stringsJoinRecords(table.Records)),
	}
	for i, rec := range table.Records {
		lineNo := i + 2
		if i < len(table.Lines) && table.Lines[i] > 0 {
			lineNo = table.Lines[i]
		}
		rev.Rows = append(rev.Rows, model.Row{
			RowID:  rowID(i),
			LineNo: lineNo,
			Cells:  append([]string{}, rec...),
		})
	}
	return rev
}

func buildDatasetFromTable(id, name, filename string, table *csvx.Table, now time.Time) *model.Dataset {
	rev := buildRevision("rev", filename, table, now)
	fields := quality.BuildFields(table, now)
	mapping := quality.BuildInitialMapping(table, fields, 1, now)
	mapping.RevisionID = rev.ID
	rules := quality.ProvisionRules(fields, now)
	return &model.Dataset{
		ID:         id,
		Name:       name,
		CreatedAt:  now,
		UpdatedAt:  now,
		RevisionID: rev.ID,
		Revision:   rev,
		Fields:     fields,
		Mapping:    mapping,
		Rules:      rules,
		Issues:     map[string]*model.Issue{},
		RunStates:  map[string]*model.RuleRunState{},
	}
}

func rowID(index int) string {
	return "r" + pad6(index+1)
}

func pad6(v int) string {
	s := itoa(v)
	for len(s) < 6 {
		s = "0" + s
	}
	return s
}

func stringsJoinRecords(records [][]string) string {
	var b strings.Builder
	for _, rec := range records {
		b.WriteString(strings.Join(rec, "\x1f"))
		b.WriteByte('\n')
	}
	return b.String()
}
