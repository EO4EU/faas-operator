package kube

import (
	"context"
	"eo4eu.eu/faas-operator/src/config"
	"fmt"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/restmapper"
	"strings"
)

type CustomResourceCreator struct {
	BaseKubeCreator
	Metadata *metav1.ObjectMeta
	GVR      *schema.GroupVersionResource
	Spec     *unstructured.Unstructured
}

func (creator *CustomResourceCreator) Create(ctx context.Context) error {
	_, err := creator.Client.Dynamic.
		Resource(*creator.GVR).
		Namespace(creator.Metadata.Namespace).
		Create(ctx, creator.Spec, metav1.CreateOptions{})

	if err != nil {
		return err
	}

	return creator.Retrier.Execute(
		ctx,
		fmt.Sprintf("Creating \"%s\"", creator.Metadata.Name),
		func(innerCtx context.Context) error {
			_, err := creator.Client.Dynamic.
				Resource(*creator.GVR).
				Namespace(creator.Metadata.Namespace).
				Get(ctx, creator.Metadata.Name, metav1.GetOptions{})
			return err
		})
}

func (creator *CustomResourceCreator) Meta() *config.CreatorMeta {
	return config.NewCreatorMeta(creator.Metadata.Name)
}

func (client *KubeClient) GetGVRFromTypeMeta(
	typeMeta *metav1.TypeMeta,
) (*schema.GroupVersionResource, error) {
	group, _, _ := strings.Cut(typeMeta.APIVersion, "/")
	groupKind := schema.GroupKind{
		Group: group,
		Kind:  typeMeta.Kind,
	}

	groupResources, err := restmapper.GetAPIGroupResources(client.Discovery)
	if err != nil {
		return nil, err
	}
	mapper := restmapper.NewDiscoveryRESTMapper(groupResources)

	preferredMapping, err := mapper.RESTMapping(groupKind)
	if err != nil {
		return nil, err
	}
	return &preferredMapping.Resource, nil
}

func (client *KubeClient) GetCustomResourceCreator(
	cfg *config.Config,
	manifest []byte,
) (*CustomResourceCreator, error) {
	typeMeta, err := GetTypeMetaFromManifest(manifest)
	if err != nil {
		return nil, err
	}
	objMeta, err := GetObjectMetaFromManifest(manifest)
	if err != nil {
		return nil, err
	}
	decoder := GetManifestDecoder(manifest)
	var spec unstructured.Unstructured
	if err := decoder.Decode(&spec); err != nil {
		return nil, err
	}

	groupVersionResource, err := client.GetGVRFromTypeMeta(typeMeta)
	if err != nil {
		return nil, err
	}

	return &CustomResourceCreator{
		BaseKubeCreator: client.GetBaseCreator(cfg, typeMeta.Kind),
		Metadata:        objMeta,
		GVR:             groupVersionResource,
		Spec:            &spec,
	}, nil
}
