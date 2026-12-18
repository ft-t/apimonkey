package instance_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fastjson"

	"github.com/ft-t/apimonkey/pkg/common"
	"github.com/ft-t/apimonkey/pkg/executor"
	"github.com/ft-t/apimonkey/pkg/instance"
)

func TestInstanceKeyPressedOpenBrowser(t *testing.T) {
	tests := []struct {
		name        string
		config      common.Config
		expectedURL string
	}{
		{
			name: "browser URL",
			config: common.Config{
				Action:             common.ActionOpenBrowser,
				BrowserUrl:         "https://example.test/{{.Project}}",
				TemplateParameters: map[string]string{"Project": "api-monkey"},
			},
			expectedURL: "https://example.test/api-monkey",
		},
		{
			name: "API URL fallback",
			config: common.Config{
				Action: common.ActionOpenBrowser,
				ApiUrl: "https://example.test/api",
			},
			expectedURL: "https://example.test/api",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			controller := gomock.NewController(t)
			browser := NewMockBrowserOpener(controller)
			browser.EXPECT().Open(test.expectedURL).Return(nil)
			subject := instance.NewInstance(
				"button-1",
				NewMockExecutor(controller),
				NewMockSDK(controller),
				browser,
				NewMockImageReader(controller),
			)
			require.NoError(t, subject.SetConfig(configValue(t, test.config)))

			err := subject.KeyPressed(context.Background())

			require.NoError(t, err)
		})
	}
}

func TestInstanceKeyPressedRefreshRequest(t *testing.T) {
	controller := gomock.NewController(t)
	requestExecutor := NewMockExecutor(controller)
	sdk := NewMockSDK(controller)
	config := common.Config{
		Action:                  common.ActionRefreshRequest,
		ApiUrl:                  "https://example.test/api",
		TitlePrefix:             "Status",
		ShowSuccessNotification: true,
	}
	requestExecutor.EXPECT().
		Execute(gomock.Any(), executor.ExecuteRequest{Config: config}).
		Return(&executor.ExecuteResponse{
			Response: "ready",
			Code:     200,
		}, nil)
	sdk.EXPECT().SetTitle("button-1", "Status\nready", 0)
	sdk.EXPECT().SetImage("button-1", "", 0)
	sdk.EXPECT().ShowOk("button-1")
	subject := instance.NewInstance(
		"button-1",
		requestExecutor,
		sdk,
		NewMockBrowserOpener(controller),
		NewMockImageReader(controller),
	)
	require.NoError(t, subject.SetConfig(configValue(t, config)))

	err := subject.KeyPressed(context.Background())

	require.NoError(t, err)
}

func TestInstanceKeyPressedExecuteLua(t *testing.T) {
	controller := gomock.NewController(t)
	actionExecutor := NewMockExecutor(controller)
	sdk := NewMockSDK(controller)
	config := common.Config{
		Action:       common.ActionExecuteLua,
		ActionScript: "return 'done'",
	}
	value := "done"
	actionExecutor.EXPECT().ExecuteAction(gomock.Any(), executor.ExecuteActionRequest{
		ButtonContextID: "button-1",
		Config:          config,
	}).Return(&executor.ExecuteActionResponse{Value: &value}, nil)
	sdk.EXPECT().SetTitle("button-1", value, 0)
	sdk.EXPECT().SetImage("button-1", "", 0)
	subject := instance.NewInstance(
		"button-1",
		actionExecutor,
		sdk,
		NewMockBrowserOpener(controller),
		NewMockImageReader(controller),
	)
	require.NoError(t, subject.SetConfig(configValue(t, config)))

	err := subject.KeyPressed(context.Background())

	require.NoError(t, err)
}

func TestInstanceKeyPressedExecuteLuaNil(t *testing.T) {
	controller := gomock.NewController(t)
	actionExecutor := NewMockExecutor(controller)
	config := common.Config{
		Action:       common.ActionExecuteLua,
		ActionScript: "return nil",
	}
	actionExecutor.EXPECT().ExecuteAction(gomock.Any(), executor.ExecuteActionRequest{
		ButtonContextID: "button-1",
		Config:          config,
	}).Return(&executor.ExecuteActionResponse{}, nil)
	subject := instance.NewInstance(
		"button-1",
		actionExecutor,
		NewMockSDK(controller),
		NewMockBrowserOpener(controller),
		NewMockImageReader(controller),
	)
	require.NoError(t, subject.SetConfig(configValue(t, config)))

	err := subject.KeyPressed(context.Background())

	require.NoError(t, err)
}

