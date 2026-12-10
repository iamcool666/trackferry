package xiaomi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConversationsPreservesCode999(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/device_profile/v2/conversation" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":999,"message":"","data":null}`))
	}))
	defer server.Close()

	client := NewClient(Endpoints{UserProfile: server.URL})
	_, err := client.Conversations(context.Background(), Session{
		UserID: "user", ServiceToken: "token", DeviceID: "client",
	}, "speaker", "LX06", 5)
	var xe *Error
	if !errors.As(err, &xe) {
		t.Fatalf("expected classified Xiaomi error, got %v", err)
	}
	if xe.Code != 999 || !Hiccup(err) {
		t.Fatalf("code 999 was not preserved/classified: %#v", xe)
	}
	if Hiccup(&Error{Kind: KindUpstream, Code: 123}) {
		t.Fatal("ordinary upstream error misclassified as code 999")
	}
}
