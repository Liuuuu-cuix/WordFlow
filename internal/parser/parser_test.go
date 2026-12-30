package parser

import (
	"fmt"
	"strings"
	"testing"
)

func TestExtractTXT(t *testing.T) {
	text, err := Extract("txt", strings.NewReader("\ufeffThe results have\r\nsignificantly improved.\r\n\r\nNext paragraph."))
	if err != nil {
		t.Fatal(err)
	}
	want := "The results have significantly improved.\n\nNext paragraph."
	if text != want {
		t.Errorf("提取结果不符:\n got: %q\nwant: %q", text, want)
	}
}

func TestExtractRejectsBadInput(t *testing.T) {
	if _, err := Extract("txt", strings.NewReader("\xc4\xe3\xba\xc3")); err == nil {
		t.Error("非 UTF-8 的 TXT 应报错")
	}
	if _, err := Extract("pdf", strings.NewReader("not a pdf")); err == nil {
		t.Error("无效的 PDF 应报错")
	}
	if _, err := Extract("docx", strings.NewReader("x")); err == nil {
		t.Error("不支持的类型应报错")
	}
}

func TestCleanJoinsBrokenLines(t *testing.T) {
	raw := "The results have\nsignificantly improved.\nIt matters.\n  Next   paragraph  "
	got := Clean(raw)
	want := "The results have significantly improved.\nIt matters.\nNext paragraph"
	if got != want {
		t.Errorf("清洗结果不符:\n got: %q\nwant: %q", got, want)
	}
}

func TestSplitChunks(t *testing.T) {
	t.Run("未结束的段尾、完整单词与多字节字符", func(t *testing.T) {
		text := "Trees help. We address extreme heat in summer — address"
		got := strings.Join(SplitChunks(text, 18), " ")
		if got != text {
			t.Fatalf("切块丢失文本或切断单词 %q", got)
		}
	})
	t.Run("短段落合并成一个块", func(t *testing.T) {
		chunks := SplitChunks("First paragraph.\n\nSecond paragraph.\n\nThird paragraph.", 1500)
		if len(chunks) != 1 {
			t.Fatalf("应合并为 1 个块，实际 %d 个: %q", len(chunks), chunks)
		}
	})

	t.Run("超过长度时按段落边界拆分", func(t *testing.T) {
		paras := make([]string, 10)
		for i := range paras {
			paras[i] = fmt.Sprintf("Paragraph %d with some words.", i)
		}
		chunks := SplitChunks(strings.Join(paras, "\n\n"), 100)
		if len(chunks) < 2 {
			t.Fatalf("总长 %d 应拆成多个块，实际 %d 个", len(strings.Join(paras, "\n\n")), len(chunks))
		}
		for i, c := range chunks {
			if len(c) > 100 {
				t.Errorf("第 %d 个块长度 %d 超过上限 100", i, len(c))
			}
		}
		// 内容不丢失、不重复
		joined := strings.Join(chunks, " ")
		for i := range paras {
			if strings.Count(joined, paras[i]) != 1 {
				t.Errorf("段落 %d 应恰好出现一次", i)
			}
		}
	})

	t.Run("超长段落按句子拆分", func(t *testing.T) {
		var sb strings.Builder
		for i := 0; i < 40; i++ {
			fmt.Fprintf(&sb, "This is sentence number %d in a long paragraph. ", i)
		}
		chunks := SplitChunks(sb.String(), 200)
		if len(chunks) < 3 {
			t.Fatalf("超长段落应拆成多块，实际 %d 个", len(chunks))
		}
		for _, c := range chunks {
			if strings.HasPrefix(c, " ") {
				t.Errorf("块的开头不应有空白: %q", c[:10])
			}
		}
	})

	t.Run("空文本", func(t *testing.T) {
		if chunks := SplitChunks("  \n\n  ", 100); len(chunks) != 0 {
			t.Errorf("空文本应返回 0 个块，实际 %d", len(chunks))
		}
	})
}
