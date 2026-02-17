package kube

import (
	"context"
	"eo4eu.eu/faas-operator/src/config"
	"fmt"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/yaml"
)

type SecretCreator struct {
	BaseKubeCreator
	Spec *corev1.Secret
}

func (creator *SecretCreator) Create(ctx context.Context) error {
	_, err := creator.Client.Client.CoreV1().
		Secrets(creator.Spec.Namespace).
		Create(ctx, creator.Spec, metav1.CreateOptions{})
	if err != nil {
		return err
	}

	return creator.Retrier.Execute(
		ctx,
		fmt.Sprintf("Creating \"%s\"", creator.Spec.Name),
		func(innerCtx context.Context) error {
			_, err := creator.Client.Client.CoreV1().
				Secrets(creator.Spec.Namespace).
				Get(innerCtx, creator.Spec.Name, metav1.GetOptions{})
			return err
		})
}

func (creator *SecretCreator) Meta() *config.CreatorMeta {
	return config.NewCreatorMeta(creator.Spec.Name)
}

func (client *KubeClient) GetSecretCreator(
	cfg *config.Config,
	decoder *yaml.YAMLOrJSONDecoder,
) (*SecretCreator, error) {
	var spec corev1.Secret
	if err := decoder.Decode(&spec); err != nil {
		return nil, err
	}

	return &SecretCreator{
		BaseKubeCreator: client.GetBaseCreator(cfg, spec.Kind),
		Spec:            &spec,
	}, nil
}
