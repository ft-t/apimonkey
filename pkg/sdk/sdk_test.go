package sdk_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ft-t/apimonkey/pkg/sdk"
)

// Without an open Stream Deck connection every write panics. Sharing one SDK
// across the subtests proves each panic releases the write lock.
func TestSDKReleasesLockAfterFailedWrite(t *testing.T) {
	subject := sdk.NewSDK()
	tests := []struct {
		name  string
		write func()
	}{
		{name: "ShowAlert", write: func() { subject.ShowAlert("ctxID") }},
		{name: "ShowOk", write: func() { subject.ShowOk("ctxID") }},
		{name: "SetTitle", write: func() { subject.SetTitle("ctxID", "title", 0) }},
		{name: "SetImage", write: func() { subject.SetImage("ctxID", "imageData", 0) }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Panics(t, test.write)
		})
	}
}