func TestInstanceSetConfigFailure(t *testing.T) {
	controller := gomock.NewController(t)
	sdk := NewMockSDK(controller)
	sdk.EXPECT().ShowAlert("button-1")
	subject := instance.NewInstance(
		"button-1",
		NewMockExecutor(controller),
		sdk,
		NewMockBrowserOpener(controller),
		NewMockImageReader(controller),
	)

	err := subject.SetConfig(configValue(t, common.Config{Action: common.Action("unknown")}))

	require.EqualError(t, err, "unknown button action: unknown")
}

func TestInstanceKeyPressedFailure(t *testing.T) {
	tests := []struct {
		name          string
		config        common.Config
		expectFailure func(*MockExecutor, *MockBrowserOpener, *MockImageReader, *MockSDK)
		expectedError string
	}{
		{
			name: "browser",
			config: common.Config{
				Action:     common.ActionOpenBrowser,
				BrowserUrl: "https://example.test",
			},
			expectFailure: func(_ *MockExecutor, browser *MockBrowserOpener, _ *MockImageReader, _ *MockSDK) {
				browser.EXPECT().Open("https://example.test").Return(errors.New("browser failed"))
			},
			expectedError: "browser failed",
		},
		{
			name:   "refresh",
			config: common.Config{Action: common.ActionRefreshRequest},
			expectFailure: func(requestExecutor *MockExecutor, _ *MockBrowserOpener, imageReader *MockImageReader, sdk *MockSDK) {
				requestExecutor.EXPECT().
					Execute(gomock.Any(), gomock.Any()).
					Return(nil, errors.New("request failed"))
				imageReader.EXPECT().ReadFile("fail.svg").Return([]byte("<svg/>"), nil)
				sdk.EXPECT().SetImage("button-1", gomock.Any(), 0)
			},
			expectedError: "request failed",
		},
		{
			name:   "lua",
			config: common.Config{Action: common.ActionExecuteLua, ActionScript: "invalid"},
			expectFailure: func(actionExecutor *MockExecutor, _ *MockBrowserOpener, _ *MockImageReader, _ *MockSDK) {
				actionExecutor.EXPECT().
					ExecuteAction(gomock.Any(), gomock.Any()).
					Return(nil, errors.New("lua failed"))
			},
			expectedError: "lua failed",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			controller := gomock.NewController(t)
			dependencyExecutor := NewMockExecutor(controller)
			browser := NewMockBrowserOpener(controller)
			sdk := NewMockSDK(controller)
			imageReader := NewMockImageReader(controller)
			test.expectFailure(dependencyExecutor, browser, imageReader, sdk)
			sdk.EXPECT().ShowAlert("button-1")
			subject := instance.NewInstance(
				"button-1",
				dependencyExecutor,
				sdk,
				browser,
				imageReader,
			)
			require.NoError(t, subject.SetConfig(configValue(t, test.config)))

			err := subject.KeyPressed(context.Background())

			require.ErrorContains(t, err, test.expectedError)
		})
	}
}

func TestInstanceKeyPressedSuppressesOverlap(t *testing.T) {
	controller := gomock.NewController(t)
	requestExecutor := NewMockExecutor(controller)
	started := make(chan struct{})
	release := make(chan struct{})
	requestExecutor.EXPECT().
		Execute(gomock.Any(), gomock.Any()).
		DoAndReturn(func(context.Context, executor.ExecuteRequest) (*executor.ExecuteResponse, error) {
			close(started)
			<-release

			return &executor.ExecuteResponse{Response: "ready", Code: 200}, nil
		})
	sdk := NewMockSDK(controller)
	sdk.EXPECT().SetTitle("button-1", "ready", 0)
	sdk.EXPECT().SetImage("button-1", "", 0)
	subject := instance.NewInstance(
		"button-1",
		requestExecutor,
		sdk,
		NewMockBrowserOpener(controller),
		NewMockImageReader(controller),
	)
	require.NoError(
		t,
		subject.SetConfig(configValue(t, common.Config{Action: common.ActionRefreshRequest})),
	)
	firstResult := make(chan error, 1)

	go func() {
		firstResult <- subject.KeyPressed(context.Background())
	}()
	<-started
	secondErr := subject.KeyPressed(context.Background())
	close(release)
	firstErr := <-firstResult

	require.NoError(t, secondErr)
	require.NoError(t, firstErr)
}

