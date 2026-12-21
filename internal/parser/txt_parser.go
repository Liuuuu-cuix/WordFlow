package parser

import (
	"fmt"
	"io"
	"unicode/utf8"
)

func extractTXT(r io.Reader) (string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return "", fmt.Errorf("读取 TXT 文件失败: %w", err)
	}
	if !utf8.Valid(data) {
		return "", fmt.Errorf("TXT 文件不是 UTF-8 编码")
	}
	return Clean(string(data)), nil
}
