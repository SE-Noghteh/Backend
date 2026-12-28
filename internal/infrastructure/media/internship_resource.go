package media

import (
	"archive/zip"
	"bufio"
	"context"
	"io"
	"path/filepath"
	"strings"

	"zedlancer/backend/internal/domain/ports"
)

func (v *Validator) InternshipResource(ctx context.Context, file ports.UploadFile) (*ports.ValidatedFile, string, error) {
	const documentLimit = 25 * 1024 * 1024
	extension := strings.ToLower(filepath.Ext(file.Name))
	switch extension {
	case ".mp4", ".mov", ".webm":
		out, err := v.validateVideo(ctx, file, 100*1024*1024, false)
		return out, "video", err
	case ".pdf":
		out, err := validateDocument(file, documentLimit)
		return out, "pdf", err
	case ".png", ".jpg", ".jpeg":
		out, err := validateDocument(file, documentLimit)
		return out, "image", err
	case ".vtt":
		size, _, err := inspect(file, 2*1024*1024)
		if err != nil {
			return nil, "", err
		}
		line, _, err := bufio.NewReader(file.Body).ReadLine()
		if err != nil || strings.TrimSpace(strings.TrimPrefix(string(line), "\uFEFF")) != "WEBVTT" {
			return nil, "", invalid("subtitle must have a WEBVTT header")
		}
		if _, err := file.Body.Seek(0, io.SeekStart); err != nil {
			return nil, "", err
		}
		return &ports.ValidatedFile{UploadFile: file, Size: size, ContentType: "text/vtt", Extension: extension}, "subtitle", nil
	case ".docx", ".pptx", ".xlsx":
		out, err := validateOfficeResource(file, extension, documentLimit)
		return out, "document", err
	default:
		return nil, "", invalid("unsupported internship resource format")
	}
}

func validateOfficeResource(file ports.UploadFile, extension string, limit int64) (*ports.ValidatedFile, error) {
	size, _, err := inspect(file, limit)
	if err != nil {
		return nil, err
	}
	readerAt, ok := file.Body.(io.ReaderAt)
	if !ok {
		return nil, invalid("office file must support random access")
	}
	office := map[string]struct{ path, mime string }{
		".docx": {"word/document.xml", "wordprocessingml.document"},
		".pptx": {"ppt/presentation.xml", "presentationml.presentation"},
		".xlsx": {"xl/workbook.xml", "spreadsheetml.sheet"},
	}[extension]
	archive, err := zip.NewReader(readerAt, size)
	if err != nil {
		return nil, invalid("office file is not a valid Open XML package")
	}
	var contentTypes, mainDocument bool
	for _, entry := range archive.File {
		switch entry.Name {
		case "[Content_Types].xml":
			contentTypes = true
		case office.path:
			mainDocument = true
		}
	}
	if !contentTypes || !mainDocument {
		return nil, invalid("office package does not match the file extension")
	}
	return &ports.ValidatedFile{UploadFile: file, Size: size,
		ContentType: "application/vnd.openxmlformats-officedocument." + office.mime, Extension: extension}, nil
}
