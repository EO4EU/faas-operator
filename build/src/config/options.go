package config

import (
	"crypto/sha256"
	"encoding/json"
	"eo4eu.eu/faas-operator/src/utils"
	"fmt"
)

type PathSpec struct {
	Path string         `json:"path"`
	Meta map[string]any `json:"meta"`
}

func NewPathSpecFromJSON(specBytes []byte) (*PathSpec, error) {
	var result PathSpec
	err := json.Unmarshal(specBytes, &result)
	return &result, err
}

func (spec *PathSpec) ToJSON() ([]byte, error) {
	return json.Marshal(spec)
}

func (spec *PathSpec) ToJSONString() (string, error) {
	specBytes, err := spec.ToJSON()
	if err != nil {
		return "", err
	}

	return string(specBytes), nil
}

type PayloadConfig struct {
	Function []byte `json:"function"`
	OutDir   string `json:"output_dir"`
	InDir    string `json:"input_dir"`
}

type S3Config struct {
	Region   string `json:"region_name"`
	Endpoint string `json:"endpoint_url"`
	KeyID    string `json:"aws_access_key_id"`
	KeyVal   string `json:"aws_secret_access_key"`
}

type FileConfig struct {
	PathSpecs   []PathSpec `json:"path_specs"`
	Weights     []float64  `json:"weights"`
	Groups      [][]string `json:"groups"`
	MergeGroups bool       `json:"merge_groups"`
}

type SubmitRequest struct {
	ID        FuncID        `json:"id"`
	S3        S3Config      `json:"s3"`
	Template  string        `json:"template"`
	Payload   PayloadConfig `json:"payload"`
	Files     FileConfig    `json:"files"`
	Deps      []string      `json:"dependencies"`
	NumOfJobs int           `json:"num_of_jobs"`
	S3OutDir  string        `json:"s3_output_dir"`
	Nightly   bool          `json:"nightly"`
}

type FullSubmitRequest struct {
	SubmitRequest
	RunKind string
	PkgKind string
}

func NewFullSubmitRequest(submitRequest *SubmitRequest, runKind string, pkgKind string) *FullSubmitRequest {
	return &FullSubmitRequest{
		SubmitRequest: *submitRequest,
		RunKind:       runKind,
		PkgKind:       pkgKind,
	}
}

type GatewayEvent struct {
	ValidFormats []string `json:"valid_formats"`
	ValidKeys    []string `json:"valid_keys"`
	OutPrefix    string   `json:"out_prefix"`
	Bucket       string   `json:"bucket"`
	Deps         []string `json:"deps"`
	ID           string   `json:"id"`
}

func NewGatewayEvent(
	cfg *Config,
	request *FullSubmitRequest,
) *GatewayEvent {
	var result GatewayEvent
	result.ValidFormats = cfg.ValidFileFormats

	result.ValidKeys = make([]string, len(request.Files.PathSpecs))
	for idx, pathSpec := range request.Files.PathSpecs {
		result.ValidKeys[idx] = pathSpec.Path
	}

	if request.S3OutDir != "" {
		result.OutPrefix = request.S3OutDir
	} else {
		result.OutPrefix = request.ID.OutPrefix()
	}
	result.Bucket = request.ID.Namespace
	result.Deps = request.Deps
	result.ID = request.ID.ToString()

	return &result
}

func NewGatewayEventString(cfg *Config, request *FullSubmitRequest) string {
	logger := cfg.NewFuncLogger(&request.ID)

	gatewayEvent := NewGatewayEvent(cfg, request)
	eventBytes, err := json.Marshal(gatewayEvent)
	if err != nil {
		logger.Warn("Failed to serialize gateway event: %s", err.Error())
		return "" // Somewhat bad, but I don't want to handle this error down the line
	}

	return string(eventBytes)
}

type BatchSpec struct {
	ID        int64        `json:"id"`
	PathSpecs [][]PathSpec `json:"path_specs"`
}

type FuncOptions struct {
	FullSubmitRequest
	Tags          map[string]string
	FuncID        string
	FullNamespace string
	GatewayEvent  string
	Prefix        string
	Postfix       string
	CommToken     string
	CommTokenHash string
}

type BatchOptions struct {
	BatchSpec
	Num   int
	Event string
}

type ManifestOptions struct {
	Config *Config
	Func   *FuncOptions
	Batch  *BatchOptions
}

