package handlers

import (
	"eo4eu.eu/faas-operator/src/connections"
	"io"
	"net/http"
	"strconv"
)

type EndHandler struct {
	Conns *connections.Connections
}

func NewEndHandler(conns *connections.Connections) *EndHandler {
	return &EndHandler{Conns: conns}
}

func (handler *EndHandler) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	logger := handler.Conns.Config.NewDefaultLogger()
	logger.Info("Got batch end request")

	idString := req.PathValue("id")
	if idString == "" {
		logger.Fail("Request does not provide a batch ID")
		http.Error(writer, "Request does not provide a batch ID", http.StatusBadRequest)
		return
	}

	id, err := strconv.ParseInt(idString, 10, 64)
	if err != nil {
		logger.Fail("Failed to convert batch ID \"%s\" to int64: %s", idString, err.Error())
		http.Error(writer, "Request does not provide a valid batch ID", http.StatusBadRequest)
		return
	}

	responseBytes, err := io.ReadAll(req.Body)
	if err != nil {
		logger.Fail("Failed to read request body: %s", err.Error())
		http.Error(writer, "Failed to read request body", http.StatusBadRequest)
		return
	}

	if err := handler.Conns.RegisterBatchEnd(id, responseBytes); err != nil {
		logger.Fail("Failed to register batch end: %s", err.Error())
		http.Error(writer, "Internal Error", http.StatusInternalServerError)
		return
	}
}
