// Package vocab 负责把文本中的单词匹配到四六级词库，并处理简单的词形还原。
package vocab

import (
	"regexp"
	"strings"

	"wordflow/internal/ai"
	"wordflow/internal/model"
)

// Bank 是加载到内存中的四六级词库。
type Bank struct {
	// byWord 的键是词库原形（小写），值是词条在数据库中的 ID。
	byWord map[string]uint
}

func NewBank(words []model.Word) *Bank {
	b := &Bank{byWord: make(map[string]uint, len(words))}
	for _, w := range words {
		b.byWord[strings.ToLower(w.Word)] = w.ID
	}
	return b
}

// Len 返回词库中的词条数量。
func (b *Bank) Len() int { return len(b.byWord) }

// WordID 返回原形对应的词条 ID；不在词库中时返回 false。
func (b *Bank) WordID(lemma string) (uint, bool) {
	id, ok := b.byWord[strings.ToLower(lemma)]
	return id, ok
}

// Lookup 判断文中的一个单词是否属于词库，返回它的原形。
// 依次尝试：原形直接命中 → 常见屈折后缀规则。
func (b *Bank) Lookup(token string) (string, bool) {
	token = strings.ToLower(token)
	if _, ok := b.byWord[token]; ok {
		return token, true
	}
	for _, base := range stripInflection(token) {
		if _, ok := b.byWord[base]; ok {
			return base, true
		}
	}
	return "", false
}

var (
	tokenPattern = regexp.MustCompile(`[A-Za-z]+(?:'[A-Za-z]+)?`)
	quoteChars   = `"'“”‘’()[]`
)

// stripInflection 按常见英语屈折变化依次去掉词尾，得到可能的原形候选。
func stripInflection(token string) []string {
	var bases []string
	add := func(s string) {
		if len(s) >= 2 {
			bases = append(bases, s)
		}
	}
	switch {
	case strings.HasSuffix(token, "ies") && len(token) > 4:
		add(token[:len(token)-3] + "y")
	case strings.HasSuffix(token, "ied") && len(token) > 4:
		add(token[:len(token)-3] + "y")
	case strings.HasSuffix(token, "ly") && len(token) > 4:
		// considerably → considerable
		add(token[:len(token)-2] + "le")
	}
	for _, suffix := range []string{"ing", "ed", "es", "s", "er", "est", "ly"} {
		if strings.HasSuffix(token, suffix) {
			base := token[:len(token)-len(suffix)]
			add(base)
			add(base + "e")
		}
	}
	return bases
}

// Occurrence 是候选词在一篇文档中的一次出现。
type Occurrence struct {
	Candidate ai.Candidate
	Sentence  string
}

// Scan 找出文本中出现的四六级词汇，按首次出现的位置排序，并按原形去重。
func (b *Bank) Scan(text string) []Occurrence {
	seen := map[string]bool{}
	var found []Occurrence
	for _, loc := range tokenPattern.FindAllStringIndex(text, -1) {
		token := text[loc[0]:loc[1]]
		if len(token) < 2 {
			continue
		}
		lemma, ok := b.Lookup(token)
		if !ok || seen[lemma] {
			continue
		}
		seen[lemma] = true
		found = append(found, Occurrence{
			Candidate: ai.Candidate{Form: strings.ToLower(token), Lemma: lemma},
			Sentence:  sentenceAt(text, loc[0], loc[1]),
		})
	}
	return found
}

// sentenceAt 取包含 [start, end) 这个词的句子：向两侧扩展到最近的句末标点或换行。
func sentenceAt(text string, start, end int) string {
	left := strings.LastIndexAny(text[:start], ".!?\n") + 1
	right := len(text)
	if i := strings.IndexAny(text[end:], ".!?\n"); i >= 0 {
		right = end + i + 1
	}
	return strings.Trim(text[left:right], " \t\r\n"+quoteChars)
}
