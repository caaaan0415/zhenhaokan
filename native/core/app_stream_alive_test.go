package core

import "testing"

func TestNativeStreamServerDetectsDeadListener(t *testing.T) {
	stream, err := newNativeStreamServer(&Downloader{})
	if err != nil {
		t.Fatal(err)
	}
	if !stream.nativeAlive() {
		t.Fatal("fresh server should be alive")
	}
	_ = stream.server.Close()
	if stream.nativeAlive() {
		t.Fatal("closed server should be reported dead")
	}
}
