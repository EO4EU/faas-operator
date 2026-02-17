package connections

import (
	"context"
	"eo4eu.eu/faas-operator/src/config"
	"eo4eu.eu/faas-operator/src/connections/custom"
	"eo4eu.eu/faas-operator/src/connections/kube"
	"eo4eu.eu/faas-operator/src/connections/local"
	"eo4eu.eu/faas-operator/src/utils"
	"errors"
	"fmt"
)

// This struct holds all connections any part of the code may need
// This is the struct that creates all the k8s check functions because
// some need the KubeClient and others the DBConnection
// We want outside code to communicate with the connections modules
// only through a single instance of this struct
type Connections struct {
	Conn       *local.DBConnection
	Loader     *local.Loader
	KubeClient *kube.KubeClient
	Config     *config.Config
	Logger     *utils.Logger
}

func EstablishConnections() (*Connections, error) {
	cfg := config.GetInitialConfig()
	logger := cfg.NewDefaultLogger()
	logger.Info("Configuring %s version %s", cfg.Static.Name, cfg.Static.Version)
	if err := cfg.UpdateFromLocal(); err != nil {
		logger.Crit("Failed to update configuration: %s", err.Error())
		return nil, err
	}

	logger.Info("Connecting to %s database in %s...", cfg.Static.DBType, cfg.GetDBPath())
	conn, err := local.NewDBConnection(cfg)
	if err != nil {
		logger.Crit("Failed to connect to %s database: %s", cfg.Static.DBType, err.Error())
		return nil, err
	}
	if err := conn.Init(); err != nil {
		logger.Crit("Failed to initialize %s database: %s", cfg.Static.DBType, err.Error())
		return nil, err
	}

	// Now every logger we create from cfg.LoggerFactory will write to the database
	// as well as wherever else it was already sending logs to
	conn.StartStoringLogs(cfg)

	logger.Info("Connecting to Kubernetes API...")
	kubeClient, err := kube.NewKubeClientFromConfig(cfg)
	if err != nil {
		logger.Crit("Failed to connect to Kubernetes API: %w", err)
		return nil, err
	}

	return &Connections{
		Conn:       conn,
		Loader:     local.NewLoader(cfg),
		KubeClient: kubeClient,
		Config:     cfg,
		Logger:     logger,
	}, nil
}

func (conns *Connections) Close() {
	conns.Conn.DB.Close()
}

func (conns *Connections) NewResource(
	template *config.ResourceTemplate,
	options *config.ManifestOptions,
) (*config.Resource, error) {
	return custom.GetResource(
		conns.Conn, conns.Loader, conns.KubeClient, template, options)
	// switch (template.Kind) {
	// case "kube":
	//     return conns.KubeClient.GetResource(conns.Loader, template, options)
	// case "custom":
	//     return custom.GetResource(
	//         conns.Conn, conns.Loader, conns.KubeClient, template, options)
	// default:
	//     return nil, errors.New(fmt.Sprintf(
	//         "Invalid resource kind \"%s\"", template.Kind))
	// }
}

func (conns *Connections) Create(request *config.FullSubmitRequest) error {
	logger := conns.Config.NewFuncLogger(&request.ID)

	templateGraph, ok := conns.Config.Templates[request.Template]
	if !ok {
		return errors.New(fmt.Sprintf(
			"Could not find template \"%s\"", request.Template))
	}
	options := config.NewManifestOptions(conns.Config, request)

	resources := make([]config.Resource, len(templateGraph.Templates))
	for idx, template := range templateGraph.Templates {
		resource, err := conns.NewResource(&template, options)
		if err != nil {
			return err
		}
		resources[idx] = *resource
	}

	resourceGraph := config.NewResourceGraph(resources)
	creator := custom.NewResourceGraphCreator(resourceGraph, logger)

	ctx := context.Background()
	return creator.Create(ctx)
}

func (conns *Connections) UpdateStatus(funcID string, status string, logger *utils.Logger) error {
	if status != "deleting" {
		currentStatus, err := conns.Conn.GetFuncStatus(funcID)
		if err != nil {
			logger.Warn("Failed to get function status: %s", err.Error())
		} else if currentStatus == "failed" || currentStatus == "finished" {
			logger.Info("Function status is \"%s\", will not change it", currentStatus)
			return nil
		}
	}

	logger.Info("Setting function status to \"%s\"", status)
	if err := conns.Conn.UpdateFuncStatus(funcID, status); err != nil {
		logger.Fail(
			"Failed to update function status: %s", err.Error())
		return err
	}

	return nil
}

