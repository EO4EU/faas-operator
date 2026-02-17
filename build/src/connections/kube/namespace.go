package kube

import (
	"context"
	"eo4eu.eu/faas-operator/src/config"
	"errors"
	"fmt"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/yaml"
)

type NamespaceCreator struct {
	BaseKubeCreator
	Spec *corev1.Namespace
}

func (creator *NamespaceCreator) Create(ctx context.Context) error {
	namespacesClient := creator.Client.Client.CoreV1().Namespaces()
	currentNamespace, err := namespacesClient.Get(ctx, creator.Spec.Name, metav1.GetOptions{})
	if err == nil {
		// The namespace already exists. If it is being terminated, we wait for
		// the termination to finish. Otherwise, there is nothing to do and we finish
		// NOTE: There are only 2 possible values here, Active and Terminating, so this
		// if is exhaustive. Refer to https://pkg.go.dev/k8s.io/api/core/v1#NamespacePhase
		if currentNamespace.Status.Phase != "Terminating" {
			return nil
		}

		err = creator.Retrier.Execute(
			ctx,
			fmt.Sprintf("Waiting for \"%s\" to be deleted", creator.Spec.Name),
			func(innerCtx context.Context) error {
				ns, err := namespacesClient.Get(innerCtx, creator.Spec.Name, metav1.GetOptions{})
				if err == nil {
					return errors.New(fmt.Sprintf(
						"Namespace has not yet been deleted; phase is \"%s\"", ns.Status.Phase))
					// TODO: Someone else may create the namespace at this point. Maybe we should
					// check for this possibility, but it'll probably be fine
				} else {
					return nil
				}
			})
		// FIXME: Give this code access to a logger
		// if err != nil {
		//     // This will likely lead the function creation to fail
		//     // TODO: We could forgo timeouts here, or at least increase them substantially
		//     // We can probably trust that kubernetes will delete the namespace without hanging
		//     logger.Warn("Will not wait for the namespace to be deleted any longer: %s", err.Error())
		// }
	}

	if _, err := namespacesClient.Create(ctx, creator.Spec, metav1.CreateOptions{}); err != nil {
		return err
	}

	return creator.Retrier.Execute(
		ctx,
		fmt.Sprintf("Creating \"%s\"", creator.Spec.Name),
		func(innerCtx context.Context) error {
			_, err := namespacesClient.Get(innerCtx, creator.Spec.Name, metav1.GetOptions{})
			return err
		})
}

func (creator *NamespaceCreator) Meta() *config.CreatorMeta {
	return config.NewCreatorMeta(creator.Spec.Name)
}

func (client *KubeClient) GetNamespaceCreator(cfg *config.Config, decoder *yaml.YAMLOrJSONDecoder) (*NamespaceCreator, error) {
	var spec corev1.Namespace
	if err := decoder.Decode(&spec); err != nil {
		return nil, err
	}

	return &NamespaceCreator{
		BaseKubeCreator: client.GetBaseCreator(cfg, spec.Kind),
		Spec:            &spec,
	}, nil
}
