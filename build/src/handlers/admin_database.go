package handlers

import (
	"eo4eu.eu/faas-operator/src/connections"
	"fmt"
	"net/http"
	"os"
)

type AdminDatabaseGetHandler struct {
	Conns *connections.Connections
}

func NewAdminDatabaseGetHandler(conns *connections.Connections) *AdminHandler {
	return &AdminHandler{
		Conns: conns,
		Inner: &AdminDatabaseGetHandler{Conns: conns},
	}
}

func (handler *AdminDatabaseGetHandler) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	logger := handler.Conns.Config.NewLoggerWithID("admin")
	logger.Info("Got request to backup database")
	http.ServeFile(writer, req, handler.Conns.Config.GetDBPath())
}

type AdminDatabaseClearHandler struct {
	Conns *connections.Connections
}

func NewAdminDatabaseClearHandler(conns *connections.Connections) *AdminHandler {
	return &AdminHandler{
		Conns: conns,
		Inner: &AdminDatabaseClearHandler{Conns: conns},
	}
}

func (handler *AdminDatabaseClearHandler) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	logger := handler.Conns.Config.NewLoggerWithID("admin")

	table := req.FormValue("table")
	if table != "logs" {
		logger.Warn("Got request to clear table \"%s\", ignoring...")
		http.Error(writer, fmt.Sprintf("Cannot clear table \"%s\"", table), http.StatusBadRequest)
		return
	}

	timestamp := req.FormValue("before")
	logger.Info("Will clear table logs before \"%s\"", timestamp)
	if err := handler.Conns.Conn.ClearLogsBefore(timestamp); err != nil {
		msg := fmt.Sprintf("Failed to clear logs before \"%s\": %s", timestamp, err.Error())
		logger.Fail(msg)
		http.Error(writer, msg, http.StatusInternalServerError)
	}
}

type AdminDatabaseNukeHandler struct {
	Conns *connections.Connections
}

func NewAdminDatabaseNukeHandler(conns *connections.Connections) *AdminHandler {
	return &AdminHandler{
		Conns: conns,
		Inner: &AdminDatabaseNukeHandler{Conns: conns},
	}
}

func (handler *AdminDatabaseNukeHandler) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	logger := handler.Conns.Config.NewLoggerWithID("admin")
	logger.Info("Will nuke database: Please make sure to redeploy!")

	dbPath := handler.Conns.Config.GetDBPath()
	if err := os.Remove(dbPath); err != nil {
		logger.Fail("Failed to delete \"%s\": %s", dbPath, err.Error())
		http.Error(writer, "Internal error", http.StatusInternalServerError)
		return
	} else {
		logger.Info("Successfully deleted \"%s\"", dbPath)
	}
}
