package local

import (
	"database/sql"
	"encoding/json"
	"eo4eu.eu/faas-operator/src/config"
	"eo4eu.eu/faas-operator/src/utils"
	"errors"
	"fmt"
)

func (conn *DBConnection) InitLogs() error {
	createStatement := `
    CREATE TABLE IF NOT EXISTS logs (
      id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
      func_id TEXT,
      source TEXT,
      level INTEGER,
      time TEXT,
      message TEXT
    );`
	_, err := conn.DB.Exec(createStatement)
	if err != nil {
		return errors.New(fmt.Sprintf(
			"Failed to create table: %s", err.Error()))
	}

	writeLog, err := conn.Prepare(
		"INSERT INTO logs(func_id,source,level,time,message) VALUES(?,?,?,?,?)")
	if err != nil {
		return err
	}
	getLogs, err := conn.Prepare(
		"SELECT func_id,source,level,time,message FROM logs ORDER BY time")
	if err != nil {
		return err
	}
	getLogsSince, err := conn.Prepare(
		"SELECT func_id,source,level,time,message FROM logs WHERE time>? ORDER BY time")
	if err != nil {
		return err
	}
	clearLogs, err := conn.Prepare(
		"DELETE FROM logs")
	if err != nil {
		return err
	}
	clearLogsBefore, err := conn.Prepare(
		"DELETE FROM logs WHERE time<?")
	if err != nil {
		return err
	}

	conn.LogsWriteStmt = writeLog
	conn.LogsGetStmt = getLogs
	conn.LogsGetSinceStmt = getLogsSince
	conn.LogsClearStmt = clearLogs
	conn.LogsClearBeforeStmt = clearLogsBefore

	return nil
}

func (conn *DBConnection) WriteLogWithRawTime(recordWrapper *utils.LogRecordWrapper) error {
	return ExecBlind(
		conn.LogsWriteStmt,
		recordWrapper.ID,
		recordWrapper.Source,
		recordWrapper.Level,
		recordWrapper.Time,
		recordWrapper.Message)
}

func (conn *DBConnection) WriteLog(record *utils.LogRecord) error {
	recordWrapper := utils.WrapLogRecord(record, conn.Config.DBTimeFormat)
	return conn.WriteLogWithRawTime(recordWrapper)
}

// We trust that the incoming JSON has the correct time format
func (conn *DBConnection) WriteLogFromJSON(recordBytes []byte) error {
	var recordWrapper utils.LogRecordWrapper
	if err := json.Unmarshal(recordBytes, &recordWrapper); err != nil {
		return err
	}
	return conn.WriteLogWithRawTime(&recordWrapper)
}

func (conn *DBConnection) GetLogRowsSince(timestamp string) (*sql.Rows, error) {
	if timestamp == "" {
		return conn.LogsGetStmt.Query()
	} else {
		return conn.LogsGetSinceStmt.Query(timestamp)
	}
}

func (conn *DBConnection) GetLogsSince(timestamp string) ([]utils.LogRecordWrapper, error) {
	result := make([]utils.LogRecordWrapper, 0)
	rows, err := conn.GetLogRowsSince(timestamp)
	if err != nil {
		return result, err
	}

	for rows.Next() {
		var record utils.LogRecordWrapper
		err := rows.Scan(
			&record.ID, &record.Source, &record.Level,
			&record.Time, &record.Message)
		if err != nil {
			// Maybe we should return here
			continue
		}

		result = append(result, record)
	}

	return result, rows.Err()
}

func (conn *DBConnection) ClearLogsBefore(timestamp string) error {
	if timestamp == "" {
		return ExecBlind(conn.LogsClearStmt)
	} else {
		return ExecBlind(conn.LogsClearBeforeStmt, timestamp)
	}
}

// Satisfies the utils.LogSink interface
type DBLogSink struct {
	Conn *DBConnection
}

func NewDBLogSink(conn *DBConnection) *DBLogSink {
	return &DBLogSink{Conn: conn}
}

func (logSink *DBLogSink) Consume(record *utils.LogRecord) {
	logSink.Conn.WriteLog(record)
}

func (conn *DBConnection) StartStoringLogs(cfg *config.Config) *DBConnection {
	cfg.LoggerFactory.AddSink(NewDBLogSink(conn))
	return conn
}
