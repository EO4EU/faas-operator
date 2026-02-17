package custom

import (
	"context"
	"eo4eu.eu/faas-operator/src/config"
	"eo4eu.eu/faas-operator/src/utils"
	"errors"
	"net/http"
	"strings"
)

type JobSinkCreator struct {
	Client *utils.HTTPClient
	Source string
	Event  string
	Name   string
	URL    string
	ID     string
}

func (creator *JobSinkCreator) Create(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return errors.New("Context cancelled")
	default:
		body := strings.NewReader(creator.Event)
		req, err := http.NewRequest("POST", creator.URL, body)
		if err != nil {
			return err
		}

		// Various headers, including CloudEvents specific ones
		req.Header.Set("content-type", "application/json")
		req.Header.Set("ce-specversion", "1.0")
		req.Header.Set("ce-source", creator.Source)
		req.Header.Set("ce-type", "create.faas.runner")
		req.Header.Set("ce-id", creator.ID)

		return creator.Client.Wrap(creator.Client.Do(req))
	}
}

func (creator *JobSinkCreator) Meta() *config.CreatorMeta {
	return config.NewCreatorMeta(creator.Name)
}
