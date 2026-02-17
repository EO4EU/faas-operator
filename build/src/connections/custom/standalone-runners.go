package custom

import (
	"context"
	"eo4eu.eu/faas-operator/src/config"
	"eo4eu.eu/faas-operator/src/connections/kube"
	"eo4eu.eu/faas-operator/src/connections/local"
	"errors"
	"fmt"
)

type StandaloneRunnersCreator struct {
	Conn       *local.DBConnection
	Loader     *local.Loader
	KubeClient *kube.KubeClient
	Options    *config.ManifestOptions
}

// The resource graphs held in ResourceManager.Templates are meant to be static and global,
// but each function needs a dynamic number of jobs. This resource creates a nested, dynamic
// resource graph with N jobs and N configMaps and delegates its Create and Delete logic
func (creator *StandaloneRunnersCreator) MakeGraph() (*config.ResourceGraph, error) {
	funcID := creator.Options.Func.ID.ToString()
	batchSpecs, err := creator.Conn.GetBatchSpecsForFunc(funcID)
	if err != nil {
		return nil, err
	}

	maxNumOfJobs := creator.Options.Config.MaxNumOfJobs
	// Paranoia: Making extra sure we don't create more jobs than allowed, even though
	// there exist several checks in other places
	if len(batchSpecs) > maxNumOfJobs {
		return nil, errors.New(fmt.Sprintf(
			"Cannot have %d jobs when maximum is %d", len(batchSpecs), maxNumOfJobs))
	}

	configMapTemplate, err := creator.Loader.LoadTemplate("runner-config.yaml.tmpl")
	if err != nil {
		return nil, err
	}
	jobTemplate, err := creator.Loader.LoadTemplate("runner.yaml.tmpl")
	if err != nil {
		return nil, err
	}

	// Multiplying by 2 because each job also requires a configmap
	resources := make([]config.Resource, len(batchSpecs)*2)
	for idx, batchSpec := range batchSpecs {
		configMapIdx := 2 * idx
		jobIdx := configMapIdx + 1

		batchOptions, err := creator.Options.WithBatch(&batchSpec, idx, true)
		if err != nil {
			return nil, err
		}

		configMapManifest, err := creator.Loader.ExecTemplate(configMapTemplate, batchOptions)
		if err != nil {
			return nil, err
		}
		configMapCreator, err := creator.KubeClient.GetCreator(batchOptions.Config, configMapManifest)
		if err != nil {
			return nil, err
		}
		resources[configMapIdx] = config.Resource{
			Creator: configMapCreator,
			Name:    fmt.Sprintf("runner-config-%d", idx),
			Deps:    []int{},
		}

		jobManifest, err := creator.Loader.ExecTemplate(jobTemplate, batchOptions)
		if err != nil {
			return nil, err
		}
		jobCreator, err := creator.KubeClient.GetCreator(batchOptions.Config, jobManifest)
		if err != nil {
			return nil, err
		}
		jobCreatorWithCheck := NewCreatorWithBatchCheck(
			jobCreator,
			creator.Conn,
			creator.Options.Config,
			batchOptions.Func.FuncID,
			batchOptions.Batch.ID,
			"ready")
		resources[jobIdx] = config.Resource{
			Creator: jobCreatorWithCheck,
			Name:    fmt.Sprintf("runner-%d", idx),
			Deps:    []int{configMapIdx}, // Each job depends on its configmap
		}
	}

	return config.NewResourceGraph(resources), nil
}

func (creator *StandaloneRunnersCreator) Create(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return errors.New("Context cancelled")
	default:
		graph, err := creator.MakeGraph()
		if err != nil {
			return errors.New(fmt.Sprintf(
				"Failed to make creator graph for StandaloneRunners create action: %s",
				err.Error()))
		}

		graphCreator := NewResourceGraphCreator(
			graph,
			creator.Options.Config.NewFuncLogger(&creator.Options.Func.ID))
		return graphCreator.Create(ctx)
	}
}

func (creator *StandaloneRunnersCreator) Meta() *config.CreatorMeta {
	return config.NewCreatorMeta(fmt.Sprintf(
		"runners-%s", creator.Options.Func.FuncID))
}

// We have no way of knowing whether the previous Create action for this funcID
// was partially successful. We just try to delete all creators, even if they were
// never created. This is probably fine...
// func (creator *StandaloneRunnerscreator) Delete(ctx context.Context, funcID *config.FuncID) error {
//     graph, err := creator.MakeGraph(funcID)
//     if err != nil {
//         return errors.New(fmt.Sprintf(
//             "Failed to make creator graph for StandaloneRunners delete action: %s",
//             err.Error()))
//     }
//
//     deleter := NewFullcreatorDeleter(graph, funcID, creator.Global.Logger)
//     return deleter.DeleteAll()
// }
