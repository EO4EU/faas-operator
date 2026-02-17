package config

import (
	"encoding/json"
	"eo4eu.eu/faas-operator/src/utils"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sync"
)

const (
	FAAS_OUT_PREFIX = "faas_output"
	CFG_DIR         = "config"
	SCR_DIR         = "secret"
)

type FuncID struct {
	Namespace string
	Occurence int
}

func (funcID *FuncID) ToString() string {
	if funcID.Occurence < 0 {
		return funcID.Namespace
	} else {
		return fmt.Sprintf("%s-%d", funcID.Namespace, funcID.Occurence)
	}
}

func (funcID *FuncID) OutPrefix() string {
	if funcID.Occurence < 0 {
		return FAAS_OUT_PREFIX
	} else {
		return fmt.Sprintf("%s_%d", FAAS_OUT_PREFIX, funcID.Occurence)
	}
}

type MountSpec struct {
	Name  string `json:"name"`
	Mount string `json:"mount"`
}

type PingPolicy struct {
	Timeout int `json:"timeout"`
	Retries int `json:"retries"`
}

// We create a GLOBAL config object from this struct
// and everyone keeps a pointer to it
type Config struct {
	Static                Manifest
	Namespace             string
	FuncNamespacePrefix   string
	CfgMaps               []MountSpec
	Secrets               []MountSpec
	updateMux             sync.Mutex
	isUpdating            bool // If true, new submit requests will be blocked until the update can be done
	UpdateTimeout         int
	UpdateRetries         int
	URL                   string // URL of the FaaS-Operator service
	Tags                  map[string]string
	Mode                  string // "knative" or "standalone"
	Debug                 bool
	MountDir              string // The mount point of the PVC
	Environment           string // "dev" or "prod"
	ClusterType           string // "aws" or "eo4eu"
	HTTPRetries           int
	HTTPInterval          int
	MaxNumOfJobs          int // Maximum number of jobs for each function
	LabelPrefix           string
	AdminTokenHash        []byte
	CommTokenLength       int
	FaaSRegistryURL       string
	ImageRegistryURL      string // URL of OCI image registry
	FaaSRegistryPath      string // subpath of FaaS OCI image registry
	ImagePullSecretName   string
	RancherProjectID      string // The rancher project ID to put namespaces into
	DockerConfigJSON      string
	KubeConfig            string // Path to kubeconfig: ONLY for local testing!
	KubePingPolicies      map[string](*PingPolicy)
	KubePingPolicyDefault *PingPolicy
	KubePingCallbackLevel int // Log level for some kubernetes API requests
	KubePingCallbackStep  int // Every <step> API requests, a message is logged
	TemplateLeftDelim     string
	TemplateRightDelim    string
	Templates             map[string]TemplateGraph // Different templates for deploying multiple k8s resources
	ValidFileFormats      []string                 // list containing the valid MIME types for output files
	DBTimeFormat          string
	LoggingID             string
	LoggingSource         string
	LoggingLevel          int
	LoggingFormatter      string // "json" or "console"
	LoggingTimeFormat     string
	LoggingBatchSize      int
	LoggerFactory         *utils.LoggerFactory
}

