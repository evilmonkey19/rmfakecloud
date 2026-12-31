package fs

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
	"github.com/google/uuid"
	log "github.com/sirupsen/logrus"
	pdf "github.com/unidoc/unipdf/v3/model"
)

const maxImagePixels = 80000000

type spooledFile struct {
	file *os.File
	path string
	size int64
	hash string
}

func (s *spooledFile) cleanup() {
	if s == nil {
		return
	}
	if s.file != nil {
		_ = s.file.Close()
	}
	_ = os.Remove(s.path)
}

// spoolUpload writes an upload to a temporary file on disk while hashing it.
// Nothing is kept in memory, so large files are streamed without a size limit.
func spoolUpload(dir string, r io.Reader, maxSize int64) (*spooledFile, error) {
	f, err := os.CreateTemp(dir, "import-")
	if err != nil {
		return nil, err
	}
	cleanup := func() {
		_ = f.Close()
		_ = os.Remove(f.Name())
	}
	h := sha256.New()
	var src io.Reader = r
	if maxSize > 0 {
		src = io.LimitReader(r, maxSize+1)
	}
	n, err := io.Copy(io.MultiWriter(f, h), src)
	if err != nil {
		cleanup()
		return nil, err
	}
	if maxSize > 0 && n > maxSize {
		cleanup()
		return nil, storage.ErrFileTooLarge
	}
	if err := f.Sync(); err != nil {
		cleanup()
		return nil, err
	}
	return &spooledFile{
		file: f,
		path: f.Name(),
		size: n,
		hash: hex.EncodeToString(h.Sum(nil)),
	}, nil
}

func hashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func readZipEntry(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	if limit <= 0 {
		limit = 16 << 20
	}
	data, err := io.ReadAll(io.LimitReader(rc, limit))
	if err != nil {
		return nil, err
	}
	return data, nil
}

// detectImportKind checks the actual file contents instead of trusting the
// extension supplied by the client.
func detectImportKind(f *os.File, size int64) (string, error) {
	header := make([]byte, 512)
	n, err := f.ReadAt(header, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	header = header[:n]
	switch {
	case bytes.HasPrefix(header, []byte("%PDF-")):
		return "pdf", nil
	case bytes.HasPrefix(header, []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}):
		return "png", nil
	case len(header) >= 3 && header[0] == 0xff && header[1] == 0xd8 && header[2] == 0xff:
		return "jpg", nil
	case len(header) >= 4 && header[0] == 'P' && header[1] == 'K' &&
		((header[2] == 3 && header[3] == 4) || (header[2] == 5 && header[3] == 6) || (header[2] == 7 && header[3] == 8)):
		zr, err := zip.NewReader(f, size)
		if err != nil {
			return "", storage.ErrUnsupportedType
		}
		hasContainer := false
		hasMetadata := false
		hasContent := false
		for _, zf := range zr.File {
			name := strings.TrimPrefix(strings.ReplaceAll(zf.Name, "\\", "/"), "/")
			if name == "META-INF/container.xml" {
				hasContainer = true
			}
			if name == "mimetype" {
				if data, err := readZipEntry(zf, 256); err == nil && strings.TrimSpace(string(data)) == "application/epub+zip" {
					hasContainer = true
				}
			}
			if name != "" && !strings.Contains(name, "/") {
				if strings.HasSuffix(name, storage.MetadataFileExt) {
					hasMetadata = true
				}
				if strings.HasSuffix(name, storage.ContentFileExt) {
					hasContent = true
				}
			}
		}
		if hasContainer {
			return "epub", nil
		}
		if hasMetadata && hasContent {
			return "rmdoc", nil
		}
	}
	return "", storage.ErrUnsupportedType
}

func baseDocumentName(filename string) string {
	base := filepath.Base(strings.ReplaceAll(filename, "\\", "/"))
	if base == "." || base == string(filepath.Separator) || base == "" {
		base = "Untitled"
	}
	if ext := filepath.Ext(base); ext != "" {
		base = strings.TrimSuffix(base, ext)
	}
	base = strings.TrimSpace(base)
	if base == "" {
		base = "Untitled"
	}
	return base
}

