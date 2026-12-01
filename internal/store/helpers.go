package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"contentapproval/internal/model"
)

func (s *Store) findByIDLocked(id string) *model.Article {
	for _, a := range s.db.Articles {
		if a.ID == id {
			return a
		}
	}
	return nil
}

// persistLocked 先写临时文件再原子重命名，避免半截 JSON。
func (s *Store) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.db, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	return nil
}

func (s *Store) newIDLocked(prefix string) string {
	s.db.Seq++
	b := make([]byte, 3)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%s-%d", prefix, s.db.Seq)
	}
	return fmt.Sprintf("%s-%d-%s", prefix, s.db.Seq, hex.EncodeToString(b))
}

func previousVersion(a *model.Article) *model.Version {
	if len(a.Versions) < 2 {
		return nil
	}
	return &a.Versions[len(a.Versions)-2]
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func sameContent(title string, paras []model.Paragraph, oldTitle string, oldParas []model.Paragraph) bool {
	if title != oldTitle || len(paras) != len(oldParas) {
		return false
	}
	for i := range paras {
		if paras[i].ID != oldParas[i].ID || paras[i].Text != oldParas[i].Text {
			return false
		}
	}
	return true
}

// normalizeParagraphs 清理空白、补齐/去重段落 ID，并丢弃空白段落。
func normalizeParagraphs(in []model.Paragraph, s *Store) []model.Paragraph {
	out := make([]model.Paragraph, 0, len(in))
	used := map[string]bool{}
	for _, p := range in {
		text := strings.TrimSpace(p.Text)
		if text == "" {
			continue
		}
		id := strings.TrimSpace(p.ID)
		if id == "" || used[id] {
			id = s.newIDLocked("p")
		}
		used[id] = true
		out = append(out, model.Paragraph{ID: id, Text: text})
	}
	return out
}

func normalizeAnchors(in []model.Anchor, s *Store) []model.Anchor {
	out := make([]model.Anchor, 0, len(in))
	for _, a := range in {
		pid := strings.TrimSpace(a.ParagraphID)
		if pid == "" {
			continue
		}
		note := strings.TrimSpace(a.Note)
		if note == "" {
			note = "问题位置"
		}
		id := strings.TrimSpace(a.ID)
		if id == "" {
			id = s.newIDLocked("anc")
		}
		out = append(out, model.Anchor{
			ID: id, ParagraphID: pid,
			Quote: strings.TrimSpace(a.Quote), Note: note,
			CreatedAt: time.Now(),
		})
	}
	return out
}

func cloneParagraphs(ps []model.Paragraph) []model.Paragraph {
	if ps == nil {
		return []model.Paragraph{}
	}
	out := make([]model.Paragraph, len(ps))
	copy(out, ps)
	return out
}

func cloneArticle(a *model.Article) *model.Article {
	data, err := json.Marshal(a)
	if err != nil {
		// 模型只含可序列化基础类型，不会发生。
		panic(err)
	}
	var out model.Article
	if err := json.Unmarshal(data, &out); err != nil {
		panic(err)
	}
	if out.Analyses == nil {
		out.Analyses = map[string]model.Analysis{}
	}
	return &out
}

func cloneReview(r *model.Review) *model.Review {
	data, _ := json.Marshal(r)
	var out model.Review
	_ = json.Unmarshal(data, &out)
	return &out
}

func cloneDB(db *model.DB) *model.DB {
	data, _ := json.Marshal(db)
	var out model.DB
	_ = json.Unmarshal(data, &out)
	return &out
}
