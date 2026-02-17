package main

import (
	"eo4eu.eu/faas-operator/src/connections"
	"eo4eu.eu/faas-operator/src/handlers"
	"net/http"
	"os"
)

func main() {
	conns, err := connections.EstablishConnections()
	if err != nil {
		os.Exit(1)
	}
	defer conns.Close()

	mux := http.NewServeMux()
	mux.Handle("POST /end/{id}", handlers.NewEndHandler(conns))
	mux.Handle("POST /log", handlers.NewLogHandler(conns))
	mux.Handle("POST /ping/{funcID}", handlers.NewPingFuncHandler(conns))
	mux.Handle("POST /ping/{funcID}/{batchID}", handlers.NewPingBatchHandler(conns))
	mux.Handle("GET /poll", handlers.NewPollHandler(conns))
	mux.Handle("POST /submit/python3.11",
		handlers.NewSubmitHandler(conns, "python3.11", "python3.11"))
	mux.Handle("POST /submit/python3.12",
		handlers.NewSubmitHandler(conns, "python3.12", "python3.12"))
	mux.Handle("POST /submit/python3.11-jupyter",
		handlers.NewSubmitHandler(conns, "python3.11-jupyter", "python3.11"))
	mux.Handle("POST /submit/python3.12-jupyter",
		handlers.NewSubmitHandler(conns, "python3.12-jupyter", "python3.12"))
	mux.Handle("GET /admin/database", handlers.NewAdminDatabaseGetHandler(conns))
	mux.Handle("POST /admin/database/clear", handlers.NewAdminDatabaseClearHandler(conns))
	mux.Handle("POST /admin/database/nuke", handlers.NewAdminDatabaseNukeHandler(conns))
	mux.Handle("POST /admin/manifests", handlers.NewAdminManifestsPostHandler(conns))
	mux.Handle("POST /admin/update", handlers.NewAdminUpdateHandler(conns))
	mux.Handle("GET /admin/logs", handlers.NewAdminLogsHandler(conns))
	mux.Handle("DELETE /admin/funcs/{funcID}", handlers.NewAdminFuncDeleteHandler(conns))

	name := conns.Config.Static.Name
	version := conns.Config.Static.Version
	port := conns.Config.Static.Port
	logger := conns.Config.NewDefaultLogger()
	logger.Info("%s v%s: Listening to %s...", name, version, port)
	logger.Crit("Server crashed: %w", http.ListenAndServe(port, mux))
	os.Exit(1)
}
