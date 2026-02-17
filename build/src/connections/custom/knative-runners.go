package custom

import (
	"context"
	"eo4eu.eu/faas-operator/src/config"
	"eo4eu.eu/faas-operator/src/connections/local"
	"errors"
	"fmt"
)

type KnativeRunnersCreator struct {
	Conn    *local.DBConnection
	Options *config.ManifestOptions
}

func (creator *KnativeRunnersCreator) MakeGraph() (*config.ResourceGraph, error) {
	funcID := creator.Options.Func.ID.ToString()
	batchSpecs, err := creator.Conn.GetBatchSpecsForFunc(funcID)
	if err != nil {
		return nil, errors.New(fmt.Sprintf(
			"Failed to get batch specs for function: %s", err.Error()))
	}
	logger := creator.Options.Config.NewLoggerWithID(funcID)
	logger.Info("Will create %d runners", len(batchSpecs))

	maxNumOfJobs := creator.Options.Config.MaxNumOfJobs
	// Paranoia: Making extra sure we don't create more jobs than allowed, even though
	// there exist several checks in other places
	if len(batchSpecs) > maxNumOfJobs {
		return nil, errors.New(fmt.Sprintf(
			"Cannot have %d jobs when maximum is %d", len(batchSpecs), maxNumOfJobs))
	}

	resources := make([]config.Resource, len(batchSpecs))
	for idx, batchSpec := range batchSpecs {
		// We set the "wrapped" argument to false here because the Knative JobSink
		// already wraps the event: {"data": event}
		batchOptions, err := creator.Options.WithBatch(&batchSpec, idx, false)
		if err != nil {
			return nil, errors.New(fmt.Sprintf(
				"Failed to get options for batch %d: %s", idx, err.Error()))
		}

		jobCreator := &JobSinkCreator{
			Client: creator.Options.Config.NewHTTPClient(),
			Source: "Operator",
			Event:  batchOptions.Batch.Event,
			Name: fmt.Sprintf(
				"%srunner%d%s",
				batchOptions.Func.Prefix,
				batchOptions.Batch.Num,
				batchOptions.Func.Postfix),
			URL: fmt.Sprintf(
				"http://job-sink.knative-eventing.svc.cluster.local/%s/%sjob-sink%s",
				batchOptions.Func.FullNamespace,
				batchOptions.Func.Prefix,
				batchOptions.Func.Postfix),
			ID: fmt.Sprintf("%d", batchOptions.Batch.ID),
		}
		jobCreatorWithCheck := NewCreatorWithBatchCheck(
			jobCreator,
			creator.Conn,
			creator.Options.Config,
			batchOptions.Func.FuncID,
			batchOptions.Batch.ID,
			"ready")

		resources[idx] = config.Resource{
			Creator: jobCreatorWithCheck,
			Name:    fmt.Sprintf("runner-%d", idx),
			Deps:    []int{},
		}
	}

	return config.NewResourceGraph(resources), nil
}

func (creator *KnativeRunnersCreator) Create(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return errors.New("Context cancelled")
	default:
		graph, err := creator.MakeGraph()
		if err != nil {
			return errors.New(fmt.Sprintf(
				"Failed to make creator graph for KnativeRunners create action: %s",
				err.Error()))
		}

		graphCreator := NewResourceGraphCreator(
			graph,
			creator.Options.Config.NewFuncLogger(&creator.Options.Func.ID))
		return graphCreator.Create(ctx)
	}
}

func (creator *KnativeRunnersCreator) Meta() *config.CreatorMeta {
	return config.NewCreatorMeta(fmt.Sprintf(
		"runners-%s", creator.Options.Func.FuncID))
}
