package local

import (
	"eo4eu.eu/faas-operator/src/config"
	"eo4eu.eu/faas-operator/src/utils"
	"errors"
	"fmt"
	"strings"
)

func (conn *DBConnection) InitBatches() error {
	createStatement := `
    CREATE TABLE IF NOT EXISTS batches (
      id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
      func_id TEXT NOT NULL,
      status TEXT,
      response BLOB,
      FOREIGN KEY (func_id) REFERENCES funcs (id)
        ON UPDATE CASCADE
        ON DELETE CASCADE
    );`
	_, err := conn.DB.Exec(createStatement)
	if err != nil {
		return errors.New(fmt.Sprintf(
			"Failed to create table: %s", err.Error()))
	}

	newEntry, err := conn.Prepare(
		"INSERT INTO batches(func_id) VALUES(?)")
	if err != nil {
		return err
	}
	updateStatus, err := conn.Prepare(
		"UPDATE batches SET status=? WHERE id=?")
	if err != nil {
		return err
	}
	getStatus, err := conn.Prepare(
		"SELECT status FROM batches WHERE id=?")
	if err != nil {
		return err
	}
	getFuncID, err := conn.Prepare(
		"SELECT func_id FROM batches WHERE id=?")
	if err != nil {
		return err
	}
	deleteBatches, err := conn.Prepare(
		"DELETE FROM batches WHERE func_id=?")
	if err != nil {
		return err
	}
	// COUNT(response) will only count batches with non-null responses (finished)
	getStatsString := `
    SELECT COUNT(response), COUNT(*)
    FROM batches
    WHERE func_id = ?
    `
	getStats, err := conn.Prepare(getStatsString)
	if err != nil {
		return err
	}
	getIDs, err := conn.Prepare(
		"SELECT id FROM batches WHERE func_id=?")
	if err != nil {
		return err
	}

	getResponsesString := `
    SELECT response FROM batches
    WHERE func_id=?
    `
	getResponses, err := conn.Prepare(getResponsesString)
	if err != nil {
		return err
	}
	writeResponse, err := conn.Prepare(
		"UPDATE batches SET response=? WHERE id=?")
	if err != nil {
		return err
	}

	conn.BatchNewEntryStmt = newEntry
	conn.BatchUpdateStatusStmt = updateStatus
	conn.BatchGetStatusStmt = getStatus
	conn.BatchGetFuncIDStmt = getFuncID
	conn.BatchDeleteStmt = deleteBatches
	conn.BatchGetStatsStmt = getStats
	conn.BatchGetIDsStmt = getIDs
	conn.BatchGetResponsesStmt = getResponses
	conn.BatchWriteResponseStmt = writeResponse

	return nil
}

func (conn *DBConnection) NewBatchEntry(funcID string) (int64, error) {
	return ExecAndGetID(conn.BatchNewEntryStmt, funcID)
}

func (conn *DBConnection) UpdateBatchStatus(batchID int64, status string) error {
	return ExecBlind(conn.BatchUpdateStatusStmt, status, batchID)
}

func (conn *DBConnection) GetBatchStatus(batchID int64) (string, error) {
	return QueryFirst[string](conn.BatchGetStatusStmt, batchID)
}

func (conn *DBConnection) GetFuncIDForBatch(batchID int64) (string, error) {
	return QueryFirst[string](conn.BatchGetFuncIDStmt, batchID)
}

func (conn *DBConnection) GetBatchStatsForFunc(funcID string) (int64, int64, error) {
	stats, err := QueryFirstForMultipleColumns[int64](conn.BatchGetStatsStmt, 2, funcID)
	if err != nil {
		return -1, -1, err
	}
	return stats[0], stats[1], nil
}

func (conn *DBConnection) GetBatchIDsForFunc(funcID string) ([]int64, error) {
	return QueryAll[int64](conn.BatchGetIDsStmt, funcID)
}

