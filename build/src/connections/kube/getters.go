package kube

import (
	"context"
	"eo4eu.eu/faas-operator/src/config"
	"fmt"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	KEY_DELIMITER = "_"
)

type ConfigMapGetter struct {
	Client    *KubeClient
	Namespace string
	Name      string
	Mount     string
	inner     *config.MapGetter
	isLoaded  bool
	err       error
}

func (getter *ConfigMapGetter) Load() {
	getter.isLoaded = true

	configMap, err := getter.Client.Client.CoreV1().
		ConfigMaps(getter.Namespace).
		Get(context.TODO(), getter.Name, metav1.GetOptions{})
	if err != nil {
		getter.err = err
	}

	getter.inner = config.NewMapGetter(configMap.Data, KEY_DELIMITER)
	getter.err = nil // This should be unneccessary
}

func (getter *ConfigMapGetter) Get(keys []string) (string, error) {
	if len(keys) <= 0 {
		return "", fmt.Errorf("Cannot fetch empty key")
	}
	if !getter.isLoaded {
		getter.Load()
	}
	if getter.err != nil {
		return "", getter.err
	}

	if getter.Mount == "" {
		return getter.inner.Get(keys)
	} else {
		head, tail := keys[0], keys[1:]
		if head != getter.Mount {
			return "", fmt.Errorf(
				"Keys start with \"%s\", while this configmap is mounted on \"%s\"",
				head, getter.Mount)
		}
		return getter.inner.Get(tail)
	}
}

type SecretGetter struct {
	Client    *KubeClient
	Namespace string
	Name      string
	Mount     string
	inner     *config.MapGetter
	isLoaded  bool
	err       error
}

func (getter *SecretGetter) Load() {
	getter.isLoaded = true

	secret, err := getter.Client.Client.CoreV1().
		Secrets(getter.Namespace).
		Get(context.TODO(), getter.Name, metav1.GetOptions{})
	if err != nil {
		getter.err = err
	}

	inner := config.NewEmptyMapGetter(KEY_DELIMITER)
	for key, valBytes := range secret.Data {
		inner.Data[key] = string(valBytes)
	}

	getter.inner = inner
	getter.err = nil // This should be unneccessary
}

func (getter *SecretGetter) Get(keys []string) (string, error) {
	if len(keys) <= 0 {
		return "", fmt.Errorf("Cannot fetch empty key")
	}
	if !getter.isLoaded {
		getter.Load()
	}
	if getter.err != nil {
		return "", getter.err
	}

	if getter.Mount == "" {
		return getter.inner.Get(keys)
	} else {
		head, tail := keys[0], keys[1:]
		if head != getter.Mount {
			return "", fmt.Errorf(
				"Keys start with \"%s\", while this secret is mounted on \"%s\"",
				head, getter.Mount)
		}
		return getter.inner.Get(tail)
	}
}
