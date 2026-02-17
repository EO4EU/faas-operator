package local

import (
	"bytes"
	"eo4eu.eu/faas-operator/src/config"
	"io"
	"os"
	"path/filepath"
	"text/template"
)

type Loader struct {
	Config *config.Config
}

func NewLoader(cfg *config.Config) *Loader {
	result := Loader{Config: cfg}
	manifestDir := result.Config.GetManifestDir()
	if err := os.MkdirAll(manifestDir, 0777); err != nil {
		logger := result.Config.NewDefaultLogger()
		logger.Warn(
			"Failed to create manifests directory \"%s\": %s",
			manifestDir, err.Error())
	}
	return &result
}

func (loader *Loader) LoadManifest(path string) ([]byte, error) {
	return os.ReadFile(filepath.Join(loader.Config.GetManifestDir(), path))
}

func (loader *Loader) SaveManifestFromReader(path string, reader io.Reader) error {
	fullPath := filepath.Join(loader.Config.GetManifestDir(), path)

	file, err := os.Create(fullPath)
	if err != nil {
		return err
	}
	defer file.Close()

	if _, err := io.Copy(file, reader); err != nil {
		os.Remove(fullPath) // We ignore this error
		return err
	}
	return nil
}

func (loader *Loader) SaveManifest(path string, manifest []byte) error {
	return loader.SaveManifestFromReader(path, bytes.NewBuffer(manifest))
}

func (loader *Loader) ParseTemplate(name, templateString string) (*template.Template, error) {
	// NOTE: Delims must be called BEFORE Parse! This bit me
	return template.New(name).
		Delims(loader.Config.TemplateLeftDelim, loader.Config.TemplateRightDelim).
		Parse(templateString)
}

func (loader *Loader) LoadTemplate(path string) (*template.Template, error) {
	manifestBytes, err := loader.LoadManifest(path)
	if err != nil {
		return nil, err
	}

	result, err := loader.ParseTemplate(filepath.Base(path), string(manifestBytes))
	if err != nil {
		return nil, err
	}

	return result, nil
}

func (loader *Loader) ExecTemplate(tmpl *template.Template, options any) ([]byte, error) {
	resultBuffer := bytes.Buffer{}
	if err := tmpl.Execute(&resultBuffer, options); err != nil {
		return []byte{}, err
	}

	if loader.Config.Debug {
		logger := loader.Config.NewDefaultLogger()
		logger.Info(string(resultBuffer.Bytes()))
	}

	return resultBuffer.Bytes(), nil
}

func (loader *Loader) LoadAndExecTemplate(path string, options any) ([]byte, error) {
	tmpl, err := loader.LoadTemplate(path)
	if err != nil {
		return []byte{}, err
	}
	return loader.ExecTemplate(tmpl, options)
}

func (loader *Loader) ParseAndExecTemplate(tmplString string, options any) ([]byte, error) {
	tmpl, err := loader.ParseTemplate(tmplString, tmplString)
	if err != nil {
		return []byte{}, err
	}
	return loader.ExecTemplate(tmpl, options)
}
