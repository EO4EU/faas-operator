package local

import (
	"errors"
	"fmt"
)

// I do not like the fact that we use text primary keys,
// however it will make everything simpler so it's worth it
func (conn *DBConnection) InitFuncs() error {
	createStatement := `
    CREATE TABLE IF NOT EXISTS funcs (
      id TEXT NOT NULL PRIMARY KEY,
      num_jobs INTEGER NOT NULL,
      status TEXT NOT NULL,
      message TEXT
    ) WITHOUT ROWID;`

	_, err := conn.DB.Exec(createStatement)
	if err != nil {
		return errors.New(fmt.Sprintf(
			"Failed to create table: %s", err.Error()))
	}

	newEntry, err := conn.Prepare(
		"INSERT INTO funcs(id,num_jobs,status) VALUES(?,?,'pending')")
	if err != nil {
		return err
	}
	updateStatus, err := conn.Prepare(
		"UPDATE funcs SET status=? WHERE id=?")
	if err != nil {
		return err
	}
	getStatus, err := conn.Prepare(
		"SELECT status FROM funcs WHERE id=?")
	if err != nil {
		return err
	}
	updateMessage, err := conn.Prepare(
		"UPDATE funcs SET message=? WHERE id=?")
	if err != nil {
		return err
	}
	getMessage, err := conn.Prepare(
		"SELECT message FROM funcs WHERE id=?")
	if err != nil {
		return err
	}
	getNumOfJobs, err := conn.Prepare(
		"SELECT num_jobs FROM funcs WHERE id=?")
	if err != nil {
		return err
	}
	countRunning, err := conn.Prepare(
		"SELECT COUNT(id) FROM funcs")
	if err != nil {
		return err
	}
	funcExists, err := conn.Prepare(
		"SELECT id FROM funcs WHERE id=?")
	if err != nil {
		return err
	}
	deleteFunc, err := conn.Prepare(
		"DELETE FROM funcs WHERE id=?")
	if err != nil {
		return err
	}

	conn.FuncNewEntryStmt = newEntry
	conn.FuncUpdateStatusStmt = updateStatus
	conn.FuncGetStatusStmt = getStatus
	conn.FuncUpdateMessageStmt = updateMessage
	conn.FuncGetMessageStmt = getMessage
	conn.FuncGetNumOfJobsStmt = getNumOfJobs
	conn.FuncCountRunningStmt = countRunning
	conn.FuncExistsStmt = funcExists
	conn.FuncDeleteStmt = deleteFunc

	return nil
}

func (conn *DBConnection) LimitNumOfJobs(numOfJobs int) int {
	if numOfJobs <= 0 {
		return 1
	}
	if numOfJobs > conn.Config.MaxNumOfJobs {
		return conn.Config.MaxNumOfJobs
	}
	return numOfJobs
}

func (conn *DBConnection) NewFuncEntry(
	funcID string,
	numOfJobs int,
) error {
	return ExecBlind(
		conn.FuncNewEntryStmt, funcID, conn.LimitNumOfJobs(numOfJobs))
}

func (conn *DBConnection) UpdateFuncStatus(funcID string, status string) error {
	return ExecBlind(conn.FuncUpdateStatusStmt, status, funcID)
}

func (conn *DBConnection) GetFuncStatus(funcID string) (string, error) {
	return QueryFirst[string](conn.FuncGetStatusStmt, funcID)
}

func (conn *DBConnection) UpdateFuncMessage(funcID string, status string) error {
	return ExecBlind(conn.FuncUpdateMessageStmt, status, funcID)
}

func (conn *DBConnection) GetFuncMessage(funcID string) (string, error) {
	return QueryFirst[string](conn.FuncGetMessageStmt, funcID)
}

func (conn *DBConnection) GetNumOfJobsForFunc(funcID string) (int64, error) {
	return QueryFirst[int64](conn.FuncGetNumOfJobsStmt, funcID)
}

func (conn *DBConnection) CountRunningFuncs() (int64, error) {
	return QueryFirst[int64](conn.FuncCountRunningStmt)
}

func (conn *DBConnection) FuncExists(funcID string) bool {
	_, err := QueryFirst[string](conn.FuncExistsStmt, funcID)
	return err == nil
}

func (conn *DBConnection) DeleteFunc(funcID string) error {
	return ExecBlind(conn.FuncDeleteStmt, funcID)
}

// func (conn *DBConnection) GetPayloadForFunc(funcID string) (*config.PayloadConfig, error) {
// 	rows, err := conn.DB.Query("SELECT payload FROM funcs WHERE id=?", funcID)
// 	if err != nil {
// 		return nil, err
// 	}
//
// 	var payloadBytes []byte
// 	err = rows.Scan(&payloadBytes)
// 	if err != nil {
// 		return nil, err
// 	}
//
// 	var result config.PayloadConfig
// 	err = json.Unmarshal(payloadBytes, &result)
// 	return &result, err
// }
//
