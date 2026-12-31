package fs

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/rm6"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
)

var errNoPageTextChange = errors.New("no text change")

// SaveBlobPageText updates the typed text CRDT of a v6 page. The write is
// refused when the page blob hash no longer matches expectedHash. Unknown
// fields in .metadata and .content are preserved and the hash tree is
// rehashed/updated exactly like every other document mutation.
func (fs *FileSystemStorage) SaveBlobPageText(uid, docID, pageID, expectedHash string, paragraphs []rm6.EditParagraph) (string, error) {
	if pageID == "" {
		return "", errors.New("missing page id")
	}
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return "", err
	}
	blobStorage := fs.BlobStorage(uid)
	resultHash := ""
	entryName := docID + "/" + pageID + storage.RmFileExt
	err = updateTree(tree, blobStorage, func(t *models.HashTree) error {
		doc, err := t.FindDoc(docID)
		if err != nil {
			return err
		}
		if doc.Deleted || doc.MetadataFile.CollectionType == common.CollectionType {
			return errors.New("not a document")
		}
		var entry *models.HashEntry
		for _, f := range doc.Files {
			if f.EntryName == entryName {
				entry = f
				break
			}
		}
		curHash := ""
		if entry != nil && entry.Size > 0 {
			curHash = entry.Hash
		}
		if expectedHash != curHash {
			resultHash = curHash
			return fmt.Errorf("%w", storage.ErrPageConflict)
		}
		var oldData []byte
		if entry != nil && entry.Size > 0 {
			oldData, err = readBlobBytes(blobStorage, entry.Hash)
			if err != nil {
				return err
			}
		}
		if len(oldData) == 0 {
			oldData, err = blankRMPage()
			if err != nil {
				return err
			}
		} else {
			ver, err := rm6.ParseHeaderVersion(oldData)
			if err != nil {
				return err
			}
			if ver != 6 {
				return fmt.Errorf("%w", storage.ErrPageNotV6)
			}
		}
		pageDoc, err := rm6.Parse(oldData)
		if err != nil {
			return err
		}
		changed, err := pageDoc.ApplyTextEdit(paragraphs)
		if err != nil {
			return err
		}
		if !changed {
			resultHash = curHash
			return errNoPageTextChange
		}
		newData, err := pageDoc.Write()
		if err != nil {
			return err
		}
		newHash, newSize, err := writeNewBlob(blobStorage, newData)
		if err != nil {
			return err
		}
		oldSize := int64(0)
		if entry != nil {
			oldSize = entry.Size
			entry.Hash = newHash
			entry.Size = newSize
		} else {
			entry = models.NewHashEntry(newHash, entryName, newSize)
			doc.Files = append(doc.Files, entry)
		}

		// Keep .content's byte counter current without losing unknown fields.
		if cEntry := contentEntry(doc); cEntry != nil {
			data, err := readBlobBytes(blobStorage, cEntry.Hash)
			if err != nil {
				return err
			}
			obj, err := decodeJSONObject(data)
			if err != nil {
				return err
			}
			size := parseSizeInBytes(obj["sizeInBytes"]) + (newSize - oldSize)
			setJSONField(obj, "sizeInBytes", strconv.FormatInt(size, 10))
			updated, err := json.Marshal(obj)
			if err != nil {
				return err
			}
			hash, sz, err := writeNewBlob(blobStorage, updated)
			if err != nil {
				return err
			}
			cEntry.Hash = hash
			cEntry.Size = sz
		}

		// Bump modification time/version in .metadata, keeping unknown fields.
		if err := mutateMetadata(blobStorage, doc, func(map[string]json.RawMessage) {}); err != nil {
			return err
		}
		documentSize(doc)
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
		if err := t.Rehash(); err != nil {
			return err
		}
		resultHash = newHash
		return nil
	})
	if errors.Is(err, errNoPageTextChange) {
		return resultHash, nil
	}
	if err != nil {
		if errors.Is(err, storage.ErrPageConflict) || errors.Is(err, storage.ErrPageNotV6) {
			return resultHash, err
		}
		return "", err
	}
	return resultHash, nil
}
