package executor_test

import (
	"cmp"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/imroc/req/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ft-t/apimonkey/pkg/common"
	"github.com/ft-t/apimonkey/pkg/executor"
)

func TestExecutorExecuteAction(t *testing.T) {
	controller := gomock.NewController(t)
	ctx := context.Background()
	config := common.Config{
		ActionScript:       "return 42",
		Headers:            map[string]string{"Authorization": "token"},
		TemplateParameters: map[string]string{"Project": "api-monkey"},
	}
	expectedConfig := config.Clone()
	value := "42"
	scriptExecutor := NewMockScriptExecutor(controller)
	scriptExecutor.EXPECT().
		ExecuteAction(ctx, config.ActionScript, "button-1", expectedConfig).
		Return(&value, nil)
	subject := executor.NewExecutor(
		scriptExecutor,
		NewMockHTTPClient(controller),
		NewMockHTTPClient(controller),
	)

	response, err := subject.ExecuteAction(ctx, executor.ExecuteActionRequest{
		ButtonContextID: "button-1",
		Config:          config,
	})

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, &value, response.Value)
}

func TestExecutorExecuteActionFailure(t *testing.T) {
	controller := gomock.NewController(t)
	ctx := context.Background()
	config := common.Config{ActionScript: "invalid"}
	scriptExecutor := NewMockScriptExecutor(controller)
	scriptExecutor.EXPECT().
		ExecuteAction(ctx, config.ActionScript, "button-1", config).
		Return(nil, errors.New("script failed"))
	subject := executor.NewExecutor(
		scriptExecutor,
		NewMockHTTPClient(controller),
		NewMockHTTPClient(controller),
	)

	response, err := subject.ExecuteAction(ctx, executor.ExecuteActionRequest{
		ButtonContextID: "button-1",
		Config:          config,
	})

	assert.Nil(t, response)
	require.EqualError(t, err, "execute action script: script failed")
}

func TestExecutorExecuteUsesSecureClient(t *testing.T) {
	controller := gomock.NewController(t)
	secureClient := NewMockHTTPClient(controller)
	secureClient.EXPECT().NewRequest().Return(successfulRequest("ready"))
	subject := executor.NewExecutor(
		NewMockScriptExecutor(controller),
		secureClient,
		NewMockHTTPClient(controller),
	)

	response, err := subject.Execute(
		context.Background(),
		executor.ExecuteRequest{Config: common.Config{
			ApiUrl:     "https://example.test",
			MethodType: http.MethodGet,
		}},
	)

	require.NoError(t, err)
	assert.Equal(t, "ready", response.Response)
}

func TestExecutorExecuteUsesInsecureClient(t *testing.T) {
	controller := gomock.NewController(t)
	insecureClient := NewMockHTTPClient(controller)
	insecureClient.EXPECT().NewRequest().Return(successfulRequest("ready"))
	subject := executor.NewExecutor(
		NewMockScriptExecutor(controller),
		NewMockHTTPClient(controller),
		insecureClient,
	)

	response, err := subject.Execute(
		context.Background(),
		executor.ExecuteRequest{Config: common.Config{
			ApiUrl:             "https://example.test",
			MethodType:         http.MethodGet,
			InsecureSkipVerify: true,
		}},
	)

	require.NoError(t, err)
	assert.Equal(t, "ready", response.Response)
}

type sentRequest struct {
	method string
	url    string
	body   string
	header string
}

func TestExecutorExecuteBuildsRequest(t *testing.T) {
	tests := []struct {
		name     string
		config   common.Config
		expected sentRequest
	}{
		{
			name: "templated POST",
			config: common.Config{
				ApiUrl:             "https://example.test/{{.Project}}",
				MethodType:         http.MethodPost,
				Body:               `{"project":"{{.Project}}"}`,
				Headers:            map[string]string{"X-Project": "{{.Project}}"},
				TemplateParameters: map[string]string{"Project": "api-monkey"},
			},
			expected: sentRequest{
				method: http.MethodPost,
				url:    "https://example.test/api-monkey",
				body:   `{"project":"api-monkey"}`,
				header: "api-monkey",
			},
		},
		{
			name: "GET drops body",
			config: common.Config{
				ApiUrl:     "https://example.test",
				MethodType: http.MethodGet,
				Body:       "ignored",
			},
			expected: sentRequest{
				method: http.MethodGet,
				url:    "https://example.test",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			controller := gomock.NewController(t)
			var sent sentRequest
			client := NewMockHTTPClient(controller)
			client.EXPECT().NewRequest().Return(recordingRequest(t, "ready", &sent))
			subject := executor.NewExecutor(
				NewMockScriptExecutor(controller),
				client,
				NewMockHTTPClient(controller),
			)

			_, err := subject.Execute(
				context.Background(),
				executor.ExecuteRequest{Config: test.config},
			)

			require.NoError(t, err)
			assert.Equal(t, test.expected, sent)
		})
	}
}

