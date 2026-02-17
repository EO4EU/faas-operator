package kube

import (
	"context"
	"eo4eu.eu/faas-operator/src/config"
	"fmt"
	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/yaml"
)

type DeploymentCreator struct {
	BaseKubeCreator
	Spec *appsv1.Deployment
}

func (creator *DeploymentCreator) Create(ctx context.Context) error {
	_, err := creator.Client.Client.AppsV1().
		Deployments(creator.Spec.Namespace).
		Create(ctx, creator.Spec, metav1.CreateOptions{})
	if err != nil {
		return err
	}

	return creator.Retrier.Execute(
		ctx,
		fmt.Sprintf("Creating \"%s\"", creator.Spec.Name),
		func(innerCtx context.Context) error {
			_, err := creator.Client.Client.AppsV1().
				Deployments(creator.Spec.Namespace).
				Get(innerCtx, creator.Spec.Name, metav1.GetOptions{})
			return err
		})
}

func (creator *DeploymentCreator) Meta() *config.CreatorMeta {
	return config.NewCreatorMeta(creator.Spec.Name)
}

func (client *KubeClient) GetDeploymentCreator(cfg *config.Config, decoder *yaml.YAMLOrJSONDecoder) (*DeploymentCreator, error) {
	var spec appsv1.Deployment
	if err := decoder.Decode(&spec); err != nil {
		return nil, err
	}

	return &DeploymentCreator{
		BaseKubeCreator: client.GetBaseCreator(cfg, spec.Kind),
		Spec:            &spec,
	}, nil
}