func GetInitialConfig() *Config {
	defaultTags := make(map[string]string)
	defaultTags["gateway"] = "latest"
	defaultTags["runner"] = "latest"

	result := &Config{
		Static:                GetManifest(),
		Namespace:             "",
		FuncNamespacePrefix:   "eo4eu-wf-",
		isUpdating:            false,
		UpdateTimeout:         2,
		UpdateRetries:         150,
		URL:                   "",
		Tags:                  defaultTags,
		Mode:                  "knative",
		Debug:                 false,
		MountDir:              "/mnt/storage",
		Environment:           "dev",
		ClusterType:           "aws",
		HTTPRetries:           5,
		HTTPInterval:          2,
		MaxNumOfJobs:          10,
		LabelPrefix:           "eo4eu.faas",
		AdminTokenHash:        []byte(""),
		CommTokenLength:       64,
		ImageRegistryURL:      "registry.apps.eo4eu.eu",
		FaaSRegistryPath:      "eo4eu/eo4eu-faas",
		ImagePullSecretName:   "faas-image-pull",
		RancherProjectID:      "",
		DockerConfigJSON:      "",
		KubeConfig:            "",
		KubePingPolicies:      make(map[string](*PingPolicy)),
		KubePingPolicyDefault: &PingPolicy{Retries: 30, Timeout: 2},
		KubePingCallbackLevel: 0,
		KubePingCallbackStep:  10,
		TemplateLeftDelim:     "<",
		TemplateRightDelim:    ">",
		Templates:             make(map[string]TemplateGraph),
		ValidFileFormats: []string{
			"application/x-netcdf", // Not sure if these two
			"application/x-hdf",    // should be allowed
			"application/json",
			"image/jpeg",
			"image/tiff",
			"image/png",
			"text/plain",
			"text/csv",
		},
		DBTimeFormat:      "2006-01-02T15:04:05.000000",
		LoggingID:         "",
		LoggingSource:     "Operator",
		LoggingLevel:      0,
		LoggingFormatter:  "console",
		LoggingBatchSize:  5,
		LoggingTimeFormat: "2006-01-02T15:04:05.000000",
	}

	result.CfgMaps = []MountSpec{
		MountSpec{Name: "faas-operator-config", Mount: ""},
	}
	result.Secrets = []MountSpec{
		MountSpec{Name: result.ImagePullSecretName, Mount: "image_pull"},
		MountSpec{Name: "faas-operator-admin", Mount: "admin"},
	}
	result.FaaSRegistryURL = path.Join(result.ImageRegistryURL, result.FaaSRegistryPath)

	return result.UpdateDefaultLoggerFactory()
}

func (config *Config) IsUpdating() bool {
	config.updateMux.Lock()
	defer config.updateMux.Unlock()
	return config.isUpdating
}

func (config *Config) SetUpdating(status bool) {
	config.updateMux.Lock()
	defer config.updateMux.Unlock()
	config.isUpdating = status
}

func (config *Config) FuncIDToNamespace(funcIDString string) string {
	return fmt.Sprintf("%s%s", config.FuncNamespacePrefix, funcIDString)
}

func (config *Config) UpdateMetadata(reader *ConfigReader) {
	config.Namespace = reader.GetStringOr(config.Namespace, CFG_DIR, "namespace")
	var cfgMaps []MountSpec
	if err := reader.GetJSON(&cfgMaps, CFG_DIR, "configmaps"); err == nil {
		config.CfgMaps = cfgMaps
	}
	var secrets []MountSpec
	if err := reader.GetJSON(&secrets, CFG_DIR, "secrets"); err == nil {
		config.Secrets = secrets
	}
}

func (config *Config) UpdateSecrets(reader *ConfigReader) {
	adminTokenHash, err := reader.GetString(SCR_DIR, "admin", "hash")
	if err == nil {
		config.AdminTokenHash = []byte(adminTokenHash)
	}

	dockerConfigJSON, err := reader.GetString(
		SCR_DIR, "image_pull", ".dockerconfigjson")
	if err == nil {
		config.DockerConfigJSON = utils.StringToB64String(dockerConfigJSON)
	}
}

func (config *Config) UpdateTags(reader *ConfigReader) {
	var tags map[string]string
	if err := reader.GetJSON(&tags, CFG_DIR, "tags"); err == nil {
		config.Tags = tags
	}
}

func (config *Config) UpdateDefaultLoggerFactory() *Config {
	defaultSink := utils.NewRawLogSink().AddWriter(os.Stderr)
	defaultSink.SetFilter(utils.LogFilterFactory{}.Level(config.LoggingLevel))
	switch config.LoggingFormatter {
	case "json":
		formatter := utils.NewJSONLogFormatter(config.LoggingTimeFormat)
		defaultSink.SetFormatter(formatter)
	default:
		formatter := utils.DefaultConsoleLogFormatter()
		formatter.TimeFormat = config.LoggingTimeFormat
		defaultSink.SetFormatter(formatter)
	}
	config.LoggerFactory = utils.NewLoggerFactory().AddSink(defaultSink)

	return config
}

