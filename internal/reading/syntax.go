package reading

import (
	"errors"
	"fmt"
	"math/bits"
	"regexp"
	"slices"
	"strings"

	"wordflow/internal/apperr"
)

// 结构信号只用于找候选。标签注明待判的歧义，模型必须逐项引用真实片段。
var cues = []struct {
	label string
	re    *regexp.Regexp
}{
	{"让步从句", regexp.MustCompile(`(?i)\b(although|though|even though|even if)\b`)},
	{"关系从句", regexp.MustCompile(`(?i)\b(which|whose|who|whom)\b`)},
	{"that 结构线索", regexp.MustCompile(`(?i)\bthat\s+[a-z]`)},
	{"条件从句", regexp.MustCompile(`(?i)\b(if|unless|provided that|as long as)\b`)},
	{"时间 / 对比从句", regexp.MustCompile(`(?i)\b(when|before|after|once|while|until|whereas)\b`)},
	{"非谓语开头", regexp.MustCompile(`(?i)^(?:[a-z]{3,}(?:ing|ed)|to [a-z]+|given|built|seen|written|known|faced)\b[^,]+,`)},
	{"因果从句", regexp.MustCompile(`(?i)\b(because|since|so that)\b`)},
	{"比较结构", regexp.MustCompile(`(?i)\b(more|less|rather|better|higher|lower)\b.+\bthan\b|\bas\b.+\bas\b`)},
	{"形式主语线索", regexp.MustCompile(`(?i)^it (is|was|seems|appears)\b.+\b(that|to)\b`)},
	{"并列关联", regexp.MustCompile(`(?i)\bnot only\b.+\bbut\b|\beither\b.+\bor\b|\bneither\b.+\bnor\b`)},
	{"情态动词", regexp.MustCompile(`(?i)\b(must|could|should|might|would|can|may|will|shall)\b`)},
	{"被动语态线索", regexp.MustCompile(`(?i)\b(is|are|was|were|be|been|being)\s+(?:[a-z]+ly\s+)?(?:[a-z]+ed|made|given|known|found|seen|written|built|taken|shown)\b`)},
	{"让步开头 + 关系修饰 + 情态谓语", regexp.MustCompile(`(?i)^(?:although|though|even though)\b.+,\s+[^,]+\b(?:that|who|which)\b.+\b(?:must|can|should|might|would|will)\b`)},
}

func pattern(text string) uint {
	var p uint
	for i, c := range cues {
		if c.re.MatchString(text) {
			p |= 1 << i
		}
	}
	return p
}
func tags(p uint) []string {
	var list []string
	for i, c := range cues {
		if p&(1<<i) != 0 {
			list = append(list, c.label)
		}
	}
	return list
}
func similarity(a, b Source) int {
	common := a.Pattern & b.Pattern
	if common == 0 {
		return 0
	}
	score := 100 * bits.OnesCount(common) / bits.OnesCount(a.Pattern|b.Pattern)
	if common&(1<<12) != 0 {
		score += 60
	}
	if common&0x3ff == 0 && a.Pattern&0x3ff != 0 {
		return 0
	}
	if score < 30 {
		return 0
	}
	return score
}
func (s *session) target() (Source, error) {
	var src Source
	q := s.sources()
	if s.req.Sentence != 0 {
		q = q.Where("sentences.id=?", s.req.Sentence)
	} else if s.req.Question != "" {
		q = q.Where("sentences.text=?", s.req.Question)
	} else {
		return src, apperr.BadRequest("请先选中要分析的原句")
	}
	err := q.Take(&src).Error
	decorate(&src)
	return src, err
}

type analysis struct {
	Ref         int    `json:"ref"`
	Subject     string `json:"subject"`
	Predicate   string `json:"predicate"`
	Parts       []Part `json:"parts"`
	Translation string `json:"translation"`
	Common      string `json:"common"`
	Match       bool   `json:"match"`
}

func applyAnalysis(src *Source, a analysis) bool {
	subject, predicate := strings.TrimSpace(a.Subject), strings.TrimSpace(a.Predicate)
	if subject == "" || predicate == "" || !strings.Contains(src.Text, subject) || !strings.Contains(src.Text, predicate) {
		return false
	}
	src.Parts = []Part{{Label: "主语", Text: subject}, {Label: "谓语", Text: predicate}}
	for _, p := range a.Parts {
		if len(src.Parts) >= 7 {
			break
		}
		if p.Label != "" && len(p.Label) <= 100 && p.Text != "" && strings.Contains(src.Text, p.Text) {
			src.Parts = append(src.Parts, p)
		}
	}
	src.Note = strings.TrimSpace(a.Translation)
	src.Title = strings.TrimSpace(a.Common)
	return true
}