func (conns *Connections) UpdateMessage(funcID, message string, logger *utils.Logger) {
	if err := conns.Conn.UpdateFuncMessage(funcID, message); err != nil {
		logger.Warn("Failed to update function message: \"%s\"", err.Error())
	}
}

func (conns *Connections) SubmitInner(request *config.FullSubmitRequest) error {
	funcID := request.ID.ToString()
	logger := conns.Config.NewLoggerWithID(funcID)

	if err := conns.Conn.NewFuncEntry(funcID, request.NumOfJobs); err != nil {
		return errors.New(fmt.Sprintf(
			"Failed to create function entry: %s", err.Error()))
	}

	logger.Info("Assigning files to function...")
	if err := conns.Conn.InitFilesForFunc(funcID, request.Files.PathSpecs); err != nil {
		return errors.New(fmt.Sprintf(
			"Failed to assign files to function: %s", err.Error()))
	}

	logger.Info("Splitting files into batches...")
	groups := request.Files.Groups
	weights := request.Files.Weights
	numJobs := request.NumOfJobs
	mergeGroups := request.Files.MergeGroups
	err := conns.Conn.SplitFilesIntoBatches(funcID, groups, weights, numJobs, mergeGroups)
	if err != nil {
		return errors.New(fmt.Sprintf(
			"Failed to split the files into batches: %s", err.Error()))
	}

	if err := conns.Create(request); err != nil {
		return errors.New(fmt.Sprintf(
			"Failed to create function resources: %s", err.Error()))
	}

	return nil
}

func (conns *Connections) Submit(request *config.FullSubmitRequest) {
	logger := conns.Config.NewFuncLogger(&request.ID)
	funcID := request.ID.ToString()

	if err := conns.SubmitInner(request); err != nil {
		logger.Crit("Failed to submit function: %s", err.Error())
		conns.UpdateStatus(funcID, "failed", logger)
		conns.UpdateMessage(funcID, err.Error(), logger)
		// We delete the kubernetes resources but NOT the database entry,
		// because we want the next poll request to tell the proxy that
		// the function has failed
		conns.DeleteFuncNamespace(funcID, logger)
	} else {
		logger.Info("Function creation successful")
		conns.UpdateStatus(funcID, "running", logger)
	}
}

func (conns *Connections) DeleteFuncNamespace(funcID string, logger *utils.Logger) {
	namespace := conns.Config.FuncIDToNamespace(funcID)

	if !conns.KubeClient.NamespaceExists(namespace) {
		logger.Info("Namespace is already deleted")
	} else if conns.Config.Mode != "eo4eu" {
		logger.Info("Deleting namespace...")
		if err := conns.KubeClient.DeleteNamespace(namespace); err != nil {
			logger.Fail("Failed to delete namespace: %s", err.Error())
		}
	}
}

func (conns *Connections) DeleteFuncEntry(funcID string) {
	logger := conns.Config.NewLoggerWithID(funcID)
	conns.Conn.DeleteFuncEntry(funcID, logger)
}

func (conns *Connections) Cleanup(funcID string) {
	logger := conns.Config.NewLoggerWithID(funcID)
	conns.UpdateStatus(funcID, "deleting", logger)
	conns.DeleteFuncNamespace(funcID, logger)
	conns.DeleteFuncEntry(funcID)
}

func (conns *Connections) WriteRawLogRecord(recordBytes []byte) error {
	return conns.Conn.WriteLogFromJSON(recordBytes)
}

func (conns *Connections) RegisterBatchEnd(
	batchID int64,
	response []byte,
) error {
	funcID, err := conns.Conn.GetFuncIDForBatch(batchID)
	if err != nil {
		return err
	}
	logger := conns.Config.NewLoggerWithID(funcID)
	logger.Info("Will register end of batch %d", batchID)

	if err := conns.Conn.WriteResponse(batchID, response); err != nil {
		logger.Fail("Failed to write response to database: %s", err.Error())
		return err
	}

	// We check whether this batch is the last we needed for the function
	// to finish
	finished, total, err := conns.Conn.GetBatchStatsForFunc(funcID)
	if err != nil {
		logger.Fail("Failed to get func information: %s", err.Error())
		return err
	}

	if finished == total { // All batches have finished
		logger.Info("All batches have finished")
		// We also clean up the kubernetes resources
		defer conns.DeleteFuncNamespace(funcID, logger)

		if err := conns.UpdateStatus(funcID, "finished", logger); err != nil {
			return err
		}
	}

	return nil
}
