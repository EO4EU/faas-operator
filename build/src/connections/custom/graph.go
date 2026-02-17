package custom

import (
	"context"
	// "eo4eu.eu/faas-operator/src/connections/local"
	// "eo4eu.eu/faas-operator/src/connections/kube"
	"eo4eu.eu/faas-operator/src/config"
	"eo4eu.eu/faas-operator/src/utils"
)

type ResourceStatus struct {
	Idx     int
	Success bool
	Error   error
}

func NewResourceSuccess(idx int) ResourceStatus {
	return ResourceStatus{Idx: idx, Success: true, Error: nil}
}

func NewResourceFailure(idx int, err error) ResourceStatus {
	return ResourceStatus{Idx: idx, Success: false, Error: err}
}

// Function-local resource creator. While the ResourceManager is global and
// serves as a template for which resources to create, each function has
// its own transient ResourceGraphCreator which implements the logic
type ResourceGraphCreator struct {
	Graph         *config.ResourceGraph
	Logger        *utils.Logger
	StatusChannel chan ResourceStatus
	Creating      []int
	Completed     []int
	Created       []int
}

func NewResourceGraphCreator(
	graph *config.ResourceGraph,
	logger *utils.Logger,
	// options *config.ManifestOptions,
) *ResourceGraphCreator {
	return &ResourceGraphCreator{
		Graph:         graph,
		Logger:        logger,
		StatusChannel: make(chan ResourceStatus),
		Creating:      make([]int, 0),
		Completed:     make([]int, 0),
		Created:       make([]int, 0),
	}
}

func (creator *ResourceGraphCreator) AddCreating(idx int) {
	creator.Creating = append(creator.Creating, idx)
}

func (creator *ResourceGraphCreator) AddCompleted(idx int) {
	creator.Completed = append(creator.Completed, idx)
}

func (creator *ResourceGraphCreator) AddCreated(idx int) {
	creator.Created = append(creator.Created, idx)
}

func (creator *ResourceGraphCreator) ShouldCreate(
	ctx context.Context,
	idx int,
	resource *config.Resource,
) bool {
	// If the resource is being created or has been created/failed, we don't do anything
	if utils.IntIsIn(idx, creator.Creating) || utils.IntIsIn(idx, creator.Completed) {
		return false
	}

	for _, depIdx := range resource.Deps {
		// All dependencies must be created before attempting to create the resource
		if !utils.IntIsIn(depIdx, creator.Completed) {
			return false
		}
	}

	return true
}

// Try and create a resource, sending either a success or a failure to the status channel
// upon completion. Since no resource is optional, a single failure means the entire
// creation process has failed, so we immediately cancel the context to tell running
// goroutines to stop
func (creator *ResourceGraphCreator) CreateResource(
	ctx context.Context,
	cancel context.CancelFunc,
	idx int,
	resource *config.Resource,
) {
	// Without this, some resources may be created twice
	creator.AddCreating(idx)
	select {
	case <-ctx.Done():
		// If some other resource fails to be created, all subsequent resources fail too
		// We want to return exactly one status to the channel in ALL cases!
		creator.Logger.Fail("Skipping creation of \"%s\"", resource.Name)
		// We use a nil error here because the "real" error is somewhere upstream and will
		// have already been captured by the channel
		creator.StatusChannel <- NewResourceFailure(idx, nil)
	default:
		creator.Logger.Info("Creating \"%s\"...", resource.Name)
		if err := resource.Create(ctx); err != nil {
			creator.Logger.Fail("Failed to create \"%s\": %s", resource.Name, err.Error())
			cancel() // Cancel the context so that all downstream resources can stop getting created
			creator.StatusChannel <- NewResourceFailure(idx, err)
		} else {
			creator.AddCreated(idx)
			creator.StatusChannel <- NewResourceSuccess(idx)
		}
	}
}