func findExistingDoc(tree *models.HashTree, parent, name string) *models.HashDoc {
	if tree == nil {
		return nil
	}
	for _, d := range tree.Docs {
		if d == nil || d.Deleted || d.CollectionType == common.CollectionType {
			continue
		}
		if d.Parent == parent && d.DocumentName == name {
			return d
		}
	}
	return nil
}

func uniqueDocumentName(tree *models.HashTree, parent, name string) string {
	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s (%d)", name, i)
		if findExistingDoc(tree, parent, candidate) == nil {
			return candidate
		}
	}
}

// resolveConflict applies the requested duplicate policy and returns the final
// visible name and, for replacement, the id of the document to remove.
func resolveConflict(tree *models.HashTree, parent, name, conflict string) (string, string, error) {
	existing := findExistingDoc(tree, parent, name)
	if existing == nil {
		return name, "", nil
	}
	switch strings.ToLower(strings.TrimSpace(conflict)) {
	case "keep", "keepboth", "keep-both":
		return uniqueDocumentName(tree, parent, name), "", nil
	case "replace":
		return name, existing.EntryName, nil
	case "allow", "duplicate":
		return name, "", nil
	default:
		return name, "", &models.ErrDocumentExists{DocID: existing.EntryName, Name: existing.DocumentName}
	}
}

func createImportedContent(fileType string, pageCount int, sizeInBytes int64) ([]byte, error) {
	if pageCount < 1 {
		pageCount = 1
	}
	ids := make([]string, pageCount)
	pages := make([]map[string]any, pageCount)
	redir := make([]int, pageCount)
	for i := 0; i < pageCount; i++ {
		id := uuid.NewString()
		ids[i] = id
		redir[i] = i
		pages[i] = map[string]any{
			"id":       id,
			"idx":      map[string]any{"timestamp": "1:2", "value": fmt.Sprintf("%03x", 0xbaa+i)},
			"template": map[string]any{"timestamp": "1:1", "value": "Blank"},
			"redir":    map[string]any{"timestamp": "1:2", "value": i},
		}
	}
	content := map[string]any{
		"cPages": map[string]any{
			"lastOpened": map[string]any{"timestamp": "1:1", "value": ids[0]},
			"original":   map[string]any{"timestamp": "0:0", "value": pageCount - 1},
			"pages":      pages,
		},
		"coverPageNumber":  -1,
		"documentMetadata": map[string]any{},
		"extraMetadata": map[string]any{
			"LastPen":             "Finelinerv2",
			"LastTool":            "Finelinerv2",
			"ThicknessScale":      "",
			"LastFinelinerv2Size": "1",
		},
		"fileType":           fileType,
		"fontName":           "",
		"formatVersion":      2,
		"lastOpenedPage":     0,
		"lineHeight":         -1,
		"margins":            180,
		"orientation":        "portrait",
		"pageCount":          pageCount,
		"pageTags":           []any{},
		"pages":              ids,
		"redirectionPageMap": redir,
		"sizeInBytes":        strconv.FormatInt(sizeInBytes, 10),
		"tags":               []any{},
		"textAlignment":      "left",
		"textScale":          1,
		"zoomMode":           "custom",
		"transform": map[string]any{
			"m11": 1, "m12": 0, "m13": 0,
			"m21": 0, "m22": 1, "m23": 0,
			"m31": 0, "m32": 0, "m33": 1,
		},
	}
	return json.Marshal(content)
}

func pdfPageCount(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	reader, err := pdf.NewPdfReader(f)
	if err != nil {
		return 0, err
	}
	count, err := reader.GetNumPages()
	if err != nil {
		return 0, err
	}
	if count < 1 {
		return 0, errors.New("PDF has no pages")
	}
	return count, nil
}

