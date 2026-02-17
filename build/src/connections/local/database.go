package local

import (
	"database/sql"
	"encoding/json"
	"eo4eu.eu/faas-operator/src/config"
	"eo4eu.eu/faas-operator/src/utils"
	"errors"
	"fmt"
	_ "github.com/mattn/go-sqlite3"
	"strings"
)

type DBConnection struct {
	DB                     *sql.DB
	Config                 *config.Config
	VacuumStmt             *sql.Stmt
	FuncNewEntryStmt       *sql.Stmt
	FuncUpdateStatusStmt   *sql.Stmt
	FuncGetStatusStmt      *sql.Stmt
	FuncUpdateMessageStmt  *sql.Stmt
	FuncGetMessageStmt     *sql.Stmt
	FuncGetNumOfJobsStmt   *sql.Stmt
	FuncExistsStmt         *sql.Stmt
	FuncDeleteStmt         *sql.Stmt
	FuncCountRunningStmt   *sql.Stmt
	BatchNewEntryStmt      *sql.Stmt
	BatchUpdateStatusStmt  *sql.Stmt
	BatchGetStatusStmt     *sql.Stmt
	BatchGetFuncIDStmt     *sql.Stmt
	BatchDeleteStmt        *sql.Stmt
	BatchGetStatsStmt      *sql.Stmt
	BatchGetIDsStmt        *sql.Stmt
	BatchGetResponsesStmt  *sql.Stmt
	BatchWriteResponseStmt *sql.Stmt
	FilesGetPathsStmt      *sql.Stmt
	FilesGetForFuncStmt    *sql.Stmt
	FilesGetAllForFuncStmt *sql.Stmt
	FilesGetForBatchStmt   *sql.Stmt
	FilesDeleteStmt        *sql.Stmt
	LogsWriteStmt          *sql.Stmt
	LogsGetStmt            *sql.Stmt
	LogsGetSinceStmt       *sql.Stmt
	LogsClearStmt          *sql.Stmt
	LogsClearBeforeStmt    *sql.Stmt
}

func (conn *DBConnection) Prepare(query string) (*sql.Stmt, error) {
	result, err := conn.DB.Prepare(query)
	if err != nil {
		return result, errors.New(fmt.Sprintf(
			"Failed to prepare statement \"%s\": %s", query, err))
	}

	return result, nil
}

func NewDBConnection(cfg *config.Config) (*DBConnection, error) {
	dbType := cfg.Static.DBType
	url := cfg.GetDBPath()
	db, err := sql.Open(dbType, fmt.Sprintf("file:%s", url))
	if err != nil {
		return &DBConnection{}, err
	}

	return &DBConnection{
		DB:     db,
		Config: cfg,
	}, nil
}

func ExecBlind(stmt *sql.Stmt, args ...any) error {
	_, err := stmt.Exec(args...)
	return err
}

func ExecAndGetID(stmt *sql.Stmt, args ...any) (int64, error) {
	result, err := stmt.Exec(args...)
	if err != nil {
		return -1, err
	}
	return result.LastInsertId()
}

func QueryFirst[T any](stmt *sql.Stmt, args ...any) (T, error) {
	row := stmt.QueryRow(args...)
	var result T
	if err := row.Scan(&result); err != nil {
		return result, err
	}
	return result, nil
}

func QueryAll[T any](stmt *sql.Stmt, args ...any) ([]T, error) {
	result := make([]T, 0)

	rows, err := stmt.Query(args...)
	if err != nil {
		return result, err
	}
	defer rows.Close()

	for rows.Next() {
		var item T
		if err := rows.Scan(&item); err != nil {
			return result, err
		}
		result = append(result, item)
	}

	return result, rows.Err()
}

func QueryFirstForMultipleColumns[T any](stmt *sql.Stmt, numCol int, args ...any) ([]T, error) {
	row := stmt.QueryRow(args...)

	result := make([]T, numCol)
	resultPtrs := make([]any, numCol)
	for idx, _ := range result {
		resultPtrs[idx] = &result[idx]
	}

	if err := row.Scan(resultPtrs...); err != nil {
		return result, err
	}
	return result, nil
}

// NOTE: The column must be of type BLOB
func QueryAndSerializeFirst[T any](stmt *sql.Stmt, args ...any) (*T, error) {
	var result T
	resultBytes, err := QueryFirst[[]byte](stmt, args...)
	if err != nil {
		return &result, errors.New(fmt.Sprintf(
			"Query failed: %s", err.Error()))
	}

	if err := json.Unmarshal(resultBytes, &result); err != nil {
		return &result, errors.New(fmt.Sprintf(
			"Serialization of \"%s\" failed: %s",
			string(resultBytes),
			err.Error()))
	}

	return &result, nil
}