// Create all resources concurrently. Each resource waits for its dependencies
// to be created first. There are guaranteed to be resources with no dependencies
// because we make sure the resource graph is acyclic
func (creator *ResourceGraphCreator) Create(outerCtx context.Context) error {
	defer close(creator.StatusChannel)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var err error
	// Each iteration in this outer loop is meant to be the creation
	// of a single resource, just not necessarily in order
	for i := 0; i < len(creator.Graph.Resources); i += 1 {
		select {
		// Something outside this graph has failed, so we immediately cancel
		case <-outerCtx.Done():
			cancel()
			// We called cancel and now all resources will return a failure
			// We still want to go through "creating" them (each create action
			// will just immediately see the context is canceled and return a failure)
			// We continue normally though: We definitely don't want to ever
			// skip an iteration in this loop!
			// NOTE: It's ok to call cancel even though we deferred cancel() above,
			// because it's idempotent: https://pkg.go.dev/context#CancelFunc
		default:
			// Do nothing
		}

		// With each iteration, all resources are checked.
		// If there are any that can be created (and their creation hasn't
		// already begun/finished), we begin creating them in a
		// separate goroutine
		for idx, resource := range creator.Graph.Resources {
			if creator.ShouldCreate(ctx, idx, &resource) {
				go creator.CreateResource(ctx, cancel, idx, &resource)
			}
		}

		// This is where we wait for the resources to be created
		// One iteration for each resource!
		status := <-creator.StatusChannel
		if status.Success {
			creator.Logger.Info(
				"Successfully created \"%s\"",
				creator.Graph.Resources[status.Idx].Name)
		} else if status.Error != nil {
			err = status.Error
		}
		creator.AddCompleted(status.Idx)
	}

	return err
}

