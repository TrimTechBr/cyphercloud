package azure

import "testing"

func TestNew_ReturnsUsableProvider(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatalf("New() returned error: %v", err)
	}
	if p == nil {
		t.Fatal("New() returned nil provider")
	}
	if p.resourceGraph == nil {
		t.Error("resourceGraph client is nil")
	}
	if p.subscriptions == nil {
		t.Error("subscriptions client is nil")
	}
}
