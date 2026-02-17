package handlers

import (
	"encoding/json"
	"eo4eu.eu/faas-operator/src/connections"
	"fmt"
	"net/http"
)

type AdminLogsHandler struct {
	Conns *connections.Connections
}

func NewAdminLogsHandler(conns *connections.Connections) *AdminHandler {
	return &AdminHandler{
		Conns: conns,
		Inner: &AdminLogsHandler{Conns: conns},
	}
}

func (handler *AdminLogsHandler) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	logger := handler.Conns.Config.NewLoggerWithID("admin")
	// logger.Info("Got request to serve logs")

	timestamp := req.FormValue("since")
	records, err := handler.Conns.Conn.GetLogsSince(timestamp)
	if err != nil {
		msg := fmt.Sprintf(
			"Failed to get logs from database: %s", err.Error())
		logger.Fail(msg)
		http.Error(writer, msg, http.StatusInternalServerError)
		return
	}

	responseBytes, err := json.Marshal(records)
	if err != nil {
		msg := fmt.Sprintf(
			"Failed to serialize log records: %s", err.Error())
		logger.Fail(msg)
		http.Error(writer, msg, http.StatusInternalServerError)
		return
	}

	writer.Write(responseBytes)
}