func epubPageCount(path string) (int, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return 0, err
	}
	defer zr.Close()
	find := func(name string) *zip.File {
		for _, f := range zr.File {
			if strings.TrimPrefix(f.Name, "/") == name {
				return f
			}
		}
		return nil
	}
	containerFile := find("META-INF/container.xml")
	opfPath := ""
	if containerFile != nil {
		data, err := readZipEntry(containerFile, 1<<20)
		if err != nil {
			return 0, err
		}
		var container struct {
			Rootfiles []struct {
				FullPath string `xml:"full-path,attr"`
			} `xml:"rootfiles>rootfile"`
		}
		if err := xml.Unmarshal(data, &container); err == nil && len(container.Rootfiles) > 0 {
			opfPath = strings.TrimPrefix(container.Rootfiles[0].FullPath, "/")
		}
	}
	if opfPath == "" {
		for _, f := range zr.File {
			if strings.HasSuffix(strings.ToLower(f.Name), ".opf") {
				opfPath = strings.TrimPrefix(f.Name, "/")
				break
			}
		}
	}
	if opfPath == "" {
		return 0, errors.New("EPUB has no package document")
	}
	opfFile := find(opfPath)
	if opfFile == nil {
		return 0, errors.New("EPUB package document missing")
	}
	data, err := readZipEntry(opfFile, 4<<20)
	if err != nil {
		return 0, err
	}
	var pkg struct {
		Spine struct {
			Itemrefs []struct {
				Linear string `xml:"linear,attr"`
			} `xml:"itemref"`
		} `xml:"spine"`
	}
	if err := xml.Unmarshal(data, &pkg); err != nil {
		return 0, err
	}
	count := 0
	for _, ref := range pkg.Spine.Itemrefs {
		if strings.EqualFold(ref.Linear, "no") {
			continue
		}
		count++
	}
	if count < 1 {
		return 0, errors.New("EPUB has no readable pages")
	}
	return count, nil
}

func (fs *FileSystemStorage) CreateBlobDocument(uid, filename, parent string, stream io.Reader) (*storage.Document, error) {
	return fs.CreateBlobDocumentWithOptions(uid, filename, parent, stream, storage.UploadOptions{Conflict: "allow"})
}

// CreateBlobDocumentWithOptions imports a document after detecting its real
// type from its content. Uploads are streamed to temporary files on disk and
// only moved into the blob store by hash, so there is no in-memory buffer and
// no fixed 100 MB limit.
func (fs *FileSystemStorage) CreateBlobDocumentWithOptions(uid, filename, parent string, stream io.Reader, opts storage.UploadOptions) (*storage.Document, error) {
	parent = strings.TrimSpace(parent)
	if parent == "root" {
		parent = ""
	}
	blobPath := fs.getUserBlobPath(uid)
	if err := os.MkdirAll(blobPath, 0700); err != nil {
		return nil, err
	}
	src, err := spoolUpload(blobPath, stream, opts.MaxSize)
	if err != nil {
		return nil, err
	}
	defer src.cleanup()

	kind, err := detectImportKind(src.file, src.size)
	if err != nil {
		return nil, err
	}
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return nil, err
	}
	if kind == "rmdoc" {
		return fs.importRmDoc(uid, src, filename, parent, opts.Conflict, tree, blobPath)
	}
	name, replaceID, err := resolveConflict(tree, parent, baseDocumentName(filename), opts.Conflict)
	if err != nil {
		return nil, err
	}
	if kind == "jpg" || kind == "png" {
		pdfFile, err := imageToPDF(blobPath, src.path, kind)
		if err != nil {
			return nil, err
		}
		defer pdfFile.cleanup()
		return fs.importDocumentBlob(uid, name, parent, "pdf", pdfFile, 1, replaceID, blobPath)
	}
	if kind == "pdf" {
		pages, err := pdfPageCount(src.path)
		if err != nil {
			return nil, fmt.Errorf("cannot read PDF: %w", err)
		}
		return fs.importDocumentBlob(uid, name, parent, "pdf", src, pages, replaceID, blobPath)
	}
	if kind == "epub" {
		pages, err := epubPageCount(src.path)
		if err != nil {
			return nil, fmt.Errorf("cannot read EPUB: %w", err)
		}
		return fs.importDocumentBlob(uid, name, parent, "epub", src, pages, replaceID, blobPath)
	}
	return nil, storage.ErrUnsupportedType
}

