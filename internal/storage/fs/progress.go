package fs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
)

// UpdateBlobDocumentProgress records the last opened page in the document's
// .metadata blob, preserving every field we do not know about. The hash tree
// is updated through the same generation-checked root write used by sync, and
// the write is retried from a freshly mirrored tree so a concurrent tablet
// sync is never overwritten.
func (fs *FileSystemStorage) UpdateBlobDocumentProgress(uid, docID string, page int) error {
	if page < 0 {
		page = 0
	}
	const attempts = 6
	var lastErr error
	for i := 0; i < attempts; i++ {
		// Re-read the tree from the root on every attempt. On a generation
		// conflict this picks up the tablet's or another client's changes.
		tree, err := fs.GetCachedTree(uid)
		if err != nil {
			return fmt.Errorf("load tree: %w", err)
		}
		blobStorage := fs.BlobStorage(uid)
		doc, err := tree.FindDoc(docID)
		if err != nil {
			return fmt.Errorf("find doc: %w", err)
		}
		if doc.Deleted || doc.MetadataFile.CollectionType == common.CollectionType {
			return errors.New("not a document")
		}
		var metaEntry *models.HashEntry
		for _, f := range doc.Files {
			if f.IsMetadata() {
				metaEntry = f
				break
			}
		}
		if metaEntry == nil {
			return errors.New("metadata not found")
		}
		raw, err := fs.readBlobBytes(uid, metaEntry.Hash)
		if err != nil {
			return fmt.Errorf("read metadata: %w", err)
		}
		now := time.Now().UTC()
		patched, err := patchProgressMetadata(raw, page, now)
		if err != nil {
			return err
		}
		hash, size, err := models.Hash(bytes.NewReader(patched))
		if err != nil {
			return err
		}
		if err := blobStorage.Write(hash, bytes.NewReader(patched)); err != nil {
			return err
		}
		metaEntry.Hash = hash
		metaEntry.Size = size
		doc.MetadataFile.LastOpened = strconv.FormatInt(now.UnixMilli(), 10)
		doc.MetadataFile.LastOpenedPage = page
		doc.MetadataFile.Version++
		if err := doc.Rehash(); err != nil {
			return err
		}
		indexReader, err := doc.IndexReader()
		if err != nil {
			return err
		}
		if err := blobStorage.Write(doc.Hash, indexReader); err != nil {
			return err
		}
		if err := tree.Rehash(); err != nil {
			return err
		}
		rootReader, err := tree.RootIndex()
		if err != nil {
			return err
		}
		if err := blobStorage.Write(tree.Hash, rootReader); err != nil {
			return fmt.Errorf("write root index: %w", err)
		}
		gen, err := blobStorage.WriteRootIndex(tree.Generation, tree.Hash)
		if errors.Is(err, ErrorWrongGeneration) {
			lastErr = err
			continue
		}
		if err != nil {
			return fmt.Errorf("write root: %w", err)
		}
		tree.Generation = gen
		if err := fs.SaveCachedTree(uid, tree); err != nil {
			return err
		}
		return nil
	}
	if lastErr != nil {
		return lastErr
	}
	return errors.New("could not update document progress")
}

func (fs *FileSystemStorage) readBlobBytes(uid, hash string) ([]byte, error) {
	reader, _, _, _, err := fs.LoadBlob(uid, hash)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

// patchProgressMetadata edits only the fields the tablet writes when a page is
// opened. All other JSON values are kept verbatim, including unknown ones.
func patchProgressMetadata(raw []byte, page int, now time.Time) ([]byte, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, err
	}
	nowStr, err := json.Marshal(strconv.FormatInt(now.UnixMilli(), 10))
	if err != nil {
		return nil, err
	}
	obj["lastOpened"] = nowStr
	obj["lastOpenedPage"] = json.RawMessage(strconv.Itoa(page))

	version := 0
	if v, ok := obj["version"]; ok {
		version = progressJSONInt(v)
	}
	obj["version"] = json.RawMessage(strconv.Itoa(version + 1))
	return json.Marshal(obj)
}

func progressJSONInt(raw json.RawMessage) int {
	s := strings.TrimSpace(string(raw))
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var str string
		if json.Unmarshal(raw, &str) == nil {
			s = strings.TrimSpace(str)
		}
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int(f)
	}
	return 0
}
