package kube

import (
	"context"
	"eo4eu.eu/faas-operator/src/config"
	"fmt"
	netwv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/yaml"
)

type NetworkPolicyCreator struct {
	BaseKubeCreator
	Spec *netwv1.NetworkPolicy
}

func (creator *NetworkPolicyCreator) Create(ctx context.Context) error {
	_, err := creator.Client.Client.NetworkingV1().
		NetworkPolicies(creator.Spec.Namespace).
		Create(ctx, creator.Spec, metav1.CreateOptions{})
	if err != nil {
		return err
	}

	return creator.Retrier.Execute(
		ctx,
		fmt.Sprintf("Creating \"%s\"", creator.Spec.Name),
		func(innerCtx context.Context) error {
			_, err := creator.Client.Client.NetworkingV1().
				NetworkPolicies(creator.Spec.Namespace).
				Get(innerCtx, creator.Spec.Name, metav1.GetOptions{})
			return err
		})
}

func (creator *NetworkPolicyCreator) Meta() *config.CreatorMeta {
	return config.NewCreatorMeta(creator.Spec.Name)
}

func (client *KubeClient) GetNetworkPolicyCreator(cfg *config.Config, decoder *yaml.YAMLOrJSONDecoder) (*NetworkPolicyCreator, error) {
	var spec netwv1.NetworkPolicy
	if err := decoder.Decode(&spec); err != nil {
		return nil, err
	}

	return &NetworkPolicyCreator{
		BaseKubeCreator: client.GetBaseCreator(cfg, spec.Kind),
		Spec:            &spec,
	}, nil
}