func (fs *FileSystemStorage) importDocumentBlob(uid, name, parent, fileType string, payload *spooledFile, pageCount int, replaceID, blobPath string) (*storage.Document, error) {
	if payload.hash == "" {
		hash, size, err := hashFile(payload.path)
		if err != nil {
			return nil, err
		}
		payload.hash, payload.size = hash, size
	}
	docID := uuid.NewString()
	blobStorage := fs.BlobStorage(uid)

	metadata := models.MetadataFile{
		DocumentName:     name,
		CollectionType:   common.DocumentType,
		Parent:           parent,
		Version:          1,
		CreatedTime:      models.FromTime(time.Now()),
		LastModified:     models.FromTime(time.Now()),
		Synced:           true,
		MetadataModified: true,
	}
	metaReader, metaHash, metaSize, err := createMetadataFile(metadata)
	if err != nil {
		return nil, err
	}
	if err := blobStorage.Write(metaHash, metaReader); err != nil {
		return nil, err
	}
	hashDoc := models.NewHashDocWithMeta(docID, metadata)
	hashDoc.PayloadType = fileType
	if err := hashDoc.AddFile(models.NewHashEntry(metaHash, docID+storage.MetadataFileExt, metaSize)); err != nil {
		return nil, err
	}

	content, err := createImportedContent(fileType, pageCount, payload.size)
	if err != nil {
		return nil, err
	}
	contentHash, contentSize, err := models.Hash(bytes.NewReader(content))
	if err != nil {
		return nil, err
	}
	if err := blobStorage.Write(contentHash, bytes.NewReader(content)); err != nil {
		return nil, err
	}
	if err := hashDoc.AddFile(models.NewHashEntry(contentHash, docID+storage.ContentFileExt, contentSize)); err != nil {
		return nil, err
	}

	if err := storeSpooledBlob(payload, blobPath); err != nil {
		return nil, err
	}
	if err := hashDoc.AddFile(models.NewHashEntry(payload.hash, docID+"."+fileType, payload.size)); err != nil {
		return nil, err
	}
	indexReader, err := hashDoc.IndexReader()
	if err != nil {
		return nil, err
	}
	if err := blobStorage.Write(hashDoc.Hash, indexReader); err != nil {
		return nil, err
	}

	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return nil, err
	}
	err = updateTree(tree, blobStorage, func(t *models.HashTree) error {
		if replaceID != "" {
			if _, findErr := t.FindDoc(replaceID); findErr == nil {
				if err := t.Remove(replaceID); err != nil {
					return err
				}
			}
		}
		return t.Add(hashDoc)
	})
	if err != nil {
		return nil, err
	}
	return &storage.Document{
		ID:      docID,
		Type:    common.DocumentType,
		Parent:  parent,
		Name:    name,
		Version: 1,
	}, nil
}

func storeSpooledBlob(src *spooledFile, blobPath string) error {
	dest := filepath.Join(blobPath, common.Sanitize(src.hash))
	if _, err := os.Stat(dest); err == nil {
		src.cleanup()
		src.file = nil
		return nil
	}
	if src.file != nil {
		if err := src.file.Close(); err != nil {
			return err
		}
		src.file = nil
	}
	if err := os.Rename(src.path, dest); err == nil {
		src.path = ""
		return nil
	}
	// Cross-device or unexpected rename failure: stream a copy instead.
	in, err := os.Open(src.path)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	_ = os.Remove(src.path)
	src.path = ""
	return nil
}

