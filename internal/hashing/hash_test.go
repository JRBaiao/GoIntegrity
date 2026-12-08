package hashing

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestSHA256(t *testing.T) {
	for _, test := range []struct{ input, want string }{
		{"", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{"abc", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
	} {
		got, err := SHA256(context.Background(), strings.NewReader(test.input))
		if err != nil || got != test.want {
			t.Fatalf("SHA256(%q) = %q, %v; want %q", test.input, got, err, test.want)
		}
	}
}

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func TestReadErrorAndCancellation(t *testing.T) {
	if _, err := SHA256(context.Background(), brokenReader{}); err == nil {
		t.Fatal("expected read error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := SHA256(ctx, strings.NewReader("abc")); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
