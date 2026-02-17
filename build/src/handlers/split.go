package handlers

// import (
// 	"io"
//     "encoding/json"
// 	"net/http"
//     "eo4eu.eu/faas-operator/src/connections"
// )
//
// type SplitHandler struct {
//     Conns *connections.Connections
// }
//
// func NewSplitHandler(
//     conns *connections.Connections,
// ) *SplitHandler {
// 	return &SplitHandler{Conns: conns}
// }
//
// type SplitRequest struct {
//     Records []byte `json:"records"`
// }
//
// func (handler *SplitHandler) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
//     defaultLogger := handler.Conns.Config.NewDefaultLogger()
//     defaultLogger.Info("Got log messages to write")
//
// 	inputBytes, err := io.ReadAll(req.Body)
// 	if err != nil {
// 		defaultLogger.Fail("Failed to read request body: %s", err.Error())
// 		http.Error(writer, "Failed to read request body", http.StatusBadRequest)
// 		return
// 	}
//
// 	var logRequest *LogRequest
// 	if err := json.Unmarshal(inputBytes, submitRequest); err != nil {
// 		defaultLogger.Fail("Failed to parse request body: %w", err)
// 		http.Error(writer, "Failed to parse request body", http.StatusBadRequest)
// 		return
// 	}
//
//     for recordBytes := range logRequest.Records {
//         if err := handler.Conns.WriteRawLogRecord(recordBytes); err != nil {
//             defaultLogger.Fail(
//                 "Failed to write log message \"%s\": %s",
//                 string(recordBytes),
//                 err.Error())
//         }
//     }
// }