func setJSONString(m map[string]json.RawMessage, key, value string) {
	encoded, _ := json.Marshal(value)
	m[key] = encoded
}

func setJSONBool(m map[string]json.RawMessage, key string, value bool) {
	m[key] = json.RawMessage(strconv.FormatBool(value))
}

func rewriteRmDocName(name, oldID, newID string) string {
	name = strings.TrimPrefix(strings.ReplaceAll(name, "\\", "/"), "/")
	if oldID == "" {
		return name
	}
	if name == oldID+storage.MetadataFileExt || name == oldID+storage.ContentFileExt {
		return newID + name[len(oldID):]
	}
	if strings.HasPrefix(name, oldID+"/") {
		return newID + name[len(oldID):]
	}
	if strings.HasPrefix(name, oldID+".") {
		return newID + name[len(oldID):]
	}
	return name
}

func (fs *FileSystemStorage) importRmDoc(uid string, src *spooledFile, filename, parent, conflict string, tree *models.HashTree, blobPath string) (*storage.Document, error) {
	zr, err := zip.NewReader(src.file, src.size)
	if err != nil {
		return nil, fmt.Errorf("cannot read rmdoc: %w", err)
	}
	var metadataZip *zip.File
	for _, f := range zr.File {
		name := strings.TrimPrefix(f.Name, "/")
		if !strings.Contains(name, "/") && strings.HasSuffix(name, storage.MetadataFileExt) {
			metadataZip = f
			break
		}
	}
	if metadataZip == nil {
		return nil, fmt.Errorf("cannot read rmdoc: no metadata")
	}
	origMetaName := strings.TrimPrefix(metadataZip.Name, "/")
	oldID := strings.TrimSuffix(origMetaName, storage.MetadataFileExt)
	metaBytes, err := readZipEntry(metadataZip, 8<<20)
	if err != nil {
		return nil, fmt.Errorf("cannot read rmdoc metadata: %w", err)
	}
	var meta models.MetadataFile
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		return nil, fmt.Errorf("cannot read rmdoc metadata: %w", err)
	}
	name := strings.TrimSpace(meta.DocumentName)
	if name == "" {
		name = baseDocumentName(filename)
	}
	name, replaceID, err := resolveConflict(tree, parent, name, conflict)
	if err != nil {
		return nil, err
	}

	// Keep every metadata field the tablet wrote; only adjust the fields that
	// describe where this imported copy lives.
	metaMap := map[string]json.RawMessage{}
	if err := json.Unmarshal(metaBytes, &metaMap); err != nil {
		return nil, fmt.Errorf("cannot read rmdoc metadata: %w", err)
	}
	setJSONString(metaMap, "visibleName", name)
	setJSONString(metaMap, "parent", parent)
	setJSONBool(metaMap, "synced", true)
	setJSONBool(metaMap, "metadatamodified", true)
	setJSONBool(metaMap, "deleted", false)
	metaBytes, err = json.Marshal(metaMap)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		return nil, err
	}
	meta.DocumentName = name
	meta.Parent = parent

	// Preserve the archive document id when it is free; generate a new one
	// when re-importing a copy so both documents stay distinct and valid.
	newID := oldID
	if newID == "" || newID == "." || strings.ContainsAny(newID, "/\\") {
		newID = uuid.NewString()
	} else if existingByID, findErr := tree.FindDoc(newID); findErr == nil && existingByID.EntryName != replaceID {
		newID = uuid.NewString()
	}
	blobStorage := fs.BlobStorage(uid)
	metaHash, metaSize, err := models.Hash(bytes.NewReader(metaBytes))
	if err != nil {
		return nil, err
	}
	if err := blobStorage.Write(metaHash, bytes.NewReader(metaBytes)); err != nil {
		return nil, err
	}
	hashDoc := models.NewHashDocWithMeta(newID, meta)
	if err := hashDoc.AddFile(models.NewHashEntry(metaHash, newID+storage.MetadataFileExt, metaSize)); err != nil {
		return nil, err
	}
	payloadType := ""
	for _, f := range zr.File {
		if f == metadataZip || f.FileInfo().IsDir() {
			continue
		}
		entryName := rewriteRmDocName(f.Name, oldID, newID)
		if entryName == "" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		entry, err := spoolZipEntry(blobPath, rc)
		rc.Close()
		if err != nil {
			return nil, err
		}
		if strings.HasSuffix(entryName, storage.ContentFileExt) && payloadType == "" {
			if data, readErr := os.ReadFile(entry.path); readErr == nil {
				var content models.ContentFile
				if json.Unmarshal(data, &content) == nil {
					payloadType = content.FileType
				}
			}
		}
		if err := storeSpooledBlob(entry, blobPath); err != nil {
			entry.cleanup()
			return nil, err
		}
		if err := hashDoc.AddFile(models.NewHashEntry(entry.hash, entryName, entry.size)); err != nil {
			return nil, err
		}
	}
	if payloadType != "" {
		hashDoc.PayloadType = payloadType
	}
	indexReader, err := hashDoc.IndexReader()
	if err != nil {
		return nil, err
	}
	if err := blobStorage.Write(hashDoc.Hash, indexReader); err != nil {
		return nil, err
	}
	err = updateTree(tree, blobStorage, func(t *models.HashTree) error {
		if replaceID != "" {
			if _, findErr := t.FindDoc(replaceID); findErr == nil {
				if err := t.Remove(replaceID); err != nil {
					return err
				}
			}
		}
		return t.Add(hashDoc)
	})
	if err != nil {
		return nil, err
	}
	log.Info("imported rmdoc ", newID, " as ", name, " in ", parent)
	return &storage.Document{
		ID:      newID,
		Type:    meta.CollectionType,
		Parent:  parent,
		Name:    name,
		Version: 1,
	}, nil
}