func TestInstanceKeyPressedReleasesFlagAfterFailure(t *testing.T) {
	controller := gomock.NewController(t)
	requestExecutor := NewMockExecutor(controller)
	requestExecutor.EXPECT().
		Execute(gomock.Any(), gomock.Any()).
		Return(nil, errors.New("request failed")).
		Times(2)
	sdk := NewMockSDK(controller)
	imageReader := NewMockImageReader(controller)
	imageReader.EXPECT().ReadFile("fail.svg").Return([]byte("<svg/>"), nil).Times(2)
	sdk.EXPECT().SetImage("button-1", gomock.Any(), 0).Times(2)
	sdk.EXPECT().ShowAlert("button-1").Times(2)
	subject := instance.NewInstance(
		"button-1",
		requestExecutor,
		sdk,
		NewMockBrowserOpener(controller),
		imageReader,
	)
	require.NoError(
		t,
		subject.SetConfig(configValue(t, common.Config{Action: common.ActionRefreshRequest})),
	)

	firstErr := subject.KeyPressed(context.Background())
	secondErr := subject.KeyPressed(context.Background())

	require.ErrorContains(t, firstErr, "request failed")
	require.ErrorContains(t, secondErr, "request failed")
}

func TestInstancePollingDisabled(t *testing.T) {
	controller := gomock.NewController(t)
	requestExecutor := NewMockExecutor(controller)
	called := make(chan struct{})
	requestExecutor.EXPECT().
		Execute(gomock.Any(), gomock.Any()).
		DoAndReturn(func(context.Context, executor.ExecuteRequest) (*executor.ExecuteResponse, error) {
			close(called)

			return &executor.ExecuteResponse{Response: "ready", Code: 200}, nil
		})
	sdk := NewMockSDK(controller)
	sdk.EXPECT().SetTitle("button-1", "ready", 0)
	sdk.EXPECT().SetImage("button-1", "", 0)
	subject := instance.NewInstance(
		"button-1",
		requestExecutor,
		sdk,
		NewMockBrowserOpener(controller),
		NewMockImageReader(controller),
	)
	require.NoError(t, subject.SetConfig(configValue(t, common.Config{IntervalSeconds: 0})))

	subject.StartAsync(context.Background())
	<-called
	subject.Stop()
}

func TestInstancePollingEnabled(t *testing.T) {
	controller := gomock.NewController(t)
	requestExecutor := NewMockExecutor(controller)
	called := make(chan struct{})
	requestExecutor.EXPECT().
		Execute(gomock.Any(), gomock.Any()).
		DoAndReturn(func(context.Context, executor.ExecuteRequest) (*executor.ExecuteResponse, error) {
			close(called)

			return &executor.ExecuteResponse{Response: "ready", Code: 200}, nil
		})
	sdk := NewMockSDK(controller)
	sdk.EXPECT().SetTitle("button-1", "ready", 0)
	sdk.EXPECT().SetImage("button-1", "", 0)
	subject := instance.NewInstance(
		"button-1",
		requestExecutor,
		sdk,
		NewMockBrowserOpener(controller),
		NewMockImageReader(controller),
	)
	require.NoError(t, subject.SetConfig(configValue(t, common.Config{IntervalSeconds: 60})))

	subject.StartAsync(context.Background())
	<-called
	subject.Stop()
}

func TestInstanceInitialRefreshFailureShowsPersistentImage(t *testing.T) {
	controller := gomock.NewController(t)
	requestExecutor := NewMockExecutor(controller)
	requestExecutor.EXPECT().
		Execute(gomock.Any(), gomock.Any()).
		Return(nil, errors.New("request failed"))
	sdk := NewMockSDK(controller)
	imageReader := NewMockImageReader(controller)
	failureShown := make(chan struct{})
	imageReader.EXPECT().ReadFile("fail.svg").Return([]byte("<svg/>"), nil)
	sdk.EXPECT().SetImage("button-1", gomock.Any(), 0)
	sdk.EXPECT().ShowAlert("button-1").Do(func(string) {
		close(failureShown)
	})
	subject := instance.NewInstance(
		"button-1",
		requestExecutor,
		sdk,
		NewMockBrowserOpener(controller),
		imageReader,
	)
	require.NoError(t, subject.SetConfig(configValue(t, common.Config{})))

	subject.StartAsync(context.Background())
	<-failureShown
	subject.Stop()
}