func NewManifestOptions(
	cfg *Config,
	request *FullSubmitRequest,
) *ManifestOptions {
	tags := make(map[string]string)
	for key, val := range cfg.Tags {
		// Optional flag for testing: This will use the latest image of every component
		if request.Nightly {
			tags[key] = "latest"
		} else {
			tags[key] = val
		}
	}

	// By default, we use the "aws" settings
	// On aws, we want each function to have its own namespace, which gets deleted
	// after the function runs
	fullNamespace := cfg.FuncIDToNamespace(request.ID.ToString())
	prefix := "faas-" // Let's just keep this prefix on at all times for now
	// If each function has its own namespace, we don't need to distinguish
	// between the resources of different functions
	postfix := ""
	if cfg.ClusterType == "eo4eu" {
		// In the eo4eu cluster, we want all functions of a workflow to be in the
		// same namespace, and we do not delete it because it's managed by the
		// provision service
		fullNamespace = request.ID.Namespace
		// All workflow functions are in the same namespace, thus we need to
		// distinguish between their resources by giving them different names
		postfix = fmt.Sprintf("-%s", request.ID.Occurence)
	}

	commToken := utils.GenerateRandomString(cfg.CommTokenLength)
	commTokenHash := sha256.Sum256([]byte(commToken))

	result := ManifestOptions{
		Config: cfg,
		Func: &FuncOptions{
			FullSubmitRequest: *request,
			Tags:              tags,
			FuncID:            request.ID.ToString(),
			FullNamespace:     fullNamespace,
			Prefix:            prefix,
			Postfix:           postfix,
			GatewayEvent:      NewGatewayEventString(cfg, request),
			CommToken:         utils.StringToB64String(commToken),
			CommTokenHash:     utils.StringToB64String(string(commTokenHash[:])),
		},
		// We leave batch empty because we don't know anything about batches
		// at this point
		// The Batch field should be filled by the kube.Creator creating the
		// jobs
	}

	result.Func.S3.Region = utils.StringToB64String(result.Func.S3.Region)
	result.Func.S3.Endpoint = utils.StringToB64String(result.Func.S3.Endpoint)
	result.Func.S3.KeyID = utils.StringToB64String(result.Func.S3.KeyID)
	result.Func.S3.KeyVal = utils.StringToB64String(result.Func.S3.KeyVal)

	return &result
}

type RunnerEvent struct {
	FuncID            string        `json:"func_id"`
	BatchID           int64         `json:"batch_id"`
	BatchNum          int           `json:"batch_num"`
	GatewayURL        string        `json:"gateway_url"`
	Payload           PayloadConfig `json:"payload"`
	Files             [][]PathSpec  `json:"files"`
	HTTPRetries       int           `json:"http_retries"`
	HTTPInterval      int           `json:"http_interval"`
	LoggingRetries    int           `json:"logging_retries"`
	LoggingBatchSize  int           `json:"logging_batch_size"`
	LoggingTimeFormat string        `json:"logging_time_format"`
}

type RunnerEventWrapper struct {
	Data RunnerEvent `json:"data"`
}

func NewRunnerEvent(
	options *ManifestOptions,
	batchSpec *BatchSpec,
	batchNum int,
) *RunnerEvent {
	return &RunnerEvent{
		FuncID:   options.Func.FuncID,
		BatchID:  batchSpec.ID,
		BatchNum: batchNum,
		GatewayURL: fmt.Sprintf(
			"http://%sgateway-service%s.%s.svc.cluster.local:80",
			options.Func.Prefix,
			options.Func.Postfix,
			options.Func.FullNamespace),
		Payload:           options.Func.Payload,
		Files:             batchSpec.PathSpecs,
		HTTPRetries:       options.Config.HTTPRetries,
		HTTPInterval:      options.Config.HTTPInterval,
		LoggingRetries:    options.Config.HTTPRetries,
		LoggingBatchSize:  options.Config.LoggingBatchSize,
		LoggingTimeFormat: options.Config.LoggingTimeFormat,
	}
}

func NewRunnerEventString(
	options *ManifestOptions,
	batchSpec *BatchSpec,
	batchNum int,
	wrapped bool,
) (string, error) {
	runnerEvent := NewRunnerEvent(options, batchSpec, batchNum)

	// Wrapping it around the "data" field because that's what
	// Knative JobSinks do. If we don't use JobSinks, we have
	// to set wrapped to true and do it ourselves because the
	// runner expects it
	if wrapped {
		wrappedEvent := RunnerEventWrapper{Data: *runnerEvent}
		eventBytes, err := json.Marshal(wrappedEvent)
		if err != nil {
			return "", err
		}
		return string(eventBytes), nil
	}

	eventBytes, err := json.Marshal(runnerEvent)
	if err != nil {
		return "", err
	}
	return string(eventBytes), nil
}

func (options *ManifestOptions) WithBatch(batchSpec *BatchSpec, num int, wrapped bool) (*ManifestOptions, error) {
	runnerEventString, err := NewRunnerEventString(options, batchSpec, num, wrapped)
	if err != nil {
		return nil, err
	}

	batchOptions := &BatchOptions{
		BatchSpec: *batchSpec,
		Num:       num,
		Event:     runnerEventString,
	}

	return &ManifestOptions{
		Config: options.Config,
		Func:   options.Func,
		Batch:  batchOptions,
	}, nil
}
