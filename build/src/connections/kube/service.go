package kube

import (
	"context"
	"eo4eu.eu/faas-operator/src/config"
	"fmt"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/yaml"
)

type ServiceCreator struct {
	BaseKubeCreator
	Spec *corev1.Service
}

func (creator *ServiceCreator) Create(ctx context.Context) error {
	_, err := creator.Client.Client.CoreV1().
		Services(creator.Spec.Namespace).
		Create(ctx, creator.Spec, metav1.CreateOptions{})
	if err != nil {
		return err
	}

	return creator.Retrier.Execute(
		ctx,
		fmt.Sprintf("Creating \"%s\"", creator.Spec.Name),
		func(innerCtx context.Context) error {
			_, err := creator.Client.Client.CoreV1().
				Services(creator.Spec.Namespace).
				Get(innerCtx, creator.Spec.Name, metav1.GetOptions{})
			return err
		})
}

func (creator *ServiceCreator) Meta() *config.CreatorMeta {
	return config.NewCreatorMeta(creator.Spec.Name)
}

func (client *KubeClient) GetServiceCreator(cfg *config.Config, decoder *yaml.YAMLOrJSONDecoder) (*ServiceCreator, error) {
	var spec corev1.Service
	if err := decoder.Decode(&spec); err != nil {
		return nil, err
	}

	return &ServiceCreator{
		BaseKubeCreator: client.GetBaseCreator(cfg, spec.Kind),
		Spec:            &spec,
	}, nil
}