func spoolZipEntry(dir string, r io.Reader) (*spooledFile, error) {
	f, err := os.CreateTemp(dir, "import-zip-")
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), r)
	if err != nil {
		f.Close()
		_ = os.Remove(f.Name())
		return nil, err
	}
	return &spooledFile{
		file: f,
		path: f.Name(),
		size: n,
		hash: hex.EncodeToString(h.Sum(nil)),
	}, nil
}

// --- image to one-page PDF -------------------------------------------------

type countingWriter struct {
	w   io.Writer
	pos int64
}

func (c *countingWriter) writeString(s string) error {
	n, err := io.WriteString(c.w, s)
	c.pos += int64(n)
	return err
}

func (c *countingWriter) write(b []byte) error {
	n, err := c.w.Write(b)
	c.pos += int64(n)
	return err
}

func (c *countingWriter) copyFrom(r io.Reader) (int64, error) {
	n, err := io.Copy(c.w, r)
	c.pos += n
	return n, err
}

type pdfBuilder struct {
	out     *countingWriter
	offsets []int64
}

func (p *pdfBuilder) beginObject(n int) error {
	if len(p.offsets) < n {
		grow := n - len(p.offsets)
		p.offsets = append(p.offsets, make([]int64, grow)...)
	}
	p.offsets[n-1] = p.out.pos
	return p.out.writeString(fmt.Sprintf("%d 0 obj\n", n))
}

func (p *pdfBuilder) endObject() error {
	return p.out.writeString("\nendobj\n")
}