func TestExecutorExecuteProcessesResponse(t *testing.T) {
	tests := []struct {
		name     string
		config   common.Config
		body     string
		expect   func(*MockScriptExecutor)
		expected string
	}{
		{
			name: "JSON selector",
			config: common.Config{
				ApiUrl:               "https://example.test",
				ResponseJSONSelector: "data.status",
			},
			body:     `{"data":{"status":"green"}}`,
			expect:   func(*MockScriptExecutor) {},
			expected: "green",
		},
		{
			name: "body script after selector",
			config: common.Config{
				ApiUrl:               "https://example.test",
				ResponseJSONSelector: "status",
				BodyScript:           "return ResponseBody",
			},
			body: `{"status":"green"}`,
			expect: func(scripts *MockScriptExecutor) {
				scripts.EXPECT().
					Execute(gomock.Any(), "return ResponseBody", "green", http.StatusOK).
					Return("GREEN", nil)
			},
			expected: "GREEN",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			controller := gomock.NewController(t)
			scripts := NewMockScriptExecutor(controller)
			test.expect(scripts)
			client := NewMockHTTPClient(controller)
			client.EXPECT().NewRequest().Return(successfulRequest(test.body))
			subject := executor.NewExecutor(scripts, client, NewMockHTTPClient(controller))

			response, err := subject.Execute(
				context.Background(),
				executor.ExecuteRequest{Config: test.config},
			)

			require.NoError(t, err)
			assert.Equal(t, test.expected, response.Response)
		})
	}
}

func TestExecutorExecuteFailure(t *testing.T) {
	errTransport := errors.New("connection refused")
	errScript := errors.New("script failed")
	tests := []struct {
		name    string
		config  common.Config
		request func() *req.Request
		expect  func(*MockScriptExecutor)
		err     string
	}{
		{
			name:    "invalid URL template",
			config:  common.Config{ApiUrl: "{{"},
			request: func() *req.Request { return successfulRequest("") },
			expect:  func(*MockScriptExecutor) {},
			err:     "can not parse template",
		},
		{
			name: "invalid body template",
			config: common.Config{
				ApiUrl:     "https://example.test",
				MethodType: http.MethodPost,
				Body:       "{{",
			},
			request: func() *req.Request { return successfulRequest("") },
			expect:  func(*MockScriptExecutor) {},
			err:     "error rendering body",
		},
		{
			name: "invalid header template",
			config: common.Config{
				ApiUrl:  "https://example.test",
				Headers: map[string]string{"X": "{{"},
			},
			request: func() *req.Request { return successfulRequest("") },
			expect:  func(*MockScriptExecutor) {},
			err:     "error rendering header",
		},
		{
			name:    "transport error",
			config:  common.Config{ApiUrl: "https://example.test"},
			request: func() *req.Request { return failingRequest(errTransport) },
			expect:  func(*MockScriptExecutor) {},
			err:     "connection refused",
		},
		{
			name:    "selector finds nothing",
			config:  common.Config{ApiUrl: "https://example.test", ResponseJSONSelector: "missing"},
			request: func() *req.Request { return successfulRequest(`{"status":"green"}`) },
			expect:  func(*MockScriptExecutor) {},
			err:     "no data found by ResponseJSONSelector",
		},
		{
			name:    "selector finds empty value",
			config:  common.Config{ApiUrl: "https://example.test", ResponseJSONSelector: "status"},
			request: func() *req.Request { return successfulRequest(`{"status":""}`) },
			expect:  func(*MockScriptExecutor) {},
			err:     "empty value got from ResponseJSONSelector",
		},
		{
			name:    "body script error",
			config:  common.Config{ApiUrl: "https://example.test", BodyScript: "error('x')"},
			request: func() *req.Request { return successfulRequest("raw") },
			expect: func(scripts *MockScriptExecutor) {
				scripts.EXPECT().
					Execute(gomock.Any(), "error('x')", "raw", http.StatusOK).
					Return("", errScript)
			},
			err: "error executing script: script failed",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			controller := gomock.NewController(t)
			scripts := NewMockScriptExecutor(controller)
			test.expect(scripts)
			client := NewMockHTTPClient(controller)
			client.EXPECT().NewRequest().Return(test.request())
			subject := executor.NewExecutor(scripts, client, NewMockHTTPClient(controller))

			response, err := subject.Execute(
				context.Background(),
				executor.ExecuteRequest{Config: test.config},
			)

			assert.Nil(t, response)
			require.ErrorContains(t, err, test.err)
		})
	}
}

func successfulRequest(body string) *req.Request {
	return stubRequest(func(request *http.Request) (*http.Response, error) {
		return okResponse(request, body), nil
	})
}

func recordingRequest(t *testing.T, body string, sent *sentRequest) *req.Request {
	return stubRequest(func(request *http.Request) (*http.Response, error) {
		sent.method = request.Method
		sent.url = request.URL.String()
		sent.header = request.Header.Get("X-Project")
		requestBody, err := io.ReadAll(cmp.Or[io.ReadCloser](request.Body, http.NoBody))
		require.NoError(t, err)
		sent.body = string(requestBody)

		return okResponse(request, body), nil
	})
}

func failingRequest(err error) *req.Request {
	return stubRequest(func(*http.Request) (*http.Response, error) {
		return nil, err
	})
}

func stubRequest(roundTrip req.HttpRoundTripFunc) *req.Request {
	client := req.C()
	client.GetTransport().WrapRoundTripFunc(func(http.RoundTripper) req.HttpRoundTripFunc {
		return roundTrip
	})

	return client.NewRequest()
}

func okResponse(request *http.Request, body string) *http.Response {
	return &http.Response{
		Status:     "200 OK",
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    request,
		ProtoMajor: 1,
		ProtoMinor: 1,
	}
}