func (config *Config) UpdatePingPolicies(reader *ConfigReader) {
	var defaultPingPolicy PingPolicy
	if err := reader.GetJSON(&defaultPingPolicy, CFG_DIR, "kube_ping_policy_default"); err == nil {
		config.KubePingPolicyDefault = &defaultPingPolicy
	}

	var pingPolicies map[string](*PingPolicy)
	if err := reader.GetJSON(&pingPolicies, CFG_DIR, "kube_ping_policies"); err == nil {
		for _, policy := range pingPolicies {
			if policy.Timeout <= 0 {
				policy.Timeout = config.KubePingPolicyDefault.Timeout
			}
			if policy.Retries <= 0 {
				policy.Retries = config.KubePingPolicyDefault.Retries
			}
		}
	}
	config.KubePingPolicies = pingPolicies
}

func (config *Config) UpdateTemplates(reader *ConfigReader) error {
	var resources map[string]([]ResourceSpec)
	if err := reader.GetJSON(&resources, CFG_DIR, "templates"); err != nil {
		// Default templates are empty, so the user must provide some; we cannot
		// silently ignore a missing or improper field here
		return err
	}

	for key, resourceSpecs := range resources {
		templateGraph, err := NewTemplateGraphFromSpecs(resourceSpecs)
		if err != nil {
			return err
		}
		config.Templates[key] = *templateGraph
	}
	return nil
}

func (config *Config) UpdateValidFileFormats(reader *ConfigReader) error {
	validFileFormatsString, err := reader.GetString(CFG_DIR, "valid_file_formats")
	if err != nil {
		// Absence of this field implies whoever deploys this wants to use the
		// default, so we don't return an error here
		return nil
	}

	// Incorrect configuration, however, is an error
	var validFileFormats []string
	if err := json.Unmarshal([]byte(validFileFormatsString), &validFileFormats); err != nil {
		return err
	}

	config.ValidFileFormats = validFileFormats
	return nil
}