type grammarTarget struct {
	mask uint
	name string
}

// 同一结构约束应用于目标句和跨篇候选，歧义标签还需模型逐句确认。
var grammarTargets = map[string]grammarTarget{
	"":            {},
	"concession":  {1 << 0, "让步从句"},
	"relative":    {1<<1 | 1<<2, "定语从句"},
	"conditional": {1 << 3, "条件从句"},
	"participle":  {1 << 5, "非谓语开头"},
	"passive":     {1 << 11, "被动语态"},
}

func (s *session) syntax(similar bool, focus grammarTarget) error {
	base, err := s.target()
	if err != nil {
		return err
	}
	if focus.mask != 0 && base.Pattern&focus.mask == 0 {
		s.note("所选原句中未找到" + focus.name + "线索，请换一句再试。")
		return nil
	}
	if len(base.Text) > 4000 {
		return apperr.BadRequest("该句过长，请检查原文分句和标点")
	}
	candidates := []Source{base}
	if similar && base.Pattern != 0 {
		var others []Source
		order := fmt.Sprintf("BIT_COUNT(sentences.pattern & %d) DESC, ABS(CAST(sentences.words AS SIGNED) - %d), sentences.id", base.Pattern, base.Words)
		q := s.sources().Where("sentences.document_id<>? AND sentences.text<>? AND (sentences.pattern & ?)<>0 AND LENGTH(sentences.text)<=2000", base.DocumentID, base.Text, base.Pattern)
		if focus.mask != 0 {
			q = q.Where("(sentences.pattern & ?)<>0", focus.mask)
		}
		if err := q.Order(order).Limit(160).Find(&others).Error; err != nil {
			return err
		}
		slices.SortStableFunc(others, func(a, b Source) int { return similarity(base, b) - similarity(base, a) })
		perDoc := map[uint]int{}
		for _, v := range others {
			if len(candidates) >= 6 || similarity(base, v) == 0 {
				break
			}
			if perDoc[v.DocumentID] >= 2 {
				continue
			}
			perDoc[v.DocumentID]++
			decorate(&v)
			candidates = append(candidates, v)
		}
		s.step("按从句、修饰与谓语结构找到 %d 条跨篇候选", len(candidates)-1)
	}
	texts := map[int]string{}
	for i, v := range candidates {
		texts[i+1] = v.Text
	}
	var parsed struct {
		Items []analysis `json:"items"`
	}
	instruction := ""
	if focus.mask != 0 {
		instruction = "重点核对" + focus.name + "。目标句和候选句都具有这一结构时才可判为相似。"
	}
	err = s.ask(instruction+`逐句拆解。1 是目标句，其他句只在主从句结构和修饰关系相近时 match=true，不能用话题相近代替。subject 是主句核心主语，predicate 为主谓语。subject、predicate 和 parts.text 必须逐字连续摘自该句，不能加省略号。parts 标明其他从句、非谓语的作用和修饰对象。common 用中文概括第1句句型或与第1句的异同，translation 是中文翻译。格式 {"items":[{"ref":1,"subject":"","predicate":"","parts":[{"label":"","text":""}],"translation":"","common":"","match":true}]}`, texts, &parsed)
	if err != nil {
		var e *apperr.Error
		if !errors.As(err, &e) || e.Status != 502 {
			return err
		}
	}
	valid := map[int]analysis{}
	for _, a := range parsed.Items {
		valid[a.Ref] = a
	}
	for i, row := range candidates {
		a, ok := valid[i+1]
		if ok && applyAnalysis(&row, a) {
			if i > 0 && !a.Match {
				continue
			}
		} else {
			if i > 0 && err == nil {
				continue
			}
			row.Title = "本地结构提示"
			row.Note = "未取得可核对的 AI 拆解，标签与相似度仅作筛选线索。"
		}
		if i == 0 {
			row.Title = "目标原句 · " + row.Title
		}
		s.out.Sources = append(s.out.Sources, row)
	}
	if similar && len(s.out.Sources) == 1 {
		s.note("其他资料中没有找到足够相近的结构。")
	}
	if err != nil {
		s.note("AI 暂时不可用，已保留本地结构匹配结果。")
	}
	if len(s.out.Sources[0].Parts) > 0 {
		s.step("已核对主句主语、谓语及原文片段")
	}
	return nil
}
