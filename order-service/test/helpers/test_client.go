package helpers

import (
	"io"
	"net/http"
	"time"
)

// TestClient - обертка над http.Client для удобства тестирования
type TestClient struct {
	Client  *http.Client
	baseURL string
}

// NewTestClient создает HTTP клиент для тестов
func NewTestClient() *TestClient {
	return &TestClient{
		Client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Get выполняет GET запрос
func (c *TestClient) Get(url string) (*http.Response, error) {
	return c.Client.Get(url)
}

// Post выполняет POST запрос
func (c *TestClient) Post(url, contentType string, body io.Reader) (*http.Response, error) {
	return c.Client.Post(url, contentType, body)
}

// Put выполняет PUT запрос
func (c *TestClient) Put(url, contentType string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodPut, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	return c.Client.Do(req)
}

// Delete выполняет DELETE запрос
func (c *TestClient) Delete(url, contentType string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodDelete, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	return c.Client.Do(req)
}

// NewTestClientWithBaseURL создает HTTP клиент с базовым URL
func NewTestClientWithBaseURL(baseURL string) (*TestClient, string) {
	return NewTestClient(), baseURL
}

