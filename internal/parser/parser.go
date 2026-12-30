// Package parser 负责从上传文件中提取文本、清洗文本，并切分成适合后续处理的文本块。
package parser

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 默认单个文本块的最大字符数。
const DefaultMaxChunkChars = 1500

var (
	multiNewlines = regexp.MustCompile(`\n{3,}`)
	multiSpaces   = regexp.MustCompile(`[^\S\n]+`)
)

// Extract 根据文件类型提取文本。fileType 取值为 txt 或 pdf。
func Extract(fileType string, r io.Reader) (string, error) {
	switch fileType {
	case "txt":
		return extractTXT(r)
	case "pdf":
		return extractPDF(r)
	default:
		return "", fmt.Errorf("不支持的文件类型: %s", fileType)
	}
}

// Clean 规范化空白字符，并修复 PDF 提取时被硬换行打断的句子。
func Clean(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ReplaceAll(text, "\u00a0", " ")
	text = strings.ReplaceAll(text, "\ufeff", "")
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(multiSpaces.ReplaceAllString(line, " "))
	}
	text = strings.Join(joinBrokenLines(lines), "\n")
	text = multiNewlines.ReplaceAllString(text, "\n\n")
	return strings.Trim(text, "\n ")
}

// SplitChunks 先按空行分段，再把相邻段落合并成不超过 maxChars 的块；超长段落按句子切开。
func SplitChunks(text string, maxChars int) []string {
	if maxChars <= 0 {
		maxChars = DefaultMaxChunkChars
	}
	var chunks []string
	var current []string
	length := 0

	flush := func() {
		if len(current) > 0 {
			chunks = append(chunks, strings.Join(current, "\n\n"))
			current, length = nil, 0
		}
	}

	for _, para := range strings.Split(text, "\n\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		for _, piece := range splitLongParagraph(para, maxChars) {
			if length+len(piece)+2 > maxChars && len(current) > 0 {
				flush()
			}
			current = append(current, piece)
			length += len(piece) + 2
		}
	}
	flush()
	return chunks
}

var sentenceEnd = regexp.MustCompile(`[^.!?]+[.!?]+["')\]]*\s*`)

// splitLongParagraph 把超过 maxChars 的段落按句子切开，每片仍然尽量不超过 maxChars。
func splitLongParagraph(para string, maxChars int) []string {
	if len(para) <= maxChars {
		return []string{para}
	}
	// 保留无句号的段尾，例如 PDF 中被分页截断的内容。
	var sentences []string
	from := 0
	for _, end := range sentenceEnd.FindAllStringIndex(para, -1) {
		sentences = append(sentences, para[from:end[1]])
		from = end[1]
	}
	if from < len(para) {
		sentences = append(sentences, para[from:])
	}

	var pieces []string
	var current string
	for _, s := range sentences {
		if len(s) > maxChars {
			// 优先在空格处分开，避免把一个完整单词拆成两次出现。
			if current != "" {
				pieces = append(pieces, strings.TrimSpace(current))
				current = ""
			}
			for len(s) > maxChars {
				cut := strings.LastIndexAny(s[:maxChars+1], " \n\t")
				if cut <= 0 {
					cut = maxChars
					for cut > 0 && !utf8.RuneStart(s[cut]) {
						cut--
					}
					if cut == 0 {
						_, cut = utf8.DecodeRuneInString(s)
					}
				}
				if piece := strings.TrimSpace(s[:cut]); piece != "" {
					pieces = append(pieces, piece)
				}
				s = strings.TrimLeft(s[cut:], " \n\t")
			}
			current = s
			continue
		}
		if len(current)+len(s) > maxChars {
			pieces = append(pieces, strings.TrimSpace(current))
			current = ""
		}
		current += s
	}
	if strings.TrimSpace(current) != "" {
		pieces = append(pieces, strings.TrimSpace(current))
	}
	return pieces
}

// joinBrokenLines 合并被 PDF 硬换行拆开的句子：上一行不是以句末标点结尾、且下一行以小写字母或标点开头时，用空格连接。
func joinBrokenLines(lines []string) []string {
	var out []string
	for _, line := range lines {
		if n := len(out); n > 0 && continuesSentence(out[n-1], line) {
			out[n-1] = out[n-1] + " " + line
			continue
		}
		out = append(out, line)
	}
	return out
}

func continuesSentence(prev, next string) bool {
	if prev == "" || next == "" {
		return false
	}
	last := rune(prev[len(prev)-1])
	if strings.ContainsRune(".!?:;\"'”’)]", last) {
		return false
	}
	first := []rune(next)[0]
	return unicode.IsLower(first) || unicode.IsDigit(first) || first == ',' || first == ')'
}
