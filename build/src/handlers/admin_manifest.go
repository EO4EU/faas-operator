package handlers

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"eo4eu.eu/faas-operator/src/connections"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
)

type AdminManifestsPostResponse struct {
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
}

type AdminManifestsPostHandler struct {
	Conns *connections.Connections
}

func NewAdminManifestsPostHandler(conns *connections.Connections) *AdminHandler {
	return &AdminHandler{
		Conns: conns,
		Inner: &AdminManifestsPostHandler{Conns: conns},
	}
}

func (handler *AdminManifestsPostHandler) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	logger := handler.Conns.Config.NewLoggerWithID("admin")
	logger.Info("Got request to register new manifests")

	inputBytes, err := io.ReadAll(req.Body)
	if err != nil {
		msg := fmt.Sprintf("Failed to read request body: %s", err.Error())
		logger.Crit(msg)
		http.Error(writer, msg, http.StatusBadRequest)
		return
	}
	// zip.NewReader requires a ReaderAt, which bytes.Reader implements
	reader := bytes.NewReader(inputBytes)
	zipReader, err := zip.NewReader(reader, int64(len(inputBytes)))
	if err != nil {
		msg := fmt.Sprintf("Failed to body as zip: %s", err.Error())
		logger.Crit(msg)
		http.Error(writer, msg, http.StatusInternalServerError)
		return
	}

	succeeded := 0
	for _, file := range zipReader.File {
		name := filepath.Base(file.Name)

		fileReader, err := file.Open()
		if err != nil {
			logger.Warn("Failed to open \"zip://%s\" for reading: %s", file.Name, err.Error())
			continue
		}
		defer fileReader.Close() // I don't know if this is correct

		if err := handler.Conns.Loader.SaveManifestFromReader(name, fileReader); err != nil {
			logger.Warn("Failed to save \"zip://%s\": %s", file.Name, err.Error())
			continue
		}
		succeeded += 1
	}

	if succeeded > 0 {
		logger.Info("Successfully saved %d manifests", succeeded)
	}
	response := AdminManifestsPostResponse{
		Succeeded: succeeded,
		Failed:    len(zipReader.File) - succeeded,
	}
	if responseBytes, err := json.Marshal(response); err == nil {
		writer.Write(responseBytes)
	} else {
		writer.Write([]byte(`{"succeded":-1,"failed":-1}`))
	}
}
