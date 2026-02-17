package local

import (
	"eo4eu.eu/faas-operator/src/config"
	"errors"
	"fmt"
	"strings"
)

func (conn *DBConnection) InitFiles() error {
	createStatement := `
    CREATE TABLE IF NOT EXISTS files (
      id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
      func_id TEXT NOT NULL,
      path TEXT NOT NULL,
      spec BLOB NOT NULL,
      batch_id INTEGER,
      file_group INTEGER,
      FOREIGN KEY (func_id) REFERENCES funcs (id)
        ON UPDATE CASCADE
        ON DELETE CASCADE,
      FOREIGN KEY (batch_id) REFERENCES batches (id)
        ON UPDATE CASCADE
        ON DELETE CASCADE
    );`
	_, err := conn.DB.Exec(createStatement)
	if err != nil {
		return errors.New(fmt.Sprintf(
			"Failed to create table: %s", err.Error()))
	}

	getPaths, err := conn.Prepare(
		"SELECT path FROM files where func_id=?")
	if err != nil {
		return err
	}
	getForFunc, err := conn.Prepare(
		"SELECT spec FROM files where func_id=?")
	if err != nil {
		return err
	}
	getAllString := `
    SELECT
      CAST(
        FORMAT(
          '{"id": %s, "path_specs": [%s]}',
          batch_id,
          STRING_AGG(group_spec, ",")
        ) AS BLOB
      ) AS batch_spec
    FROM (
      SELECT
        batch_id,
        FORMAT(
          "[%s]",
          STRING_AGG(FORMAT("%s", spec), ",")
        ) AS group_spec
      FROM files
      WHERE func_id = ?
      GROUP BY batch_id, file_group
      ORDER BY batch_id, file_group
    )
    GROUP BY batch_id
    ORDER BY batch_id;
    `
	getAllForFunc, err := conn.Prepare(getAllString)
	if err != nil {
		return err
	}
	getForBatch, err := conn.Prepare(
		"SELECT spec FROM files where batch_id=?")
	if err != nil {
		return err
	}
	deleteFiles, err := conn.Prepare(
		"DELETE FROM files WHERE func_id=?")
	if err != nil {
		return err
	}

	conn.FilesGetPathsStmt = getPaths
	conn.FilesGetForFuncStmt = getForFunc
	conn.FilesGetAllForFuncStmt = getAllForFunc
	conn.FilesGetForBatchStmt = getForBatch
	conn.FilesDeleteStmt = deleteFiles

	return nil
}

// We build this particular query dynamically instead of using a prepared statement
// because we don't know how many rows we have to add beforehand
func (conn *DBConnection) InitFilesForFunc(funcID string, pathSpecs []config.PathSpec) error {
	if len(pathSpecs) <= 0 {
		return nil
	}

	statementBuilder := strings.Builder{}
	_, err := statementBuilder.WriteString(`
    INSERT INTO files(func_id,path,spec)
      VALUES
    `)
	if err != nil {
		return err
	}

	for idx, spec := range pathSpecs {
		sep := ','
		if idx == len(pathSpecs)-1 {
			sep = ';'
		}

		specJSON, err := spec.ToJSONString()
		if err != nil {
			return err
		}
		_, err = statementBuilder.WriteString(fmt.Sprintf(
			"('%s','%s','%s')%c\n",
			funcID,
			spec.Path,
			specJSON,
			sep,
		))
		if err != nil {
			return err
		}
	}
	_, err = conn.DB.Exec(statementBuilder.String())
	return err
}

func (conn *DBConnection) GetFilesForFunc(funcID string) ([]config.PathSpec, error) {
	return QueryAndSerializeAll[config.PathSpec](conn.FilesGetForFuncStmt, funcID)
}

func (conn *DBConnection) GetPathsForFunc(funcID string) ([]string, error) {
	return QueryAll[string](conn.FilesGetPathsStmt, funcID)
}

func (conn *DBConnection) GetFilesForBatch(batchID int64) ([]config.PathSpec, error) {
	return QueryAndSerializeAll[config.PathSpec](conn.FilesGetForBatchStmt, batchID)
}

func (conn *DBConnection) AssignFilesToBatch(funcID string, batchID int64, paths []string) error {
	if len(paths) <= 0 {
		return nil
	}

	statementFmt := `
    UPDATE files
    SET batch_id = ?
    WHERE func_id = ? AND path IN (%s);
    `
	pathTuple := FormatStringSlice(paths)
	statement := fmt.Sprintf(statementFmt, pathTuple)

	_, err := conn.DB.Exec(statement, batchID, funcID)
	return err
}

func (conn *DBConnection) AssignFilesToGroup(funcID string, group int, paths []string) error {
	if len(paths) <= 0 {
		return nil
	}

	statementFmt := `
    UPDATE files
    SET file_group = ?
    WHERE func_id = ? AND path IN (%s);
    `
	pathTuple := FormatStringSlice(paths)
	statement := fmt.Sprintf(statementFmt, pathTuple)

	_, err := conn.DB.Exec(statement, group, funcID)
	return err
}

func (conn *DBConnection) AssignPathSpecsToBatch(funcID string, batchID int64, pathSpecs []config.PathSpec) error {
	paths := make([]string, len(pathSpecs))
	for idx, spec := range pathSpecs {
		paths[idx] = spec.Path
	}
	return conn.AssignFilesToBatch(funcID, batchID, paths)
}

func (conn *DBConnection) AssignPathSpecsToGroup(funcID string, group int, pathSpecs []config.PathSpec) error {
	paths := make([]string, len(pathSpecs))
	for idx, spec := range pathSpecs {
		paths[idx] = spec.Path
	}
	return conn.AssignFilesToGroup(funcID, group, paths)
}

// The method returns BatchSpecs but it's in this file because it only
// reads the files table
func (conn *DBConnection) ReadBatchSpecs(funcID string) ([]config.BatchSpec, error) {
	return QueryAndSerializeAll[config.BatchSpec](conn.FilesGetAllForFuncStmt, funcID)
}

// func (conn *DBConnection) ReadBatchSpecs(funcID string) ([]config.BatchSpec, error) {
//     result := make([]config.BatchSpec, 0)
//     batchMapping := make(map[int64]int)
//
// 	rows, err := conn.FilesGetAllForFuncStmt.Query(funcID)
// 	if err != nil {
// 		return result, err
// 	}
//
// 	for rows.Next() {
//         var batchID int64
//         var group int
// 		var specBytes []byte
// 		if err := rows.Scan(&batchID, &group, &specBytes); err != nil {
// 			return result, err
// 		}
//
// 		var spec config.PathSpec
// 		if err := json.Unmarshal(specBytes, &spec); err != nil {
// 			return result, err
// 		}
//
//         if batchIdx, ok := batchMapping[batchID]; ok {
//             result[batchIdx].PathSpecs = append(
//                 result[batchIdx].PathSpecs, spec)
//         } else {
//             batchSpec := config.BatchSpec{
//                 BatchID: batchID,
//                 PathSpecs: make([][]config.PathSpec, group),
//             }
//             batchSpec.PathSpecs[0] = make([]config.PathSpec, 0)
//             result = append(result, batchSpec)
//             batchMapping[batchID] = len(result) - 1
//         }
// 	}
//
// 	return result, rows.Err()
// }
