package integrations

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"github.com/ddvk/rmfakecloud/internal/messages"
	"github.com/ddvk/rmfakecloud/internal/model"
	"github.com/secsy/goftp"
	"github.com/sirupsen/logrus"
)

type FTPIntegration struct {
	client  *goftp.Client
	initErr error
}

func newFTP(i model.IntegrationConfig) *FTPIntegration {
	config := goftp.Config{
		Logger:          os.Stderr,
		ActiveTransfers: i.ActiveTransfers,
	}

	if i.Username != "" {
		config.User = i.Username
	}
	if i.Password != "" {
		config.Password = i.Password
	}

	if strings.HasPrefix(i.Address, "ftps://") {
		config.TLSMode = goftp.TLSImplicit
		i.Address = strings.TrimPrefix(i.Address, "ftps://")
	} else if strings.HasPrefix(i.Address, "ftpes://") {
		config.TLSMode = goftp.TLSExplicit
		i.Address = strings.TrimPrefix(i.Address, "ftpes://")
	}

	client, err := goftp.DialConfig(config, strings.TrimPrefix(i.Address, "ftp://"))
	if err != nil {
		logrus.Errorf("An error occurred creating FTP client: %v\n", err)
		return &FTPIntegration{initErr: err}
	}

	return &FTPIntegration{
		client: client,
	}
}

func (g *FTPIntegration) ready() error {
	if g == nil || g.client == nil {
		if g != nil && g.initErr != nil {
			return g.initErr
		}
		return fmt.Errorf("cannot connect to FTP server")
	}
	return nil
}

func (g *FTPIntegration) GetMetadata(fileID string) (*messages.IntegrationMetadata, error) {
	decoded, err := decodeName(fileID)
	if err != nil {
		return nil, err
	}

	ext := path.Ext(decoded)
	contentType := contentTypeFromExt(ext)

	return &messages.IntegrationMetadata{
		ID:               fileID,
		Name:             path.Base(decoded),
		Thumbnail:        []byte{},
		SourceFileType:   contentType,
		ProvidedFileType: contentType,
		FileType:         strings.TrimPrefix(ext, "."),
	}, nil
}

func (g *FTPIntegration) List(folder string, depth int) (*messages.IntegrationFolder, error) {
	if err := g.ready(); err != nil {
		return nil, err
	}
	response := messages.NewIntegrationFolder(folder, "")

	if folder == rootFolder {
		folder = "/"
		response.Name = "FTP root"
	} else {
		decoded, err := decodeName(folder)
		if err != nil {
			return nil, err
		}
		folder = decoded
		response.Name = path.Base(folder)
	}
	logrus.Info("[ftp] query for: ", folder, " depth: ", depth)

	err := visitDir("", folder, depth, response, g.client.ReadDir)
	if err != nil {
		return nil, err
	}

	return response, nil
}

func (g *FTPIntegration) Download(fileID string) (io.ReadCloser, int64, error) {
	if err := g.ready(); err != nil {
		return nil, 0, err
	}
	decoded, err := decodeName(fileID)
	if err != nil {
		return nil, 0, err
	}

	st, err := g.client.Stat(decoded)
	if err != nil {
		return nil, 0, err
	}

	var buf bytes.Buffer

	err = g.client.Retrieve(decoded, &buf)
	if err != nil {
		return nil, st.Size(), err
	}

	return io.NopCloser(&buf), st.Size(), err
}

func (g *FTPIntegration) Upload(folderID, name, fileType string, reader io.ReadCloser) (id string, err error) {
	if err := g.ready(); err != nil {
		return "", err
	}
	folder := "/"
	if folderID != rootFolder {
		folder, err = decodeName(folderID)
		if err != nil {
			return
		}
	}
	fullpath := path.Join(folder, name+"."+fileType)
	logrus.Trace(logger, "Uploading: ", fullpath)

	err = g.client.Store(fullpath, reader)

	if err != nil {
		return
	}
	id = encodeName(fullpath)
	return
}
