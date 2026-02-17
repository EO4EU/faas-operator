package handlers

import (
	"encoding/json"
	"eo4eu.eu/faas-operator/src/config"
	"eo4eu.eu/faas-operator/src/connections"
	"eo4eu.eu/faas-operator/src/utils"
	"io"
	"net/http"
)

type PollHandler struct {
	Conns *connections.Connections
}

func NewPollHandler(conns *connections.Connections) *PollHandler {
	return &PollHandler{
		Conns: conns,
	}
}

type PollRequest struct {
	config.FuncID `json:,inline`
	AddResponses  bool `json:"add_responses"`
}

type PollResponse struct {
	Status    string           `json:"status"`
	Message   string           `json:"message,omitempty"`
	Responses []map[string]any `json:"responses,omitempty"`
}

func (handler *PollHandler) GetResponse(request *PollRequest, logger *utils.Logger) (*PollResponse, error) {
	var result PollResponse

	funcID := request.ToString()
	status, err := handler.Conns.Conn.GetFuncStatus(funcID)
	if err != nil {
		logger.Warn("Failed to get function status: %s", err.Error())
		status = "none"
		result.Message = "Function does not exist"
	}
	logger.Info("Function status is \"%s\"", status)
	result.Status = status

	if request.AddResponses {
		logger.Info("Reading responses...")
		responses, err := handler.Conns.Conn.GetResponses(funcID)
		if err != nil {
			logger.Warn("Failed to get responses: %s", err.Error())
		} else {
			result.Responses = responses
		}
	}

	if status == "finished" || status == "failed" {
		// NOTE: We do not attempt to delete the namespace here,
		// we assume it has already been deleted. We simply clean
		// up the database entries.
		handler.Conns.DeleteFuncEntry(funcID)
	}

	if message, err := handler.Conns.Conn.GetFuncMessage(funcID); err == nil {
		result.Message = message
	}

	return &result, nil
}

func (handler *PollHandler) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	logger := handler.Conns.Config.NewDefaultLogger()
	logger.Debug("Got poll request")

	inputBytes, err := io.ReadAll(req.Body)
	if err != nil {
		logger.Fail("Failed to read request body: %s", err.Error())
		http.Error(writer, "Failed to read request body", http.StatusBadRequest)
		return
	}

	var pollRequest PollRequest
	if err := json.Unmarshal(inputBytes, &pollRequest); err != nil {
		logger.Fail("Failed to parse request body: %s", err.Error())
		http.Error(writer, "Failed to parse request body", http.StatusBadRequest)
		return
	}

	// We now set the logger ID to that of the function
	logger.ID = pollRequest.ToString()

	response, err := handler.GetResponse(&pollRequest, logger)
	if err != nil {
		logger.Fail(
			"Failed to get response for function: %s", err.Error())
		http.Error(writer, "Internal Error", http.StatusInternalServerError)
		return
	}

	responseBytes, err := json.Marshal(response)
	if err != nil {
		logger.Fail("Failed to serialize response: %s", err.Error())
		http.Error(writer, "Internal Error", http.StatusInternalServerError)
		return
	}

	writer.Write(responseBytes)
}
