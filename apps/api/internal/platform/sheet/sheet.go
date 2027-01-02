package sheet

import (
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
)

const BOM = "\ufeff"

var misreadBySpreadsheets = regexp.MustCompile(`^(?:[=+\-@＝＋－＠\t\r\n]|(?:0\d+|\d{16,}|\d{1,4}(?:[-/.:]\d{1,2})*[-/.:](?:\d{1,2}|\d{4}))$)`)

func NewWriter(w io.Writer, header ...string) (*csv.Writer, error) {
	if _, err := io.WriteString(w, BOM); err != nil {
		return nil, fmt.Errorf("寫入 CSV 失敗：%w", err)
	}
	out := csv.NewWriter(w)
	out.UseCRLF = true
	if err := out.Write(header); err != nil {
		return nil, fmt.Errorf("寫入 CSV 的標題失敗：%w", err)
	}
	return out, nil
}

func Text(text string) string {
	if misreadBySpreadsheets.MatchString(text) {
		return "'" + text
	}
	return text
}
