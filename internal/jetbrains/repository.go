package jetbrains

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed dist/*.zip
var dist embed.FS

const (
	PluginID = "dev.vlanse.glmr.bridge"

	pluginsXMLName = "plugins.xml"
)

var pluginsXMLTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<plugins>
  <plugin id="%s" url="%s" version="%s"/>
</plugins>
`

type Repository struct {
	baseURL string
	zipName string
	version string
	zip     []byte
}

func NewRepository(baseURL string) (*Repository, error) {
	names, err := fs.Glob(dist, "dist/*.zip")
	if err != nil {
		return nil, err
	}
	if len(names) != 1 {
		return nil, fmt.Errorf("one plugin zip is expected in dist, found %d", len(names))
	}

	zip, err := dist.ReadFile(names[0])
	if err != nil {
		return nil, err
	}

	zipName := path.Base(names[0])
	dash := strings.LastIndex(zipName, "-")
	if dash < 0 {
		return nil, fmt.Errorf("plugin zip %q carries no version in its name", zipName)
	}

	return &Repository{
		baseURL: baseURL,
		zipName: zipName,
		version: strings.TrimSuffix(zipName[dash+1:], ".zip"),
		zip:     zip,
	}, nil
}

func (r *Repository) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	switch path.Base(req.URL.Path) {
	case pluginsXMLName:
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		_, _ = fmt.Fprintf(w, pluginsXMLTemplate, PluginID, r.baseURL+"/"+r.zipName, r.version)
	case r.zipName:
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(r.zip)
	default:
		http.NotFound(w, req)
	}
}