func (config *Config) Update(reader *ConfigReader) error {
	config.UpdateMetadata(reader)
	config.UpdateTags(reader)
	config.UpdateSecrets(reader)
	config.Namespace = reader.GetStringOr(config.Namespace, CFG_DIR, "namespace")
	config.UpdateTimeout = reader.GetIntOr(config.UpdateTimeout, CFG_DIR, "update_timeout")
	config.UpdateRetries = reader.GetIntOr(config.UpdateRetries, CFG_DIR, "update_retries")
	config.URL = reader.GetStringOr(config.URL, CFG_DIR, "url")
	config.Mode = reader.GetStringOr(config.Mode, CFG_DIR, "mode")
	config.Debug = reader.GetBoolOr(config.Debug, CFG_DIR, "debug")
	config.MountDir = reader.GetStringOr(config.MountDir, CFG_DIR, "mount_dir")
	config.Environment = reader.GetStringOr(config.Environment, CFG_DIR, "environment")
	config.ClusterType = reader.GetStringOr(config.ClusterType, CFG_DIR, "cluster_type")
	config.HTTPRetries = reader.GetIntOr(config.HTTPRetries, CFG_DIR, "http_retries")
	config.HTTPInterval = reader.GetIntOr(config.HTTPInterval, CFG_DIR, "http_interval")
	config.MaxNumOfJobs = reader.GetIntOr(config.MaxNumOfJobs, CFG_DIR, "max_num_of_jobs")
	config.LabelPrefix = reader.GetStringOr(config.LabelPrefix, CFG_DIR, "label_prefix")
	config.CommTokenLength = reader.GetIntOr(config.CommTokenLength, CFG_DIR, "comm_token_length")
	config.ImageRegistryURL = reader.GetStringOr(config.ImageRegistryURL, CFG_DIR, "image_registry_url")
	config.FaaSRegistryPath = reader.GetStringOr(config.FaaSRegistryPath, CFG_DIR, "faas_registry_path")
	config.FaaSRegistryURL = path.Join(config.ImageRegistryURL, config.FaaSRegistryPath)
	config.ImagePullSecretName = reader.GetStringOr(
		config.ImagePullSecretName, CFG_DIR, "image_pull_secret_name")
	config.FuncNamespacePrefix = reader.GetStringOr(
		config.FuncNamespacePrefix, CFG_DIR, "func_namespace_prefix")

	config.KubeConfig = reader.GetStringOr(config.KubeConfig, CFG_DIR, "kubeconfig")
	config.UpdatePingPolicies(reader)

	config.KubePingCallbackLevel = reader.GetIntOr(
		config.KubePingCallbackLevel, CFG_DIR, "kube_retry_callback_level")
	config.KubePingCallbackStep = reader.GetIntOr(
		config.KubePingCallbackStep, CFG_DIR, "kube_retry_callback_step")

	config.TemplateLeftDelim = reader.GetStringOr(config.TemplateLeftDelim, CFG_DIR, "template_left_delim")
	config.TemplateRightDelim = reader.GetStringOr(config.TemplateRightDelim, CFG_DIR, "template_right_delim")

	config.DBTimeFormat = reader.GetStringOr(config.DBTimeFormat, CFG_DIR, "database_time_format")
	config.LoggingID = reader.GetStringOr(config.LoggingID, CFG_DIR, "logging_id")
	config.LoggingSource = reader.GetStringOr(config.LoggingSource, CFG_DIR, "logging_source")
	config.LoggingLevel = reader.GetIntOr(config.LoggingLevel, CFG_DIR, "logging_level")
	config.LoggingFormatter = reader.GetStringOr(config.LoggingFormatter, CFG_DIR, "logging_formatter")
	config.LoggingTimeFormat = reader.GetStringOr(config.LoggingTimeFormat, CFG_DIR, "logging_time_format")
	config.LoggingBatchSize = reader.GetIntOr(config.LoggingBatchSize, CFG_DIR, "logging_batch_size")

	if err := config.UpdateTemplates(reader); err != nil {
		return err
	}
	if err := config.UpdateValidFileFormats(reader); err != nil {
		return err
	}

	config.UpdateDefaultLoggerFactory()

	return nil
}

func (config *Config) UpdateFromLocal() error {
	getter := NewMultiGetter()
	getter.AddGetter(NewEnvGetter())
	getter.AddGetter(NewFileGetter(config.Static.ConfigRoot))

	reader := NewConfigReader(getter)
	return config.Update(reader)
}

func (config *Config) GetDBPath() string {
	return filepath.Join(config.MountDir, config.Static.DBPath)
}

func (config *Config) GetManifestDir() string {
	return filepath.Join(config.MountDir, config.Static.ManifestDir)
}

func (config *Config) NewDefaultLogger() *utils.Logger {
	return config.LoggerFactory.NewLogger(config.LoggingID, config.LoggingSource)
}

func (config *Config) NewLoggerWithID(funcID string) *utils.Logger {
	return config.LoggerFactory.NewLogger(funcID, config.LoggingSource)
}

func (config *Config) NewFuncLogger(funcID *FuncID) *utils.Logger {
	return config.NewLoggerWithID(funcID.ToString())
}

func (config *Config) NewHTTPClient() *utils.HTTPClient {
	return &utils.HTTPClient{
		Client:   &http.Client{},
		Retries:  config.HTTPRetries,
		Interval: config.HTTPInterval,
	}
}

//
// func (config *Config) GetImageURL(imageName string) string {
//     return fmt.Sprintf("%s/%s:%s", config.ImageRegistryURL, imageName, config.Tag)
// }

func (config *Config) GetRetrier(kind string) *utils.Retrier {
	pingPolicy := config.KubePingPolicyDefault
	if thisPingPolicy, ok := config.KubePingPolicies[kind]; ok {
		pingPolicy = thisPingPolicy
	}

	return utils.NewDefaultRetrier(
		pingPolicy.Timeout,
		pingPolicy.Retries,
		config.KubePingCallbackLevel,
		config.KubePingCallbackStep,
		config.NewDefaultLogger(),
	)
}