func TestInstanceStopCancelsAction(t *testing.T) {
	controller := gomock.NewController(t)
	actionExecutor := NewMockExecutor(controller)
	initialRefresh := make(chan struct{})
	actionExecutor.EXPECT().
		Execute(gomock.Any(), gomock.Any()).
		DoAndReturn(func(context.Context, executor.ExecuteRequest) (*executor.ExecuteResponse, error) {
			close(initialRefresh)

			return &executor.ExecuteResponse{Response: "ready", Code: 200}, nil
		})
	started := make(chan struct{})
	actionExecutor.EXPECT().
		ExecuteAction(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, _ executor.ExecuteActionRequest) (*executor.ExecuteActionResponse, error) {
			close(started)
			<-ctx.Done()

			return nil, ctx.Err()
		})
	sdk := NewMockSDK(controller)
	sdk.EXPECT().SetTitle("button-1", "ready", 0)
	sdk.EXPECT().SetImage("button-1", "", 0)
	sdk.EXPECT().ShowAlert("button-1")
	subject := instance.NewInstance(
		"button-1",
		actionExecutor,
		sdk,
		NewMockBrowserOpener(controller),
		NewMockImageReader(controller),
	)
	require.NoError(
		t,
		subject.SetConfig(configValue(t, common.Config{Action: common.ActionExecuteLua})),
	)
	subject.StartAsync(context.Background())
	<-initialRefresh
	result := make(chan error, 1)

	go func() {
		result <- subject.KeyPressed(context.Background())
	}()
	<-started
	subject.Stop()
	err := <-result

	require.ErrorIs(t, err, context.Canceled)
}

func TestInstanceConfigUpdateDoesNotCancelAction(t *testing.T) {
	controller := gomock.NewController(t)
	actionExecutor := NewMockExecutor(controller)
	initialRefresh := make(chan struct{})
	actionExecutor.EXPECT().
		Execute(gomock.Any(), gomock.Any()).
		DoAndReturn(func(context.Context, executor.ExecuteRequest) (*executor.ExecuteResponse, error) {
			close(initialRefresh)

			return &executor.ExecuteResponse{Response: "ready", Code: 200}, nil
		})
	started := make(chan struct{})
	release := make(chan struct{})
	actionContextError := make(chan error, 1)
	actionExecutor.EXPECT().
		ExecuteAction(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, _ executor.ExecuteActionRequest) (*executor.ExecuteActionResponse, error) {
			close(started)
			<-release
			actionContextError <- ctx.Err()

			return &executor.ExecuteActionResponse{}, nil
		})
	sdk := NewMockSDK(controller)
	sdk.EXPECT().SetTitle("button-1", "ready", 0)
	sdk.EXPECT().SetImage("button-1", "", 0)
	subject := instance.NewInstance(
		"button-1",
		actionExecutor,
		sdk,
		NewMockBrowserOpener(controller),
		NewMockImageReader(controller),
	)
	config := common.Config{
		Action:          common.ActionExecuteLua,
		ActionScript:    "return nil",
		IntervalSeconds: 60,
	}
	require.NoError(t, subject.SetConfig(configValue(t, config)))
	subject.StartAsync(context.Background())
	<-initialRefresh
	result := make(chan error, 1)

	go func() {
		result <- subject.KeyPressed(context.Background())
	}()
	<-started
	config.ActionScript = "return 'updated'"
	require.NoError(t, subject.SetConfig(configValue(t, config)))
	close(release)
	err := <-result
	ctxErr := <-actionContextError
	subject.Stop()

	require.NoError(t, err)
	require.NoError(t, ctxErr)
}

func TestInstanceHandleResponse(t *testing.T) {
	tests := []struct {
		name     string
		config   common.Config
		response string
		expect   func(*MockSDK, *MockImageReader)
	}{
		{
			name:     "mapped text",
			config:   common.Config{ResponseMapper: map[string]string{"ok": "Online"}},
			response: "ok",
			expect: func(sdk *MockSDK, _ *MockImageReader) {
				sdk.EXPECT().SetTitle("button-1", "Online", 0)
				sdk.EXPECT().SetImage("button-1", "", 0)
			},
		},
		{
			name: "default mapping",
			config: common.Config{
				ResponseMapper: map[string]string{"ok": "Online", "*": "Unknown"},
			},
			response: "down",
			expect: func(sdk *MockSDK, _ *MockImageReader) {
				sdk.EXPECT().SetTitle("button-1", "Unknown", 0)
				sdk.EXPECT().SetImage("button-1", "", 0)
			},
		},
		{
			name: "png mapping with templated prefix",
			config: common.Config{
				TitlePrefix:        "{{.Env}}\\nStatus",
				TemplateParameters: map[string]string{"Env": "prod"},
				ResponseMapper:     map[string]string{"ok": "ok.png"},
			},
			response: "ok",
			expect: func(sdk *MockSDK, reader *MockImageReader) {
				sdk.EXPECT().SetTitle("button-1", "prod\nStatus\n", 0)
				reader.EXPECT().ReadFile("ok.png").Return([]byte("png"), nil)
				sdk.EXPECT().SetImage("button-1", "data:image/png;base64, cG5n", 0)
			},
		},
		{
			name:     "svg mapping without prefix",
			config:   common.Config{ResponseMapper: map[string]string{"ok": "ok.svg"}},
			response: "ok",
			expect: func(sdk *MockSDK, reader *MockImageReader) {
				reader.EXPECT().ReadFile("ok.svg").Return([]byte("<svg/>"), nil)
				sdk.EXPECT().SetImage("button-1", "data:image/svg+xml;charset=utf8,<svg/>", 0)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			controller := gomock.NewController(t)
			sdk := NewMockSDK(controller)
			reader := NewMockImageReader(controller)
			test.expect(sdk, reader)
			subject := instance.NewInstance(
				"button-1",
				NewMockExecutor(controller),
				sdk,
				NewMockBrowserOpener(controller),
				reader,
			)
			require.NoError(t, subject.SetConfig(configValue(t, test.config)))

			err := subject.HandleResponse(
				context.Background(),
				&executor.ExecuteResponse{Response: test.response},
			)

			require.NoError(t, err)
		})
	}
}

