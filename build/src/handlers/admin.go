package handlers

import (
	"bytes"
	"crypto/sha256"
	"eo4eu.eu/faas-operator/src/connections"
	"net/http"
)

const (
	ADMIN_TOKEN_HASH_LENGTH = sha256.Size
)

// Generic handler wrapping other handlers.
// Checks for admin authentication
type AdminHandler struct {
	Conns *connections.Connections
	Inner http.Handler
}

func (handler *AdminHandler) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	logger := handler.Conns.Config.NewLoggerWithID("admin")

	if len(handler.Conns.Config.AdminTokenHash) != ADMIN_TOKEN_HASH_LENGTH {
		logger.Warn(
			"Configured admin token hash is of length %d, expected %d. Ignoring all admin requests.",
			len(handler.Conns.Config.AdminTokenHash),
			ADMIN_TOKEN_HASH_LENGTH)
		http.Error(writer, "Unauthorized", http.StatusUnauthorized)
		return
	}

	token := req.Header.Get("FaaS-Admin-Authorization")
	if token == "" {
		logger.Warn("Got admin request without token, ignoring...")
		http.Error(writer, "Unauthorized", http.StatusUnauthorized)
		return
	}

	hash := sha256.Sum256([]byte(token))
	if !bytes.Equal(hash[:], handler.Conns.Config.AdminTokenHash) {
		logger.Warn("Got admin request with incorrect token, ignoring...")
		http.Error(writer, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Only after successful authorization do we invoke the inner handler
	// logger.Info("Got authorized admin request")
	handler.Inner.ServeHTTP(writer, req)
}
