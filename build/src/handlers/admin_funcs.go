package handlers

import (
	"eo4eu.eu/faas-operator/src/connections"
	"fmt"
	"net/http"
)

type AdminFuncDeleteHandler struct {
	Conns *connections.Connections
}

func NewAdminFuncDeleteHandler(conns *connections.Connections) *AdminHandler {
	return &AdminHandler{
		Conns: conns,
		Inner: &AdminFuncDeleteHandler{Conns: conns},
	}
}

func (handler *AdminFuncDeleteHandler) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	logger := handler.Conns.Config.NewLoggerWithID("admin")

	funcID := req.PathValue("funcID")
	if funcID == "" {
		msg := fmt.Sprintf("Function delete request must provide a function ID")
		logger.Fail(msg)
		http.Error(writer, msg, http.StatusBadRequest)
		return
	}

	logger.Info("Manually deleting function \"%s\"...", funcID)
	handler.Conns.Cleanup(funcID)
}