// This will check if the func has already been split into batches, and
// if not, it will split it using the default method: Getting num_jobs from
// the funcs table and splitting the files found in the files table
// into num_jobs batches, each having about len(files) / num_jobs files
// TODO: Maybe this whole thing can be done with some sort of join
func (conn *DBConnection) GetBatchSpecsForFunc(funcID string) ([]config.BatchSpec, error) {
	logger := conn.Config.NewLoggerWithID(funcID)

	batchIDs, err := conn.GetBatchIDsForFunc(funcID)
	if err != nil {
		return []config.BatchSpec{}, err
	}

	// If the Batch IDs haven't already been set, use the default method
	if len(batchIDs) == 0 {
		logger.Info("Batches have not been set, will split using the default method")
		if err := conn.SplitFilesIntoBatchesDefault(funcID); err != nil {
			return []config.BatchSpec{}, err
		}
		// Retry calling this function after having split the files
		return conn.GetBatchSpecsForFunc(funcID)
	}

	// Otherwise, simply read them (this method is in table_files.go)
	return conn.ReadBatchSpecs(funcID)
}

// This one also creates the appropriate batch entries in the batches table
// func (conn *DBConnection) GetDefaultBatchSpecsForFunc(funcID string) ([]config.BatchSpec, error) {
// 	logger := conn.Config.NewLoggerWithID(funcID)
//
// 	numOfJobs, err := conn.GetNumOfJobsForFunc(funcID)
// 	if err != nil {
// 		return []config.BatchSpec{}, err
// 	}
// 	logger.Info("Number of jobs: %d", numOfJobs)
//
// 	pathSpecs, err := conn.GetFilesForFunc(funcID)
// 	if err != nil {
// 		return []config.BatchSpec{}, err
// 	}
// 	numOfFiles := int64(len(pathSpecs))
//
// 	if numOfJobs > numOfFiles {
// 		numOfJobs = numOfFiles
// 	}
// 	filesPerBatch := 1
// 	if numOfJobs < numOfFiles {
// 		filesPerBatch = int(numOfFiles / numOfJobs)
// 		if numOfFiles%numOfJobs != 0 {
// 			// Add more files to each batch, and the last
// 			// one will have fewer
// 			filesPerBatch += 1
// 		}
// 	}
//
// 	result := make([]config.BatchSpec, numOfJobs)
// 	for batchIdx, _ := range result {
// 		batchID, err := conn.NewBatchEntry(funcID) // Creating the batch entry
// 		if err != nil {
// 			return result, err
// 		}
// 		result[batchIdx].ID = batchID
//
// 		batchFiles := make([]config.PathSpec, 0, filesPerBatch)
// 		for fileIdx := 0; fileIdx < filesPerBatch; fileIdx += 1 {
// 			// The index in the pathSpecs slice
// 			realFileIdx := batchIdx*filesPerBatch + fileIdx
// 			if int64(realFileIdx) >= numOfFiles {
// 				break
// 			}
//
// 			batchFiles = append(batchFiles, pathSpecs[realFileIdx])
// 		}
//
// 		result[batchIdx].PathSpecs = batchFiles
// 		if err := conn.AssignPathSpecsToBatch(funcID, batchID, batchFiles); err != nil {
// 			return result, err
// 		}
// 	}
//
// 	return result, nil
// }
//
// // This one also creates the appropriate batch entries in the batches table
// // NOTE: This is meant to accomodate user-specified batch splitting. The paths
// // variable should be given to us by an external service where the user's code runs
// func (conn *DBConnection) GetCustomBatchSpecsForFunc(
// 	funcID string,
// 	paths [][]string,
// ) ([]config.BatchSpec, error) {
// 	// Making sure the number of jobs always stays below MaxNumOfJobs
// 	mergedPaths := utils.MergeStringSlices(paths, conn.Config.MaxNumOfJobs)
// 	numOfJobs := len(mergedPaths)
//
// 	result := make([]config.BatchSpec, numOfJobs)
// 	for batchIdx, paths := range mergedPaths {
// 		batchID, err := conn.NewBatchEntry(funcID) // Creating the batch entry
// 		if err != nil {
// 			return result, err
// 		}
// 		result[batchIdx].ID = batchID
//
// 		// We tell the DB which files correspond to this batch
// 		if err := conn.AssignFilesToBatch(funcID, batchID, paths); err != nil {
// 			return result, err
// 		}
// 		// And then we get the specs for those files from the DB
// 		pathSpecs, err := conn.GetFilesForBatch(batchID)
// 		if err != nil {
// 			return result, err
// 		}
//
// 		result[batchIdx].PathSpecs = pathSpecs
// 	}
//
// 	return result, nil
// }

