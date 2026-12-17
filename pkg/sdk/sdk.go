package sdk

import (
	"sync"

	"meow.tf/streamdeck/sdk"
)

// SDK adapts the meow.tf Stream Deck SDK. One SDK must be shared by all key
// instances.
type SDK struct {
	// mu serializes writes to the Stream Deck websocket. The meow.tf SDK
	// writes to a single gorilla websocket connection without locking, and
	// gorilla allows only one concurrent writer. Key instances poll in their
	// own goroutines, so unsynchronized writes interleave frames (Stream Deck
	// then drops the plugin) or panic with "concurrent write to websocket
	// connection".
	mu sync.Mutex
}

func NewSDK() *SDK {
	return &SDK{}
}

func (s *SDK) ShowAlert(ctxID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sdk.ShowAlert(ctxID)
}

func (s *SDK) ShowOk(ctxID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sdk.ShowOk(ctxID)
}

func (s *SDK) SetTitle(ctxID string, title string, target int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sdk.SetTitle(ctxID, title, target)
}

func (s *SDK) SetImage(ctxID string, imageData string, target int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sdk.SetImage(ctxID, imageData, target)
}
