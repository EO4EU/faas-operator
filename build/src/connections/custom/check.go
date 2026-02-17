package custom

import (
	"context"
	"eo4eu.eu/faas-operator/src/config"
	"eo4eu.eu/faas-operator/src/connections/local"
	"eo4eu.eu/faas-operator/src/utils"
	"errors"
	"fmt"
)

type Checker interface {
	Check(context.Context) error
}

type FuncStatusChecker struct {
	Conn   *local.DBConnection
	FuncID string
	Status string
}

func (checker *FuncStatusChecker) Check(ctx context.Context) error {
	status, err := checker.Conn.GetFuncStatus(checker.FuncID)
	if err != nil {
		return err
	}

	if status == checker.Status {
		return nil
	} else {
		return errors.New(fmt.Sprintf(
			"Function status should be \"%s\", got \"%s\"",
			checker.Status, status))
	}
}

type BatchStatusChecker struct {
	Conn    *local.DBConnection
	FuncID  string
	BatchID int64
	Status  string
}

func (checker *BatchStatusChecker) Check(ctx context.Context) error {
	status, err := checker.Conn.GetBatchStatus(checker.BatchID)
	if err != nil {
		return err
	}

	if status == checker.Status {
		return nil
	} else {
		return errors.New(fmt.Sprintf(
			"Batch %d status should be \"%s\", got \"%s\"",
			checker.BatchID, checker.Status, status))
	}
}

// Creates the resource and waits until some update to the
// local database happens. This means the resource is expected
// to ping some other endpoint in the operator which updates
// the database in the correct way
type CreatorWithCheck struct {
	Inner   config.Creator
	Retrier *utils.Retrier
	Checker Checker
}

func (creator *CreatorWithCheck) Create(ctx context.Context) error {
	if err := creator.Inner.Create(ctx); err != nil {
		return err
	}

	return creator.Retrier.Execute(
		ctx,
		fmt.Sprintf("Checking \"%s\"", creator.Meta().Name),
		creator.Checker.Check)
}

func (creator *CreatorWithCheck) Meta() *config.CreatorMeta {
	return creator.Inner.Meta()
}

func NewCreatorWithFuncCheck(
	inner config.Creator,
	conn *local.DBConnection,
	cfg *config.Config,
	funcID string,
	status string,
) *CreatorWithCheck {
	return &CreatorWithCheck{
		Inner:   inner,
		Retrier: cfg.GetRetrier("DB"),
		Checker: &FuncStatusChecker{
			Conn:   conn,
			FuncID: funcID,
			Status: status,
		},
	}
}

func NewCreatorWithBatchCheck(
	inner config.Creator,
	conn *local.DBConnection,
	cfg *config.Config,
	funcID string,
	batchID int64,
	status string,
) *CreatorWithCheck {
	return &CreatorWithCheck{
		Inner:   inner,
		Retrier: cfg.GetRetrier("DB"),
		Checker: &BatchStatusChecker{
			Conn:    conn,
			FuncID:  funcID,
			BatchID: batchID,
			Status:  status,
		},
	}
}
