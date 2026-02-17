package handlers

import (
	"eo4eu.eu/faas-operator/src/connections"
	"errors"
	"net/http"
	"strconv"
)

type PingFuncHandler struct {
	Conns *connections.Connections
}

func NewPingFuncHandler(conns *connections.Connections) *PingFuncHandler {
	return &PingFuncHandler{Conns: conns}
}

func (handler *PingFuncHandler) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	defaultLogger := handler.Conns.Config.NewDefaultLogger()
	defaultLogger.Info("Got ping request")

	funcID := req.PathValue("funcID")
	if funcID == "" {
		defaultLogger.Fail("Request does not provide func ID")
		http.Error(writer, "Request does not provide func ID", http.StatusBadRequest)
		return
	}
	logger := handler.Conns.Config.NewLoggerWithID(funcID)

	currentStatus, err := handler.Conns.Conn.GetFuncStatus(funcID)
	if err != nil && (currentStatus == "running" ||
		currentStatus == "finished" ||
		currentStatus == "failed" ||
		currentStatus == "deleting") {
		// TODO: Fix ugly formatting
		logger.Info("Current status of function is \"%s\", will not change", currentStatus)
		// We send an HTTP 200 to avoid getting pinged again
		return
	}

	status := "ready"
	logger.Info("Updating status of function to \"%s\"", status)
	if err := handler.Conns.UpdateStatus(funcID, status, logger); err != nil {
		http.Error(writer, "Internal Error", http.StatusInternalServerError)
		return
	}
}

type PingBatchHandler struct {
	Conns *connections.Connections
}

func NewPingBatchHandler(conns *connections.Connections) *PingBatchHandler {
	return &PingBatchHandler{Conns: conns}
}

func (handler *PingBatchHandler) GetBatchID(batchIDString string) (int64, error) {
	if batchIDString == "" {
		return -1, errors.New("Batch ID is empty")
	}
	return strconv.ParseInt(batchIDString, 10, 64)
}

func (handler *PingBatchHandler) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	defaultLogger := handler.Conns.Config.NewDefaultLogger()
	defaultLogger.Info("Got ping request")

	funcID := req.PathValue("funcID")
	if funcID == "" {
		defaultLogger.Fail("Request does not provide func ID")
		http.Error(writer, "Request does not provide func ID", http.StatusBadRequest)
		return
	}
	logger := handler.Conns.Config.NewLoggerWithID(funcID)

	batchIDString := req.PathValue("batchID")
	batchID, err := handler.GetBatchID(batchIDString)
	if err != nil {
		logger.Fail("Invalid batch ID \"%s\": %s", batchIDString, err.Error())
		http.Error(writer, "Invalid batch ID", http.StatusBadRequest)
		return
	}

	status := "ready"
	logger.Info("Updating status of batch \"%d\" to \"%s\"", batchID, status)
	if err := handler.Conns.Conn.UpdateBatchStatus(batchID, status); err != nil {
		logger.Fail("Update failed: %s", err.Error())
		http.Error(writer, "Internal Error", http.StatusInternalServerError)
		return
	}
}