func imageToPDF(dir, srcPath, kind string) (*spooledFile, error) {
	imgFile, err := os.Open(srcPath)
	if err != nil {
		return nil, err
	}
	cfg, _, err := image.DecodeConfig(imgFile)
	imgFile.Close()
	if err != nil {
		return nil, fmt.Errorf("cannot read image: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return nil, storage.ErrFileTooLarge
	}
	out, err := os.CreateTemp(dir, "import-pdf-")
	if err != nil {
		return nil, err
	}
	cleanup := func() {
		_ = out.Close()
		_ = os.Remove(out.Name())
	}
	builder := &pdfBuilder{out: &countingWriter{w: out}}
	fail := func(err error) (*spooledFile, error) {
		cleanup()
		if err == nil {
			err = errors.New("image conversion failed")
		}
		return nil, err
	}

	w, h := float64(cfg.Width), float64(cfg.Height)
	maxW, maxH := 595.0, 842.0
	if w > h {
		maxW, maxH = 842.0, 595.0
	}
	scale := maxW / w
	if s := maxH / h; s < scale {
		scale = s
	}
	pageW, pageH := w*scale, h*scale

	if err := builder.out.writeString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n"); err != nil {
		return fail(err)
	}
	if err := builder.beginObject(1); err != nil {
		return fail(err)
	}
	if err := builder.out.writeString("<< /Type /Catalog /Pages 2 0 R >>"); err != nil {
		return fail(err)
	}
	if err := builder.endObject(); err != nil {
		return fail(err)
	}
	if err := builder.beginObject(2); err != nil {
		return fail(err)
	}
	if err := builder.out.writeString("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"); err != nil {
		return fail(err)
	}
	if err := builder.endObject(); err != nil {
		return fail(err)
	}
	if err := builder.beginObject(3); err != nil {
		return fail(err)
	}
	if err := builder.out.writeString(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /XObject << /Im0 4 0 R >> >> /Contents 5 0 R >>", pageW, pageH)); err != nil {
		return fail(err)
	}
	if err := builder.endObject(); err != nil {
		return fail(err)
	}

	drawContent := fmt.Sprintf("q %.2f 0 0 %.2f 0 0 cm /Im0 Do Q\n", pageW, pageH)

	if kind == "jpg" {
		f, err := os.Open(srcPath)
		if err != nil {
			return fail(err)
		}
		colorSpace := "DeviceRGB"
		switch cfg.ColorModel {
		case color.GrayModel:
			colorSpace = "DeviceGray"
		case color.CMYKModel:
			colorSpace = "DeviceCMYK"
		}
		if err := builder.beginObject(4); err != nil {
			f.Close()
			return fail(err)
		}
		if err := builder.out.writeString(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /%s /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n", cfg.Width, cfg.Height, colorSpace, int64(statSize(srcPath)))); err != nil {
			f.Close()
			return fail(err)
		}
		if _, err := builder.out.copyFrom(f); err != nil {
			f.Close()
			return fail(err)
		}
		f.Close()
		if err := builder.out.writeString("\nendstream"); err != nil {
			return fail(err)
		}
		if err := builder.endObject(); err != nil {
			return fail(err)
		}
		if err := builder.beginObject(5); err != nil {
			return fail(err)
		}
		if err := builder.out.writeString(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(drawContent), drawContent)); err != nil {
			return fail(err)
		}
		if err := builder.endObject(); err != nil {
			return fail(err)
		}
	} else {
		// PNG: decode to raw RGB + optional alpha and compress with Flate.
		f, err := os.Open(srcPath)
		if err != nil {
			return fail(err)
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			return fail(err)
		}
		rgbFile, err := os.CreateTemp(dir, "import-rgb-")
		if err != nil {
			return fail(err)
		}
		defer func() { _ = os.Remove(rgbFile.Name()) }()
		alphaFile, err := os.CreateTemp(dir, "import-alpha-")
		if err != nil {
			rgbFile.Close()
			return fail(err)
		}
		defer func() { _ = os.Remove(alphaFile.Name()) }()
		rgbFlate, _ := flate.NewWriter(rgbFile, flate.BestSpeed)
		alphaFlate, _ := flate.NewWriter(alphaFile, flate.BestSpeed)
		bounds := img.Bounds()
		rgbRow := make([]byte, bounds.Dx()*3)
		alphaRow := make([]byte, bounds.Dx())
		hasAlpha := false
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				r, g, b, a := img.At(x, y).RGBA()
				idx := (x - bounds.Min.X) * 3
				rgbRow[idx] = byte(r >> 8)
				rgbRow[idx+1] = byte(g >> 8)
				rgbRow[idx+2] = byte(b >> 8)
				alphaRow[x-bounds.Min.X] = byte(a >> 8)
				if a>>8 < 255 {
					hasAlpha = true
				}
			}
			if _, err := rgbFlate.Write(rgbRow); err != nil {
				rgbFlate.Close()
				alphaFlate.Close()
				rgbFile.Close()
				alphaFile.Close()
				return fail(err)
			}
			if _, err := alphaFlate.Write(alphaRow); err != nil {
				rgbFlate.Close()
				alphaFlate.Close()
				rgbFile.Close()
				alphaFile.Close()
				return fail(err)
			}
		}
		if err := rgbFlate.Close(); err != nil {
			alphaFlate.Close()
			rgbFile.Close()
			alphaFile.Close()
			return fail(err)
		}
		if err := alphaFlate.Close(); err != nil {
			rgbFile.Close()
			alphaFile.Close()
			return fail(err)
		}
		rgbSize := statSize(rgbFile.Name())
		alphaSize := statSize(alphaFile.Name())
		rgbFile.Close()
		alphaFile.Close()

		extra := ""
		contentObj := 5
		if hasAlpha {
			extra = " /SMask 5 0 R"
			contentObj = 6
		}
		if err := builder.beginObject(4); err != nil {
			return fail(err)
		}
		if err := builder.out.writeString(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode%s /Length %d >>\nstream\n", cfg.Width, cfg.Height, extra, rgbSize)); err != nil {
			return fail(err)
		}
		rf, err := os.Open(rgbFile.Name())
		if err != nil {
			return fail(err)
		}
		if _, err := builder.out.copyFrom(rf); err != nil {
			rf.Close()
			return fail(err)
		}
		rf.Close()
		if err := builder.out.writeString("\nendstream"); err != nil {
			return fail(err)
		}
		if err := builder.endObject(); err != nil {
			return fail(err)
		}
		if hasAlpha {
			if err := builder.beginObject(5); err != nil {
				return fail(err)
			}
			if err := builder.out.writeString(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n", cfg.Width, cfg.Height, alphaSize)); err != nil {
				return fail(err)
			}
			af, err := os.Open(alphaFile.Name())
			if err != nil {
				return fail(err)
			}
			if _, err := builder.out.copyFrom(af); err != nil {
				af.Close()
				return fail(err)
			}
			af.Close()
			if err := builder.out.writeString("\nendstream"); err != nil {
				return fail(err)
			}
			if err := builder.endObject(); err != nil {
				return fail(err)
			}
		}
		if err := builder.beginObject(contentObj); err != nil {
			return fail(err)
		}
		if err := builder.out.writeString(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(drawContent), drawContent)); err != nil {
			return fail(err)
		}
		if err := builder.endObject(); err != nil {
			return fail(err)
		}
	}

	xrefPos := builder.out.pos
	// Content stream object is 5 for JPEG, 5 or 6 for PNG.
	objCount := len(builder.offsets)
	var xref strings.Builder
	xref.WriteString(fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", objCount+1))
	for _, off := range builder.offsets {
		xref.WriteString(fmt.Sprintf("%010d 00000 n \n", off))
	}
	xref.WriteString(fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", objCount+1, xrefPos))
	if err := builder.out.writeString(xref.String()); err != nil {
		return fail(err)
	}
	if err := out.Sync(); err != nil {
		return fail(err)
	}
	hash, size, err := hashFile(out.Name())
	if err != nil {
		return fail(err)
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(out.Name())
		return nil, err
	}
	return &spooledFile{path: out.Name(), size: size, hash: hash}, nil
}

func statSize(path string) int64 {
	fi, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return fi.Size()
}
