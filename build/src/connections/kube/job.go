package kube

import (
	"context"
	"eo4eu.eu/faas-operator/src/config"
	"fmt"
	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/yaml"
)

type JobCreator struct {
	BaseKubeCreator
	Spec *batchv1.Job
}

func (creator *JobCreator) Create(ctx context.Context) error {
	_, err := creator.Client.Client.BatchV1().
		Jobs(creator.Spec.Namespace).
		Create(ctx, creator.Spec, metav1.CreateOptions{})
	if err != nil {
		return err
	}

	return creator.Retrier.Execute(
		ctx,
		fmt.Sprintf("Creating \"%s\"", creator.Spec.Name),
		func(innerCtx context.Context) error {
			_, err := creator.Client.Client.BatchV1().
				Jobs(creator.Spec.Namespace).
				Get(innerCtx, creator.Spec.Name, metav1.GetOptions{})
			return err
		})
}

func (creator *JobCreator) Meta() *config.CreatorMeta {
	return config.NewCreatorMeta(creator.Spec.Name)
}

func (client *KubeClient) GetJobCreator(cfg *config.Config, decoder *yaml.YAMLOrJSONDecoder) (*JobCreator, error) {
	var spec batchv1.Job
	if err := decoder.Decode(&spec); err != nil {
		return nil, err
	}

	return &JobCreator{
		BaseKubeCreator: client.GetBaseCreator(cfg, spec.Kind),
		Spec:            &spec,
	}, nil
}
