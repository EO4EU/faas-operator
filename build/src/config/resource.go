package config

import (
	"context"
	"eo4eu.eu/faas-operator/src/utils"
	"errors"
	"fmt"
	"strings"
)

type ResourceSpec struct {
	Name string   `json:"name"`
	Spec string   `json:"spec"`
	Deps []string `json:"deps"`
}

// Resource template generated from a config.ResourceSpec (and all its related
// ResourceSpec s). The representation of resources in the code goes like this
// []ResourceSpec (JSON objects describing the resources - GLOBAL, taken from the operator ConfigMap)
// --(+ other information from ConfigMap)-->
// []ResourceTemplate (Parsed JSON objects that are easier to use - GLOBAL)
// --(+ function-specific information)----->
// []Resource (Go objects with Create methods - FUNCTION LOCAL)
type ResourceTemplate struct {
	Name string
	Kind string
	Spec string
	Deps []int
}

func NewResourceTemplateFromSpec(resourceSpec *ResourceSpec, depIndices []int) *ResourceTemplate {
	kind := "kube"
	spec := resourceSpec.Spec
	splitSpec := strings.SplitN(spec, "://", 2)
	if len(splitSpec) > 1 {
		kind = splitSpec[0]
		spec = splitSpec[1]
	}

	return &ResourceTemplate{
		Name: resourceSpec.Name,
		Kind: kind,
		Spec: spec,
		Deps: depIndices,
	}
}

type CreatorMeta struct {
	Name string
}

func NewCreatorMeta(name string) *CreatorMeta {
	return &CreatorMeta{Name: name}
}

type Creator interface {
	Meta() *CreatorMeta
	Create(context.Context) error
}

type Resource struct {
	Creator
	Name string
	Deps []int
}

type TemplateGraph struct {
	Templates []ResourceTemplate
}

func NewTemplateGraph(templates []ResourceTemplate) *TemplateGraph {
	return &TemplateGraph{Templates: templates}
}

func MatchSpecName(name string, resourceSpecs []ResourceSpec) (int, bool) {
	for idx, spec := range resourceSpecs {
		if name == spec.Name {
			return idx, true
		}
	}
	return -1, false
}

func NewTemplateGraphFromSpecs(resourceSpecs []ResourceSpec) (*TemplateGraph, error) {
	templates := make([]ResourceTemplate, len(resourceSpecs))
	for idx, spec := range resourceSpecs {
		depIndices := make([]int, len(spec.Deps))
		// We convert keys to indices here without validating the dependency graph
		// That happens after we have constructed the templates array
		for depIdx, depName := range spec.Deps {
			if matchIdx, ok := MatchSpecName(depName, resourceSpecs); ok {
				depIndices[depIdx] = matchIdx
			} else {
				return nil, errors.New(fmt.Sprintf(
					"Could not find dependency \"%s\"", depName))
			}
		}

		templates[idx] = *NewResourceTemplateFromSpec(&spec, depIndices)
	}

	graph := NewTemplateGraph(templates)
	if err := graph.Validate(); err != nil {
		return nil, err
	}

	return graph, nil
}

func (graph *TemplateGraph) validateTemplate(resourceIdx int, previousIndices []int) error {
	if utils.IntIsIn(resourceIdx, previousIndices) {
		resourceNames := make([]string, len(previousIndices)+1)
		for _, idx := range previousIndices {
			resourceNames[idx] = fmt.Sprintf("\"%s\"", graph.Templates[idx].Name)
		}
		resourceNames[len(resourceNames)-1] = fmt.Sprintf(
			"\"%s\"", graph.Templates[resourceIdx].Name)

		return errors.New(fmt.Sprintf(
			"Cyclic dependency: %s", strings.Join(resourceNames, "->")))
	}

	newPreviousIndices := utils.CloneAndAppendInt(previousIndices, resourceIdx)
	for _, depIdx := range graph.Templates[resourceIdx].Deps {
		if err := graph.validateTemplate(depIdx, newPreviousIndices); err != nil {
			return err
		}
	}

	return nil
}

// Make sure the resource graph has the following features:
// 1. No cyclic dependencies
// This, in turn, ensures that:
// 2. At least one resource with no dependencies (root)
// 3. At least one resource no other resource depends on (inverse root)
func (graph *TemplateGraph) Validate() error {
	rootTemplates := 0
	for idx, resource := range graph.Templates {
		if len(resource.Deps) == 0 {
			rootTemplates += 1
			if err := graph.validateTemplate(idx, []int{}); err != nil {
				return err
			}
		}
	}

	if rootTemplates <= 0 {
		return errors.New("Could not find any resources without dependencies")
	}
	return nil
}

type ResourceGraph struct {
	Resources []Resource
}

func NewResourceGraph(resources []Resource) *ResourceGraph {
	return &ResourceGraph{Resources: resources}
}
