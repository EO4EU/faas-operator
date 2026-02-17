package handlers

import (
	"eo4eu.eu/faas-operator/src/config"
	"eo4eu.eu/faas-operator/src/connections"
	"eo4eu.eu/faas-operator/src/utils"
	"fmt"
	"net/http"
	"time"
)

type AdminUpdateHandler struct {
	Conns *connections.Connections
}

func NewAdminUpdateHandler(conns *connections.Connections) *AdminHandler {
	return &AdminHandler{
		Conns: conns,
		Inner: &AdminUpdateHandler{Conns: conns},
	}
}

func (handler *AdminUpdateHandler) ResetUpdateStatus(logger *utils.Logger) {
	logger.Info("Will stop ignoring new requests.")
	handler.Conns.Config.SetUpdating(false)
}

func (handler *AdminUpdateHandler) UpdateConfig(newConfig *config.Config, logger *utils.Logger) {
	defer handler.ResetUpdateStatus(logger)

	for idx := 0; idx < handler.Conns.Config.UpdateRetries; idx += 1 {
		count, err := handler.Conns.Conn.CountRunningFuncs()
		if err != nil {
			logger.Warn("Failed to count running functions: %s", err.Error())
		} else if count <= 0 {
			handler.Conns.Config = newConfig
			return
		}

		duration := time.Duration(handler.Conns.Config.UpdateTimeout)
		time.Sleep(duration * time.Second)
	}
}

func (handler *AdminUpdateHandler) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	logger := handler.Conns.Config.NewLoggerWithID("admin")
	if handler.Conns.Config.IsUpdating() {
		logger.Info("Got request to update configuration, already being handled")
		writer.WriteHeader(http.StatusProcessing)
		return
	}

	logger.Info("Got request to update configuration")
	getter, err := handler.Conns.KubeClient.AsConfigGetter(handler.Conns.Config)
	if err != nil {
		logger.Fail("Failed to initialize kube config getter: %s", err.Error())
		http.Error(writer, fmt.Sprintf("Internal error: %s", err.Error()), http.StatusInternalServerError)
		return
	}
	reader := config.NewConfigReader(getter)

	// NOTE: It's better to use a new default config instead of the old one, because
	// otherwise we might have fields with hard to explain values
	// e.g. existing neither in the new config nor a default value, simply left over
	// from a previous state of the config we no longer see
	newConfig := config.GetInitialConfig()
	if err := newConfig.Update(reader); err != nil {
		logger.Fail("Failed to update configuration: %s", err.Error())
		http.Error(
			writer,
			fmt.Sprintf("Conflict: Failed to update configuration: %s", err.Error()),
			http.StatusConflict)
		return
	} else {
		logger.Info("Updated configuration is valid, will wait for running functions to finish")
		handler.Conns.Config.SetUpdating(true)
		go handler.UpdateConfig(newConfig, logger)
	}
}