// func (manager *ResourceManager) Create(funcID *config.FuncID) error {
//     creator := manager.NewCreator(funcID)
//     if err := creator.CreateAll(); err != nil {
//         // We only delete the resources that have been created
//         if deleteErr := manager.DeletePartial(funcID, creator.Created); deleteErr != nil {
//             manager.Logger.Warn(
//                 "Failed to delete partially created function \"%s\": %s",
//                 funcID.ToString(),
//                 deleteErr.Error())
//         }
//         return err
//     }
//     return nil
// }
//
// type ResourceDeleter struct {
//     Graph   *ResourceGraph
//     FuncID  *config.FuncID
//     Logger  *utils.Logger
//     Indices []int
//     Deleted []int
// }
//
// func NewResourceDeleter(
//     graph *ResourceGraph,
//     funcID *config.FuncID,
//     logger *utils.Logger,
//     createdIndices []int,
// ) *ResourceDeleter {
//     return &ResourceDeleter{
//         Graph: graph,
//         FuncID: funcID,
//         Logger: logger,
//         Indices: createdIndices,
//         Deleted: make([]int, 0),
//     }
// }
//
// // Assumes all indices in the graph were created
// func NewFullResourceDeleter(
//     graph *ResourceGraph,
//     funcID *config.FuncID,
//     logger *utils.Logger,
// ) *ResourceDeleter {
//     createdIndices := make([]int, len(graph))
//     for idx, _ := range createdIndices {
//         createdIndices[idx] = idx
//     }
//
//     return NewResourceDeleter(graph, funcID, logger, createdIndices)
// }
//
// func (manager *ResourceManager) NewDeleter(
//     graph *ResourceGraph,
//     funcID *config.FuncID,
//     createdIndices []int,
// ) *ResourceDeleter {
//     return &ResourceDeleter{
//         Graph: graph
//         FuncID: funcID,
//         Logger: manager.Logger,
//         Indices: createdIndices,
//         Deleted: make([]int, 0),
//     }
// }
//
// // func (deleter *ResourceDeleter) SomethingDependsOn(idx int) bool {
// //     // We only check the resources we care about deleting
// //     for _, idx := range deleter.Indices {
// //         if utils.IntIsIn(idx, deleter.Manager.Resources[idx].Deps) {
// //             return true
// //         }
// //     }
// //     return false
// // }
//
// // Return the longest possible path from this resource to a root resource
// func (deleter *ResourceDeleter) GetDepth(idx, depth int) int {
//     resource := deleter.Graph.Resources[idx]
//     delta := 0
//     for _, depIdx := range resource.Deps {
//         if !utils.IntIsIn(otherIdx, deleter.Indices) {
//             continue
//         }
//         depDepth := deleter.GetDepth(depIdx, 1)
//         if depDepth > delta {
//             delta = depDepth
//         }
//     }
//     return depth + delta
// }
//
// // Fulfills sort.Interface from the standard library
// // type DepthSorter struct {
// //     indices []int
// //     depths []int
// // }
// //
// // func (sorter *DepthSorter) Len() int {
// //     return len(sorter.indices)
// // }
// //
// // func (sorter *DepthSorter) Less(i, j int) bool {
// //     return sorter.depths[i] < sorter.depths[j]
// // }
// //
// // func (sorter *DepthSorter) Swap(i, j) {
// //     tempIndex = sorter.indices[i]
// //     sorter.indices[i] = sorter.indices[j]
// //     sorter.indices[j] = tempIndex
// //
// //     tempDepth = sorter.depths[i]
// //     sorter.depths[i] = sorter.depths[j]
// //     sorter.depths[j] = tempDepth
// // }
// //
// // func (deleter *ResourceDeleter) GetSorter() *DepthSorter {
// //     depths := make([]int, len(deleter.Indices))
// //     for i, idx := range deleter.Indices {
// //         depths[i] = deleter.GetDepth(idx, 0)
// //     }
// //
// //     return &DepthSorter{
// //         indices: deleter.Indices,
// //         depths: depths,
// //     }
// // }
//
// // Inverse "topological" sort on the resource graph
// // This is not a real topological sort, we just want to
// // make sure resources are deleted in reverse order: First
// // we delete a resource and then the ones it depended on
// func (deleter *ResourceDeleter) SortedIndices() []int {
//     indices := slices.Clone(deleter.Indices)
//     depths := make([]int, len(deleter.Indices))
//     for i, idx := range deleter.Indices {
//         depths[i] = deleter.GetDepth(idx, 0)
//     }
//
//     slices.SortFunc(indices, func(i, j int) int {
//         return depths[i] - depths[j]
//     })
//     return indices
// }
//
// // As opposed to resource creation, resource deletion happens serially because
// // most resources are expected to be deleted very quickly. The only actual kubernetes
// // resource deletion happens when we delete the namespace, which should be the last
// // step in the deletion process anyway. All other resource Delete methods simply
// // delete the associated local database entries
// // Additionally, if the operator is set up to work within the EO4EU cluster(s),
// // not even the namespaces get deleted because that is handled by the provision service
// func (deleter *ResourceDeleter) DeleteAll() error {
//     ctx := context.TODO()
//     var finalErr error
//
//     for _, idx := range deleter.SortedIndices() {
//         resource := deleter.Graph.Resources[idx]
//         deleter.Logger.Info("Deleting \"%s\"...", resource.Name)
//
//         if err := resource.Delete(ctx, deleter.FuncID); err != nil {
//             deleter.Logger.Warn(
//                 "Failed to delete resource \"%s\": %s", resource.Name, err.Error())
//             finalErr = err
//         } else {
//             deleter.Logger.Info("Successfully deleted \"%s\"", resource.Name)
//         }
//     }
//
//     return finalErr
// }
//
// func (manager *ResourceManager) DeletePartial(funcID *config.FuncID, createdIndices []int) error {
//     return manager.NewDeleter(funcID, createdIndices).DeleteAll()
// }
//
// // Delete function that has been successfully created in previous request
// // This means all resources are assumed to have been successfully created
// func (manager *ResourceManager) Delete(funcID *config.FuncID) error {
//     createdIndices := make([]int, len(manager.Resources))
//     for idx, _ := range manager.Resources {
//         createdIndices[idx] = idx
//     }
//
//     return manager.DeletePartial(funcID, createdIndices)
// }
//
//