func (conn *DBConnection) DescribeBatches(funcID string, batchedGroups [][][]string) {
	logger := conn.Config.NewLoggerWithID(funcID)

	numBatches := len(batchedGroups)
	numFilesPerBatch := make([]string, numBatches)
	numGroups := 0
	numFiles := 0
	for idx, batch := range batchedGroups {
		numFilesInBatch := 0
		for _, group := range batch {
			numFilesInBatch += len(group)
		}

		numGroups += len(batch)
		numFiles += numFilesInBatch
		numFilesPerBatch[idx] = fmt.Sprintf("%d", numFilesInBatch)
	}

	logger.Info(
		"Will split %d files across %d groups and %d batches",
		numFiles, numGroups, numBatches)

	logger.Info(
		"Number of files per batch: %s",
		strings.Join(numFilesPerBatch, ", "))
}

func (conn *DBConnection) MergeBatchedGroups(batchedGroups [][][]string) [][][]string {
	result := make([][][]string, len(batchedGroups))
	for batchIdx, batch := range batchedGroups {
		flatBatch := make([][]string, 1)
		lenOfAllGroups := 0
		for _, group := range batch {
			lenOfAllGroups += len(group)
		}

		flatBatch[0] = make([]string, lenOfAllGroups)
		fileIdx := 0
		for _, group := range batch {
			for _, file := range group {
				flatBatch[0][fileIdx] = file
				fileIdx += 1
			}
		}

		result[batchIdx] = flatBatch
	}

	return result
}

func (conn *DBConnection) SplitFilesIntoBatches(
	funcID string,
	groups [][]string,
	weights []float64,
	numJobs int,
	mergeGroups bool,
) error {
	if numJobs > conn.Config.MaxNumOfJobs {
		numJobs = conn.Config.MaxNumOfJobs
	}

	batchedGroups := utils.GroupByWeight[[]string](groups, weights, numJobs)
	maxGroupNum := 0
	if mergeGroups {
		batchedGroups = conn.MergeBatchedGroups(batchedGroups)
		maxGroupNum = 1
	} else {
		// Otherwise, batches may have multiple groups
		for _, batch := range batchedGroups {
			batchGroupNum := len(batch)
			if batchGroupNum > maxGroupNum {
				maxGroupNum = batchGroupNum
			}
		}
	}
	conn.DescribeBatches(funcID, batchedGroups)

	batchIDs := make([]int64, len(batchedGroups))
	batchFiles := make([][]string, len(batchedGroups))
	for batchIdx, _ := range batchFiles {
		batchFiles[batchIdx] = make([]string, 0)
	}
	groupFiles := make([][]string, maxGroupNum)
	for groupIdx, _ := range groupFiles {
		groupFiles[groupIdx] = make([]string, 0)
	}

	for batchIdx, batch := range batchedGroups {
		batchID, err := conn.NewBatchEntry(funcID)
		if err != nil {
			return err
		}
		batchIDs[batchIdx] = batchID

		for groupIdx, group := range batch {
			groupFiles[groupIdx] = append(groupFiles[groupIdx], group...)
			batchFiles[batchIdx] = append(batchFiles[batchIdx], group...)
		}
	}

	for batchIdx, files := range batchFiles {
		batchID := batchIDs[batchIdx]
		if err := conn.AssignFilesToBatch(funcID, batchID, files); err != nil {
			return err
		}
	}
	for groupIdx, files := range groupFiles {
		if err := conn.AssignFilesToGroup(funcID, groupIdx, files); err != nil {
			return err
		}
	}

	return nil
}

func (conn *DBConnection) SplitFilesIntoBatchesDefault(funcID string) error {
	paths, err := conn.GetPathsForFunc(funcID)
	if err != nil {
		return err
	}

	groups := make([][]string, len(paths))
	weights := make([]float64, len(paths))
	for idx, path := range paths {
		groups[idx] = []string{path}
		weights[idx] = 1
	}

	numJobs := 1
	mergeGroups := true
	return conn.SplitFilesIntoBatches(funcID, groups, weights, numJobs, mergeGroups)
}

func (conn *DBConnection) GetResponses(funcID string) ([]map[string]any, error) {
	return QueryAndSerializeAllWithDefault[map[string]any](
		conn.BatchGetResponsesStmt,
		func() map[string]any { return make(map[string]any) },
		funcID)
}

func (conn *DBConnection) WriteResponse(batchID int64, response []byte) error {
	return ExecBlind(conn.BatchWriteResponseStmt, response, batchID)
}
