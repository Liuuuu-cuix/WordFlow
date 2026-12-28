package wordbank

import (
	"context"
	"encoding/csv"
	"os"
	"regexp"
	"strings"
	"testing"

	"wordflow/internal/model"
	"wordflow/internal/testutil"
)

// ecdictRow 生成一行 ECDICT 格式的记录（13 列）。
func ecdictRow(word, phonetic, translation, tag, exchange string) []string {
	row := make([]string, 13)
	row[ecdWord] = word
	row[ecdPhonetic] = phonetic
	row[ecdTranslation] = translation
	row[ecdTag] = tag
	row[ecdExchange] = exchange
	return row
}

func buildCSV(t *testing.T, rows [][]string) string {
	t.Helper()
	var sb strings.Builder
	w := csv.NewWriter(&sb)
	for _, r := range rows {
		if err := w.Write(r); err != nil {
			t.Fatal(err)
		}
	}
	w.Flush()
	return sb.String()
}

func TestBuild(t *testing.T) {
	src := buildCSV(t, [][]string{
		ecdictRow("improve", "ɪm'pruːv", "vt. 改善，改进\nvi. 变得更好", "cet4 cet6 ky", "p:improved/d:improved/i:improving/3:improves"),
		ecdictRow("assess", "ə'ses", "vt. 评定；估价", "cet6 ky", "3:assesses/p:assessed"),
		ecdictRow("apple", "'æpl", "n. 苹果", "zk gk cet4", "s:apples"),
		ecdictRow("a bit of", "", "少许", "cet4", ""),
		ecdictRow("zebra", "'zebrə", "n. 斑马", "zk gk", ""),
	})

	var out strings.Builder
	count, err := Build(strings.NewReader(src), &out)
	if err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("应筛出 3 个四六级词汇，实际 %d", count)
	}

	entries, err := ReadCSV(strings.NewReader(out.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("应读回 3 条，实际 %d", len(entries))
	}

	improve := entries[0]
	if improve.Word != "improve" || improve.Level != model.LevelCET6 {
		t.Errorf("improve 词条不符: %+v", improve)
	}
	if improve.Meaning != "vt. 改善，改进；vi. 变得更好" {
		t.Errorf("释义应合并为一行，实际 %q", improve.Meaning)
	}

	// 同时带 cet4 和 cet6 标签的词归为六级，只有 cet4 的归为四级。
	if entries[1].Word != "assess" || entries[1].Level != model.LevelCET6 {
		t.Errorf("assess 应为六级: %+v", entries[1])
	}
	if entries[2].Word != "apple" || entries[2].Level != model.LevelCET4 {
		t.Errorf("apple 应为四级: %+v", entries[2])
	}
}

func TestReadCSVRejectsBadHeader(t *testing.T) {
	if _, err := ReadCSV(strings.NewReader("a,b,c\n1,2,3\n")); err == nil {
		t.Error("文件头不符时应报错")
	}
}

func TestBundledMeanings(t *testing.T) {
	file, err := os.Open("../../data/words.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	entries, err := ReadCSV(file)
	if err != nil {
		t.Fatal(err)
	}

	// 每组释义都要有词性，联合词性共用一组中文义项。
	group := regexp.MustCompile(`^[a-z]+\.( & [a-z]+\.)* [^；]+$`)
	for _, e := range entries {
		if e.Meaning == "" && (e.Word == "ar" || e.Word == "ath" || e.Word == "h" || e.Word == "nj.") {
			continue // 旧词表的残片，无法从原文恢复释义。
		}
		for _, part := range strings.Split(e.Meaning, "；") {
			if !group.MatchString(part) || strings.Contains(part, "序号单词注音释义") {
				t.Errorf("%s 的词性或释义格式错误：%q", e.Word, part)
			}
		}
	}
}

func TestImportIsRepeatable(t *testing.T) {
	db := testutil.NewDB(t)
	entries := []Entry{
		{Word: "improve", Meaning: "vt. 改善", Level: model.LevelCET4},
		{Word: "assess", Meaning: "vt. 评定", Level: model.LevelCET6},
	}
	if err := Import(context.Background(), db, entries); err != nil {
		t.Fatal(err)
	}

	var count int64
	db.Model(&model.Word{}).Count(&count)
	if count != 2 {
		t.Fatalf("导入后应有 2 个词条，实际 %d", count)
	}

	// 再次导入：不产生重复，且更新已有词条。
	entries[1].Meaning = "vt. 评定；估价"
	if err := Import(context.Background(), db, entries); err != nil {
		t.Fatal(err)
	}
	db.Model(&model.Word{}).Count(&count)
	if count != 2 {
		t.Fatalf("重复导入后仍应有 2 个词条，实际 %d", count)
	}
	var assess model.Word
	db.Where("word = ?", "assess").First(&assess)
	if assess.Meaning != "vt. 评定；估价" {
		t.Errorf("重复导入应更新释义，实际 %q", assess.Meaning)
	}
}
