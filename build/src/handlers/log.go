package handlers

import (
	"io"
	// "encoding/json"
	"bytes"
	"eo4eu.eu/faas-operator/src/connections"
	"net/http"
)

type LogHandler struct {
	Conns *connections.Connections
}

func NewLogHandler(conns *connections.Connections) *LogHandler {
	return &LogHandler{Conns: conns}
}

func (handler *LogHandler) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	defaultLogger := handler.Conns.Config.NewDefaultLogger()
	// defaultLogger.Info("Got log messages to write")

	inputBytes, err := io.ReadAll(req.Body)
	if err != nil {
		defaultLogger.Fail("Failed to read request body: %s", err.Error())
		http.Error(writer, "Failed to read request body", http.StatusBadRequest)
		return
	}

	for _, recordBytes := range bytes.Split(inputBytes, []byte("\n")) {
		if len(recordBytes) < 2 {
			continue
		}

		if err := handler.Conns.WriteRawLogRecord(recordBytes); err != nil {
			defaultLogger.Fail(
				"Failed to write log message \"%s\": %s",
				string(recordBytes),
				err.Error())
		}
	}
}