func TestInstanceHandleResponseFailure(t *testing.T) {
	errMissing := errors.New("missing")
	tests := []struct {
		name     string
		config   common.Config
		response string
		expect   func(*MockImageReader)
		err      string
	}{
		{
			name:     "no mapping",
			config:   common.Config{ResponseMapper: map[string]string{"ok": "Online"}},
			response: "down",
			expect:   func(*MockImageReader) {},
			err:      "no mapping found",
		},
		{
			name:     "invalid prefix template",
			config:   common.Config{TitlePrefix: "{{"},
			response: "ok",
			expect:   func(*MockImageReader) {},
			err:      "failed to execute template on prefix",
		},
		{
			name:     "missing image",
			config:   common.Config{ResponseMapper: map[string]string{"ok": "ok.png"}},
			response: "ok",
			expect: func(reader *MockImageReader) {
				reader.EXPECT().ReadFile("ok.png").Return(nil, errMissing)
			},
			err: "image file not found",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			controller := gomock.NewController(t)
			reader := NewMockImageReader(controller)
			test.expect(reader)
			subject := instance.NewInstance(
				"button-1",
				NewMockExecutor(controller),
				NewMockSDK(controller),
				NewMockBrowserOpener(controller),
				reader,
			)
			require.NoError(t, subject.SetConfig(configValue(t, test.config)))

			err := subject.HandleResponse(
				context.Background(),
				&executor.ExecuteResponse{Response: test.response},
			)

			require.ErrorContains(t, err, test.err)
		})
	}
}

func TestInstanceExecuteSingleRequest(t *testing.T) {
	controller := gomock.NewController(t)
	requestExecutor := NewMockExecutor(controller)
	sdk := NewMockSDK(controller)
	config := common.Config{Action: common.ActionRefreshRequest, ApiUrl: "https://example.test/api"}
	requestExecutor.EXPECT().Execute(gomock.Any(), executor.ExecuteRequest{Config: config}).
		Return(&executor.ExecuteResponse{Response: "ready", Code: 200}, nil)
	sdk.EXPECT().SetTitle("button-1", "ready", 0)
	sdk.EXPECT().SetImage("button-1", "", 0)
	subject := instance.NewInstance(
		"button-1",
		requestExecutor,
		sdk,
		NewMockBrowserOpener(controller),
		NewMockImageReader(controller),
	)
	require.NoError(t, subject.SetConfig(configValue(t, config)))

	err := subject.ExecuteSingleRequest(context.Background())

	require.NoError(t, err)
}

func TestInstanceExecuteSingleRequestFailure(t *testing.T) {
	controller := gomock.NewController(t)
	requestExecutor := NewMockExecutor(controller)
	errRequest := errors.New("request failed")
	requestExecutor.EXPECT().Execute(gomock.Any(), gomock.Any()).Return(nil, errRequest)
	subject := instance.NewInstance(
		"button-1",
		requestExecutor,
		NewMockSDK(controller),
		NewMockBrowserOpener(controller),
		NewMockImageReader(controller),
	)
	require.NoError(
		t,
		subject.SetConfig(configValue(t, common.Config{ApiUrl: "https://example.test/api"})),
	)

	err := subject.ExecuteSingleRequest(context.Background())

	require.ErrorIs(t, err, errRequest)
}

func configValue(t *testing.T, config common.Config) *fastjson.Value {
	data, err := json.Marshal(config)
	require.NoError(t, err)
	value, err := fastjson.ParseBytes(data)
	require.NoError(t, err)

	return value
}
