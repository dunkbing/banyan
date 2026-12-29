package agents

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

// maxSheetBytes bounds one unpacked part of a workbook, so a small file cannot fill the memory.
const maxSheetBytes = 32 << 20

// cell is one number or text of a sheet, with the labels of its row (first column) and column (header row).
type cell struct {
	sheet, ref           string
	row, column          int
	rowLabel, columnName string
	value                string
}

// readWorkbook is the labelled cells of an .xlsx file: values as Excel last saved them.
// shortcut: one table per sheet, its header is the first row with two or more cells; read sheets with several
// tables when a customer has them.
func readWorkbook(data []byte) ([]cell, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	var book struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			ID   string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := readPart(archive, "xl/workbook.xml", &book); err != nil {
		return nil, err
	}
	var links struct {
		List []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := readPart(archive, "xl/_rels/workbook.xml.rels", &links); err != nil {
		return nil, err
	}
	type richText struct {
		Text string `xml:"t"`
		Runs []struct {
			Text string `xml:"t"`
		} `xml:"r"`
	}
	join := func(t richText) string {
		text := t.Text
		for _, run := range t.Runs {
			text += run.Text
		}
		return strings.TrimSpace(text)
	}
	var shared struct {
		Items []richText `xml:"si"`
	}
	if _, err := archive.Open("xl/sharedStrings.xml"); err == nil {
		if err := readPart(archive, "xl/sharedStrings.xml", &shared); err != nil {
			return nil, err
		}
	}
	var cells []cell
	for _, sheet := range book.Sheets {
		target := ""
		for _, link := range links.List {
			if link.ID == sheet.ID {
				target = link.Target
			}
		}
		if !strings.HasPrefix(target, "/") {
			target = "/xl/" + target
		}
		var table struct {
			Rows []struct {
				Cells []struct {
					Ref    string   `xml:"r,attr"`
					Type   string   `xml:"t,attr"`
					Value  string   `xml:"v"`
					Inline richText `xml:"is"`
				} `xml:"c"`
			} `xml:"sheetData>row"`
		}
		if err := readPart(archive, strings.TrimPrefix(path.Clean(target), "/"), &table); err != nil {
			return nil, err
		}
		var header map[int]string
		for _, row := range table.Rows {
			values := map[int]string{}
			refs := map[int]string{}
			number := 0
			for _, c := range row.Cells {
				column, line, ok := parseRef(c.Ref)
				if !ok {
					return nil, fmt.Errorf("sheet %s: cell reference %q", sheet.Name, c.Ref)
				}
				value := c.Value
				switch c.Type {
				case "s":
					i, err := strconv.Atoi(value)
					if err != nil || i < 0 || i >= len(shared.Items) {
						return nil, fmt.Errorf("sheet %s: cell %s has no text", sheet.Name, c.Ref)
					}
					value = join(shared.Items[i])
				case "inlineStr":
					value = join(c.Inline)
				case "e":
					value = ""
				}
				if value != "" {
					values[column], refs[column], number = value, c.Ref, line
				}
			}
			switch {
			case header == nil && len(values) >= 2:
				header = values
			case header != nil && values[1] != "":
				for column, value := range values {
					if column > 1 && header[column] != "" {
						cells = append(cells, cell{sheet: sheet.Name, ref: refs[column], row: number, column: column,
							rowLabel: values[1], columnName: header[column], value: value})
					}
				}
			}
		}
	}
	return cells, nil
}

func readPart(archive *zip.Reader, name string, into any) error {
	file, err := archive.Open(name)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxSheetBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxSheetBytes {
		return fmt.Errorf("%s is too large", name)
	}
	return xml.Unmarshal(data, into)
}

// parseRef is the column (A is 1) and row of a reference such as C7.
func parseRef(ref string) (column, row int, ok bool) {
	i := 0
	for ; i < len(ref) && ref[i] >= 'A' && ref[i] <= 'Z'; i++ {
		column = column*26 + int(ref[i]-'A') + 1
	}
	row, err := strconv.Atoi(ref[i:])
	return column, row, err == nil && i > 0 && i < 4 && row > 0
}
