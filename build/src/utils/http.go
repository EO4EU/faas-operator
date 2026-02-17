package utils

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// HTTP client which includes authorization and retries
type HTTPClient struct {
	Client   *http.Client
	Retries  int
	Interval int
}

func (client *HTTPClient) Do(req *http.Request) (*http.Response, error) {
	intervalDuration := time.Duration(client.Interval)
	var lastErr error
	for idx := 0; idx < client.Retries; idx += 1 {
		response, err := client.Client.Do(req)
		if err != nil {
			lastErr = err
		} else {
			return response, nil
		}

		time.Sleep(intervalDuration * time.Second)
	}

	return nil, errors.New(fmt.Sprintf(
		"Failed to issue request after %d attempts: %s",
		client.Retries,
		lastErr.Error()))
}

func (client *HTTPClient) Post(url string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequest("POST", url, body)
	if err != nil {
		return nil, err
	}

	return client.Do(req)
}

func (client *HTTPClient) Get(url string) (*http.Response, error) {
	req, err := http.NewRequest("GET", url, bytes.NewBuffer([]byte{}))
	if err != nil {
		return nil, err
	}

	return client.Do(req)
}

func (client *HTTPClient) PostBytes(url string, body []byte) (*http.Response, error) {
	return client.Post(url, bytes.NewBuffer(body))
}

func (client *HTTPClient) PostEmpty(url string) (*http.Response, error) {
	return client.Post(url, bytes.NewBuffer([]byte{}))
}

func (client *HTTPClient) Wrap(response *http.Response, err error) error {
	if err != nil {
		return err
	}
	if response.StatusCode >= 300 {
		return errors.New(response.Status)
	}
	return nil
}
