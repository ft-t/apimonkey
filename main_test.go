package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
)

func TestStartKeyPressDoesNotBlockCaller(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	completed := make(chan struct{})
	var finished atomic.Bool
	keyPress := func(context.Context, string) error {
		close(started)
		<-release
		finished.Store(true)
		close(completed)

		return nil
	}

	startKeyPress(context.Background(), "button-1", keyPress)
	<-started
	close(release)
	<-completed

	assert.True(t, finished.Load())
}

func TestStartKeyPressLogsFailure(t *testing.T) {
	tests := []struct {
		name     string
		keyPress keyPressFunc
		expected string
	}{
		{
			name:     "returned error",
			keyPress: func(context.Context, string) error { return errors.New("request failed") },
			expected: `{"level":"error","error":"request failed","message":"error handling key press"}` + "\n",
		},
		{
			name:     "panic with error",
			keyPress: func(context.Context, string) error { panic(errors.New("boom")) },
			expected: `{"level":"error","error":"boom"}` + "\n",
		},
		{
			name:     "panic with value",
			keyPress: func(context.Context, string) error { panic("boom") },
			expected: `{"level":"error","message":"boom"}` + "\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			logs := make(logWriter, 1)
			logger := zerolog.New(logs)
			previous := lg
			lg = logger
			t.Cleanup(func() { lg = previous })

			startKeyPress(logger.WithContext(context.Background()), "button-1", test.keyPress)

			assert.Equal(t, test.expected, <-logs)
		})
	}
}

type logWriter chan string

func (w logWriter) Write(p []byte) (int, error) {
	w <- string(p)

	return len(p), nil
}
