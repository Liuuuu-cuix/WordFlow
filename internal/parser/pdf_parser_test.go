package parser

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// buildPDF 生成一个只含一页文字的最小 PDF，用于测试提取逻辑。
func buildPDF(text string) []byte {
	stream := fmt.Sprintf("BT /F1 12 Tf 72 720 Td (%s) Tj ET", text)
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}

	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects)+1)
	for i, obj := range objects {
		offsets[i+1] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(objects)+1)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(objects); i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return buf.Bytes()
}

func TestExtractPDF(t *testing.T) {
	text, err := Extract("pdf", bytes.NewReader(buildPDF("Hello PDF world")))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "Hello PDF world") {
		t.Errorf("应提取出 PDF 中的文字，实际: %q", text)
	}
}

func TestExtractPDFWithoutText(t *testing.T) {
	pdf := buildPDF("Hello")
	// 去掉文字绘制指令，模拟没有文本内容的扫描件。
	blank := bytes.Replace(pdf, []byte("(Hello) Tj"), []byte("() Tj"), 1)
	if _, err := Extract("pdf", bytes.NewReader(blank)); err == nil {
		t.Error("没有文字的 PDF 应报错")
	}
}
