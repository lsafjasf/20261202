package knowledge

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"semanticcache/internal/semantic"
	"semanticcache/internal/store"
)

// Knowledge 加载 JSON 知识文件并提供 mock 检索与生成。
type Knowledge struct {
	file store.KnowledgeFile
}

// Load 读取知识文件。
func Load(path string) (*Knowledge, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f store.KnowledgeFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	if f.Indexes == nil || f.Docs == nil {
		return nil, errors.New("knowledge file missing indexes or docs")
	}
	return &Knowledge{file: f}, nil
}

// File 返回底层知识数据（用于前端展示）。
func (k *Knowledge) File() store.KnowledgeFile {
	return k.file
}

// IndexVersion 返回索引当前版本；索引不存在时返回错误。
func (k *Knowledge) IndexVersion(indexID string) (store.IndexMeta, error) {
	meta, ok := k.file.Indexes[indexID]
	if !ok {
		return store.IndexMeta{}, fmt.Errorf("index %q not found", indexID)
	}
	return meta, nil
}

// User 返回用户元数据。
func (k *Knowledge) User(userID string) (store.UserMeta, error) {
	u, ok := k.file.Users[userID]
	if !ok {
		return store.UserMeta{}, fmt.Errorf("user %q not found", userID)
	}
	return u, nil
}

// HasModel 判断模型版本是否存在。
func (k *Knowledge) HasModel(version string) bool {
	_, ok := k.file.ModelVersions[version]
	return ok
}

// Generate 执行 mock 检索与生成：只在用户权限范围内检索，
// 返回答案文本与引用，引用随缓存一并持久化。
func (k *Knowledge) Generate(indexID, normQuestion string, userScopes []string) (string, []store.Citation, []string) {
	docs := k.file.Docs[indexID]
	qVec := semantic.Embed(normQuestion)
	type scored struct {
		doc   store.Document
		score float64
	}
	allowed := map[string]bool{}
	for _, sc := range store.SortedScopes(userScopes) {
		allowed[sc] = true
	}
	ranked := []scored{}
	usedScopes := map[string]bool{}
	for _, doc := range docs {
		if !scopeAllowed(doc.Scopes, allowed) {
			continue
		}
		docVec := semantic.Embed(semantic.Normalize(doc.Title + " " + doc.Content))
		ranked = append(ranked, scored{doc: doc, score: semantic.Cosine(qVec, docVec)})
		for _, sc := range doc.Scopes {
			usedScopes[sc] = true
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		return ranked[i].score > ranked[j].score
	})

	citations := []store.Citation{}
	titles := []string{}
	for _, item := range ranked {
		if item.score <= 0 || len(citations) >= 3 {
			break
		}
		citations = append(citations, store.Citation{
			DocID:   item.doc.ID,
			Title:   item.doc.Title,
			Scopes:  store.SortedScopes(item.doc.Scopes),
			Snippet: truncate(item.doc.Content, 120),
		})
		titles = append(titles, item.doc.Title)
	}

	answer := buildAnswer(normQuestion, titles)
	return answer, citations, mapKeys(usedScopes)
}

func scopeAllowed(docScopes []string, allowed map[string]bool) bool {
	for _, sc := range docScopes {
		if allowed[sc] {
			return true
		}
	}
	return false
}

func buildAnswer(question string, titles []string) string {
	if len(titles) == 0 {
		return "在当前权限范围内未检索到与「" + question + "」相关的知识文档，因此无法给出基于索引的回答。"
	}
	var b strings.Builder
	b.WriteString("关于「")
	b.WriteString(question)
	b.WriteString("」，本地 mock 模型基于以下知识文档生成回答：")
	for i, t := range titles {
		b.WriteString(fmt.Sprintf(" %d) %s；", i+1, t))
	}
	b.WriteString("详细出处见引用列表。")
	return b.String()
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func mapKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
