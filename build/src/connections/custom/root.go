package custom

import (
	"eo4eu.eu/faas-operator/src/config"
	"eo4eu.eu/faas-operator/src/connections/kube"
	"eo4eu.eu/faas-operator/src/connections/local"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const (
	COMPLEX_RESOURCE_REGEXP = "^with.([a-z_]+)\\((.*)\\)([a-z]+)$"
)

func GetSimpleResource(
	conn *local.DBConnection,
	loader *local.Loader,
	kubeClient *kube.KubeClient,
	template *config.ResourceTemplate,
	options *config.ManifestOptions,
) (*config.Resource, error) {
	switch template.Spec {
	case "standalone-runners":
		creator := StandaloneRunnersCreator{
			Conn:       conn,
			Loader:     loader,
			KubeClient: kubeClient,
			Options:    options,
		}

		return &config.Resource{
			Creator: &creator,
			Name:    creator.Meta().Name,
			Deps:    template.Deps,
		}, nil
	case "knative-runners":
		creator := KnativeRunnersCreator{
			Conn:    conn,
			Options: options,
		}

		return &config.Resource{
			Creator: &creator,
			Name:    creator.Meta().Name,
			Deps:    template.Deps,
		}, nil
	default:
		return nil, errors.New(fmt.Sprintf(
			"Unknown custom resource \"%s\"", template.Spec))
	}
}

type ComplexResourceSpec struct {
	Name  string
	Args  []string
	Inner string
}

func ParseComplexResourceSpec(
	loader *local.Loader,
	template *config.ResourceTemplate,
	options *config.ManifestOptions,
) (*ComplexResourceSpec, error) {
	kindBytes, err := loader.ParseAndExecTemplate(template.Kind, options)
	if err != nil {
		return nil, err
	}

	funcRegexp := regexp.MustCompile(COMPLEX_RESOURCE_REGEXP)
	subMatches := funcRegexp.FindStringSubmatch(string(kindBytes))
	if (subMatches == nil) || (len(subMatches) != 4) {
		return nil, errors.New(fmt.Sprintf(
			"Resource spec \"%s\" does not conform to \"%s\"",
			template.Kind, COMPLEX_RESOURCE_REGEXP))
	}

	return &ComplexResourceSpec{
		Name:  subMatches[1],
		Args:  strings.Split(subMatches[2], ","),
		Inner: subMatches[3],
	}, nil
}

func GetComplexResource(
	conn *local.DBConnection,
	loader *local.Loader,
	kubeClient *kube.KubeClient,
	template *config.ResourceTemplate,
	options *config.ManifestOptions,
) (*config.Resource, error) {
	spec, err := ParseComplexResourceSpec(loader, template, options)
	if err != nil {
		return nil, err
	}

	switch spec.Name {
	case "func_status_check":
		if len(spec.Args) < 1 {
			return nil, errors.New(fmt.Sprintf(
				"Resource with \"func_status_check\" needs at least 1 arguments, got %d",
				len(spec.Args)))
		}
		expectedStatus := spec.Args[0]

		innerTemplate := &config.ResourceTemplate{
			Name: template.Name,
			Kind: spec.Inner,
			Spec: template.Spec,
			Deps: template.Deps,
		}

		innerCreator, err := GetResource(conn, loader, kubeClient, innerTemplate, options)
		if err != nil {
			return nil, err
		}
		creator := NewCreatorWithFuncCheck(
			innerCreator,
			conn,
			options.Config,
			options.Func.FuncID,
			expectedStatus)

		return &config.Resource{
			Creator: creator,
			Name:    creator.Meta().Name,
			Deps:    template.Deps,
		}, nil
	case "batch_status_check":
		if len(spec.Args) < 1 {
			return nil, errors.New(fmt.Sprintf(
				"Resource with \"func_status_check\" needs at least 1 arguments, got %d",
				len(spec.Args)))
		}
		expectedStatus := spec.Args[0]

		innerTemplate := &config.ResourceTemplate{
			Name: template.Name,
			Kind: spec.Inner,
			Spec: template.Spec,
			Deps: template.Deps,
		}

		innerCreator, err := GetResource(conn, loader, kubeClient, innerTemplate, options)
		if err != nil {
			return nil, err
		}
		creator := NewCreatorWithBatchCheck(
			innerCreator,
			conn,
			options.Config,
			options.Func.FuncID,
			options.Batch.ID,
			expectedStatus)

		return &config.Resource{
			Creator: creator,
			Name:    creator.Meta().Name,
			Deps:    template.Deps,
		}, nil
	default:
		return nil, errors.New(fmt.Sprintf(
			"Invalid resource kind \"with.%s\"", spec.Name))
	}
}

func GetResource(
	conn *local.DBConnection,
	loader *local.Loader,
	kubeClient *kube.KubeClient,
	template *config.ResourceTemplate,
	options *config.ManifestOptions,
) (*config.Resource, error) {
	if template.Kind == "kube" {
		return kubeClient.GetResource(loader, template, options)
	}
	if template.Kind == "custom" {
		return GetSimpleResource(conn, loader, kubeClient, template, options)
	}
	if strings.HasPrefix(template.Kind, "with") {
		return GetComplexResource(conn, loader, kubeClient, template, options)
	}
	return nil, errors.New(fmt.Sprintf(
		"Invalid resource kind \"%s\"", template.Kind))

}
