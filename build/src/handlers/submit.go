package handlers

import (
	"encoding/json"
	"eo4eu.eu/faas-operator/src/config"
	"eo4eu.eu/faas-operator/src/connections"
	"eo4eu.eu/faas-operator/src/utils"
	"fmt"
	"io"
	"net/http"
)

type SubmitHandler struct {
	Conns   *connections.Connections
	RunKind string
	PkgKind string
}

func NewSubmitHandler(
	conns *connections.Connections,
	runKind string,
	pkgKind string,
) *SubmitHandler {
	return &SubmitHandler{
		Conns:   conns,
		RunKind: runKind,
		PkgKind: pkgKind,
	}
}

func (handler *SubmitHandler) FillSubmitRequest(
	request *config.SubmitRequest,
	logger *utils.Logger,
) (*config.FullSubmitRequest, error) {
	result := config.NewFullSubmitRequest(request, handler.RunKind, handler.PkgKind)

	fileConfig := request.Files
	if fileConfig.PathSpecs == nil {
		result.Files.PathSpecs = make([]config.PathSpec, 0)
		result.Files.Weights = make([]float64, 0)
		result.Files.Groups = make([][]string, 0)
		result.Files.MergeGroups = true
		return result, nil
	}

	if (fileConfig.Weights == nil) || (len(fileConfig.Weights) <= 0) {
		logger.Info("No weights provided, will assume a weight of 1 for all files")
		fileConfig.Weights = make([]float64, len(fileConfig.PathSpecs))
		for idx, _ := range fileConfig.PathSpecs {
			fileConfig.Weights[idx] = 1
		}
	}

	if (fileConfig.Groups == nil) || (len(fileConfig.Groups) <= 0) {
		groups := make([][]string, len(fileConfig.PathSpecs))
		for idx, pathSpec := range fileConfig.PathSpecs {
			groups[idx] = []string{pathSpec.Path}
		}
		fileConfig.Groups = groups
		// We set MergeGroups to true whenever the user hasn't specified
		// they want distinct groups
		fileConfig.MergeGroups = true
	}

	numGroups := len(fileConfig.Groups)
	numWeights := len(fileConfig.Weights)
	if numGroups < numWeights {
		logger.Info("More weights than groups provided, will truncate weights")
		fileConfig.Weights = fileConfig.Weights[:numGroups]
	} else if numGroups > numWeights {
		logger.Info("More groups than weights provided, will extend weights")
		for idx := numWeights; idx < numGroups; idx += 1 {
			fileConfig.Weights = append(fileConfig.Weights, 1)
		}
	}

	result.Files = fileConfig
	return result, nil
}

func (handler *SubmitHandler) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	defaultLogger := handler.Conns.Config.NewDefaultLogger()
	defaultLogger.Info("Got submit request")

	inputBytes, err := io.ReadAll(req.Body)
	if err != nil {
		defaultLogger.Crit("Failed to read request body: %s", err.Error())
		http.Error(writer, "Failed to read request body", http.StatusBadRequest)
		return
	}

	var submitRequest config.SubmitRequest
	if err := json.Unmarshal(inputBytes, &submitRequest); err != nil {
		defaultLogger.Crit("Failed to parse request body: %s", err.Error())
		http.Error(writer, "Failed to parse request body", http.StatusBadRequest)
		return
	}

	// Now we know which function this is about, so our logs become more specific
	logger := handler.Conns.Config.NewFuncLogger(&submitRequest.ID)
	fullSubmitRequest, err := handler.FillSubmitRequest(&submitRequest, logger)
	if err != nil {
		logger.Crit("Failed to validate request: %s", err.Error())
		http.Error(writer, "Failed to validate request", http.StatusBadRequest)
		return
	}

	funcID := fullSubmitRequest.ID.ToString()
	if handler.Conns.Conn.FuncExists(funcID) {
		logger.Fail("Function already exists, ignoring submit request")
		http.Error(
			writer,
			fmt.Sprintf("Conflict: Function \"%s\" already exists", funcID),
			http.StatusConflict)
		return
	}

	if handler.Conns.Config.IsUpdating() {
		logger.Info("Currently updating, will not accept any new submit requests")
		http.Error(writer, "Server Updating", http.StatusServiceUnavailable)
		return
	}

	logger.Info("Submitting function for creation")
	go handler.Conns.Submit(fullSubmitRequest)
}
