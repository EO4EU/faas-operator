package kube

import (
	"context"
	"eo4eu.eu/faas-operator/src/config"
	"fmt"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/yaml"
)

type RoleBindingCreator struct {
	BaseKubeCreator
	Spec *rbacv1.RoleBinding
}

func (creator *RoleBindingCreator) Create(ctx context.Context) error {
	// We do not create the role itself, but instead wait for the
	// external controller to create it
	return creator.Retrier.Execute(
		ctx,
		fmt.Sprintf("Creating \"%s\"", creator.Spec.Name),
		func(innerCtx context.Context) error {
			_, err := creator.Client.Client.RbacV1().
				RoleBindings(creator.Spec.Namespace).
				Get(innerCtx, creator.Spec.Name, metav1.GetOptions{})
			return err
		})
}

func (creator *RoleBindingCreator) Meta() *config.CreatorMeta {
	return config.NewCreatorMeta(creator.Spec.Name)
}

func (client *KubeClient) GetRoleBindingCreator(cfg *config.Config, decoder *yaml.YAMLOrJSONDecoder) (*RoleBindingCreator, error) {
	var spec rbacv1.RoleBinding
	if err := decoder.Decode(&spec); err != nil {
		return nil, err
	}

	return &RoleBindingCreator{
		BaseKubeCreator: client.GetBaseCreator(cfg, spec.Kind),
		Spec:            &spec,
	}, nil
}
