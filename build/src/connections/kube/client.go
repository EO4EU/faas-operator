package kube

import (
	"bytes"
	"context"
	"eo4eu.eu/faas-operator/src/config"
	"eo4eu.eu/faas-operator/src/connections/local"
	"eo4eu.eu/faas-operator/src/utils"
	"errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

func GetManifestDecoder(manifest []byte) *yaml.YAMLOrJSONDecoder {
	manifestBuffer := bytes.NewBuffer(manifest)
	return yaml.NewYAMLOrJSONDecoder(manifestBuffer, len(manifest))
}

func GetTypeMetaFromManifest(manifest []byte) (*metav1.TypeMeta, error) {
	var typeMeta metav1.TypeMeta
	decoder := GetManifestDecoder(manifest)
	err := decoder.Decode(&typeMeta)
	return &typeMeta, err
}

type KubeObjectMeta struct {
	Metadata metav1.ObjectMeta `json:"metadata"`
}

func GetObjectMetaFromManifest(manifest []byte) (*metav1.ObjectMeta, error) {
	var objMeta KubeObjectMeta
	decoder := GetManifestDecoder(manifest)
	if err := decoder.Decode(&objMeta); err != nil {
		return nil, err
	}

	return &objMeta.Metadata, nil
}

type KubeClient struct {
	Client    *kubernetes.Clientset
	Dynamic   *dynamic.DynamicClient
	Discovery *discovery.DiscoveryClient
}

func NewKubeClient(cfg *rest.Config) (*KubeClient, error) {
	client, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}

	dynamic, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}

	discovery, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		return nil, err
	}

	return &KubeClient{
		Client:    client,
		Dynamic:   dynamic,
		Discovery: discovery,
	}, nil
}

func NewInternalKubeClient() (*KubeClient, error) {
	config, err := rest.InClusterConfig()
	if err != nil {
		return nil, err
	}

	return NewKubeClient(config)
}

func NewRemoteKubeClient(kubeConfigPath string) (*KubeClient, error) {
	cfg, err := clientcmd.BuildConfigFromFlags("", kubeConfigPath)
	if err != nil {
		return nil, err
	}

	return NewKubeClient(cfg)
}

func NewKubeClientFromConfig(cfg *config.Config) (*KubeClient, error) {
	if cfg.KubeConfig == "" {
		return NewInternalKubeClient()
	} else {
		return NewRemoteKubeClient(cfg.KubeConfig)
	}
}

type BaseKubeCreator struct {
	Client  *KubeClient
	Retrier *utils.Retrier
}

func (client *KubeClient) GetBaseCreator(cfg *config.Config, kind string) BaseKubeCreator {
	return BaseKubeCreator{
		Client:  client,
		Retrier: cfg.GetRetrier(kind),
	}
}

func (client *KubeClient) GetCreator(cfg *config.Config, manifest []byte) (config.Creator, error) {
	typeMeta, err := GetTypeMetaFromManifest(manifest)
	if err != nil {
		return nil, err
	}

	decoder := GetManifestDecoder(manifest)
	switch typeMeta.Kind { // These methods are defined in their respective files
	case "Namespace":
		return client.GetNamespaceCreator(cfg, decoder)
	case "ConfigMap":
		return client.GetConfigMapCreator(cfg, decoder)
	case "Secret":
		return client.GetSecretCreator(cfg, decoder)
	case "NetworkPolicy":
		return client.GetNetworkPolicyCreator(cfg, decoder)
	case "Deployment":
		return client.GetDeploymentCreator(cfg, decoder)
	case "Job":
		return client.GetJobCreator(cfg, decoder)
	case "Service":
		return client.GetServiceCreator(cfg, decoder)
	case "RoleBinding":
		return client.GetRoleBindingCreator(cfg, decoder)
	default:
		// NOTE: We pass the manifest here instead of the decoder
		// because we need to parse it several times
		return client.GetCustomResourceCreator(cfg, manifest)
	}
}

func (client *KubeClient) GetResource(
	loader *local.Loader,
	template *config.ResourceTemplate,
	options *config.ManifestOptions,
) (*config.Resource, error) {
	manifestBytes, err := loader.LoadAndExecTemplate(template.Spec, options)
	if err != nil {
		return nil, err
	}

	creator, err := client.GetCreator(options.Config, manifestBytes)
	if err != nil {
		return nil, err
	}

	return &config.Resource{
		Creator: creator,
		Name:    creator.Meta().Name,
		Deps:    template.Deps,
	}, nil
}

func (client *KubeClient) NamespaceExists(name string) bool {
	_, err := client.Client.CoreV1().
		Namespaces().
		Get(context.TODO(), name, metav1.GetOptions{})

	return err == nil
}

func (client *KubeClient) DeleteNamespace(name string) error {
	// TODO: I don't know if this is good
	propagationPolicy := metav1.DeletePropagationForeground

	return client.Client.CoreV1().
		Namespaces().
		Delete(context.TODO(), name, metav1.DeleteOptions{
			PropagationPolicy: &propagationPolicy,
		})

	// NOTE: Perhaps we should be checking if the namespace is deleted here,
	// then again nothing depends on the deletion being completed
	// so we can probably just let kuberenetes do it whenever
}

func (client *KubeClient) AsConfigGetter(cfg *config.Config) (*config.NameGetter, error) {
	if cfg.Namespace == "" || (len(cfg.CfgMaps) <= 0 && len(cfg.Secrets) <= 0) {
		return nil, errors.New(
			"Insufficient metadata to know which kube objects to use for configuration")
	}

	cfgMapGetters := make([]config.Getter, len(cfg.CfgMaps))
	for idx, spec := range cfg.CfgMaps {
		cfgMapGetters[idx] = &ConfigMapGetter{
			Client:    client,
			Namespace: cfg.Namespace,
			Name:      spec.Name,
			Mount:     spec.Mount,
			isLoaded:  false,
			err:       nil,
		}
	}
	secretGetters := make([]config.Getter, len(cfg.Secrets))
	for idx, spec := range cfg.Secrets {
		secretGetters[idx] = &SecretGetter{
			Client:    client,
			Namespace: cfg.Namespace,
			Name:      spec.Name,
			Mount:     spec.Mount,
			isLoaded:  false,
			err:       nil,
		}
	}

	gettersByName := make(map[string]config.Getter)
	gettersByName[config.CFG_DIR] = &config.MultiGetter{Getters: cfgMapGetters}
	gettersByName[config.SCR_DIR] = &config.MultiGetter{Getters: secretGetters}

	return &config.NameGetter{Getters: gettersByName}, nil
}
