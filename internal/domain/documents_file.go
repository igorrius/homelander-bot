package domain

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
)

// Content types of the Word and Excel files the Documents module takes.
const (
	typeDocx = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	typeXlsx = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
)

// maxContentTypes caps the unpacked [Content_Types].xml of a Word or Excel file.
const maxContentTypes = 1 << 20

// sniffOffice returns the content type of a .docx or .xlsx file, judged by what is inside; macros reports a file that
// carries macros. Anything else, the old .doc and .xls included, is "".
func sniffOffice(data []byte) (contentType string, macros bool) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", false
	}
	var types []byte
	for _, f := range z.File {
		if strings.EqualFold(f.Name, "[Content_Types].xml") && types == nil {
			rc, err := f.Open()
			if err != nil {
				return "", false
			}
			types, err = io.ReadAll(io.LimitReader(rc, maxContentTypes+1))
			_ = rc.Close()
			if err != nil || len(types) > maxContentTypes {
				return "", false
			}
		}
		if strings.HasSuffix(strings.ToLower(f.Name), "vbaproject.bin") {
			macros = true
		}
	}
	s := strings.ToLower(string(types))
	macros = macros || strings.Contains(s, "macroenabled") || strings.Contains(s, "vbaproject")
	switch {
	case strings.Contains(s, "wordprocessingml.document.main+xml"), strings.Contains(s, "word.document.macroenabled"):
		return typeDocx, macros
	case strings.Contains(s, "spreadsheetml.sheet.main+xml"), strings.Contains(s, "excel.sheet.macroenabled"):
		return typeXlsx, macros
	}
	return "", false
}

// checkLibraryFile checks a file for the Documents module: a PDF, a photo, or a Word or Excel file without macros, up
// to MaxStoredFile. It returns the content type and the clean name.
func checkLibraryFile(v validation, in UploadFile) (contentType, name string) {
	name = cleanFileName(in.Name)
	switch {
	case len(in.Data) == 0:
		v.add("file", "required")
		return "", name
	case len(in.Data) > MaxStoredFile:
		v.add("file", "size")
		return "", name
	}
	if t, ok := SniffDocument(in.Data); ok {
		return t, name
	}
	t, macros := sniffOffice(in.Data)
	switch {
	case t == "":
		v.add("file", "type")
	case macros:
		v.add("file", "macros")
	}
	return t, name
}