// NOTE: The column must be of type BLOB
func QueryAndSerializeAll[T any](stmt *sql.Stmt, args ...any) ([]T, error) {
	result := make([]T, 0)

	rows, err := stmt.Query(args...)
	if err != nil {
		return result, errors.New(fmt.Sprintf(
			"Query failed: %s", err.Error()))
	}
	defer rows.Close()

	for rows.Next() {
		var itemBytes []byte
		if err := rows.Scan(&itemBytes); err != nil {
			return result, errors.New(fmt.Sprintf(
				"Scan failed: %s", err.Error()))
		}

		var item T
		if err := json.Unmarshal(itemBytes, &item); err != nil {
			return result, errors.New(fmt.Sprintf(
				"Serialization of \"%s\" failed: %s",
				string(itemBytes),
				err.Error()))
		}

		result = append(result, item)
	}

	return result, rows.Err()
}

// NOTE: The column must be of type BLOB
func QueryAndSerializeAllWithDefault[T any](stmt *sql.Stmt, defaultConstructor func() T, args ...any) ([]T, error) {
	result := make([]T, 0)

	rows, err := stmt.Query(args...)
	if err != nil {
		return result, err
	}
	defer rows.Close()

	for rows.Next() {
		var itemBytes []byte
		if err := rows.Scan(&itemBytes); err == nil {
			var item T
			if err := json.Unmarshal(itemBytes, &item); err == nil {
				result = append(result, item)
				continue
			}
		}

		result = append(result, defaultConstructor())
	}

	return result, rows.Err()
}

func FormatStringSlice(items []string) string {
	quotedItems := make([]string, len(items))
	for idx, item := range items {
		quotedItems[idx] = fmt.Sprintf("'%s'", item)
	}
	return strings.Join(quotedItems, ",")
}

func FormatIntSlice(items []int) string {
	formattedItems := make([]string, len(items))
	for idx, item := range items {
		formattedItems[idx] = fmt.Sprintf("%d", item)
	}
	return strings.Join(formattedItems, ",")
}

func (conn *DBConnection) Init() error {
	vacuum, err := conn.Prepare("VACUUM;")
	if err != nil {
		return err
	}
	conn.VacuumStmt = vacuum

	if err := conn.InitFuncs(); err != nil {
		return errors.New(fmt.Sprintf(
			"Failed to init funcs table: %s", err))
	}
	if err := conn.InitBatches(); err != nil {
		return errors.New(fmt.Sprintf(
			"Failed to init batches table: %s", err))
	}
	if err := conn.InitFiles(); err != nil {
		return errors.New(fmt.Sprintf(
			"Failed to init files table: %s", err))
	}
	if err := conn.InitLogs(); err != nil {
		return errors.New(fmt.Sprintf(
			"Failed to init logs table: %s", err))
	}
	return nil
}

func (conn *DBConnection) Vacuum() error {
	return ExecBlind(conn.VacuumStmt)
}

func (conn *DBConnection) TryCount(table, column, query string, queryArgs ...any) (int, error) {
	statement := `
    SELECT COUNT(?)
    FROM ?
    WHERE %s;
    `

	allArgs := make([]any, 2+len(queryArgs))
	allArgs[0] = &column
	allArgs[1] = &table
	for idx, queryArg := range queryArgs {
		allArgs[idx+2] = queryArg
	}
	rows, err := conn.DB.Query(
		fmt.Sprintf(statement, query), allArgs...)
	if err != nil {
		logger := conn.Config.NewDefaultLogger()
		logger.Fail(
			"Failed to count \"%s\" from \"%s\" where \"%s\": %s",
			column, table, query, err.Error())
		return -1, err
	}
	defer rows.Close()

	var count int
	if err := rows.Scan(&count); err != nil {
		return -1, err
	}
	return count, nil
}

func (conn *DBConnection) Count(table, column, query string, queryArgs ...any) int {
	count, _ := conn.TryCount(table, column, query, queryArgs...)
	return count
}

func (conn *DBConnection) Exists(table, column, query string, queryArgs ...any) bool {
	return conn.Count(table, column, query, queryArgs...) > 0
}

func (conn *DBConnection) DeleteFuncEntry(funcID string, logger *utils.Logger) {
	logger.Info("Deleting function entry...")
	if err := ExecBlind(conn.FuncDeleteStmt, funcID); err != nil {
		logger.Fail("Failed to delete entry from funcs table: %s", err.Error())
	}
	if err := ExecBlind(conn.BatchDeleteStmt, funcID); err != nil {
		logger.Fail("Failed to delete entry from batches table: %s", err.Error())
	}
	if err := ExecBlind(conn.FilesDeleteStmt, funcID); err != nil {
		logger.Fail("Failed to delete entry from files table: %s", err.Error())
	}
	// NOTE: We do not delete the logs
}
