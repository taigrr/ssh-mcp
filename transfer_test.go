package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"

	"testing"

	"github.com/pkg/sftp"
)

func TestUploadSessionNotFound(t *testing.T) {
	mgr := NewSSHManager(nil)
	_, err := mgr.Upload("nonexistent", "/tmp/foo", "/tmp/bar")
	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound, got: %v", err)
	}
}

func TestDownloadSessionNotFound(t *testing.T) {
	mgr := NewSSHManager(nil)
	_, err := mgr.Download("nonexistent", "/tmp/foo", "/tmp/bar")
	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound, got: %v", err)
	}
}

func TestUploadInactiveSession(t *testing.T) {
	mgr := NewSSHManager(nil)

	mgr.mu.Lock()
	mgr.sessions["test"] = &SSHSession{active: false}
	mgr.mu.Unlock()

	_, err := mgr.Upload("test", "/tmp/foo", "/tmp/bar")
	if !errors.Is(err, ErrSessionInactive) {
		t.Fatalf("expected ErrSessionInactive, got: %v", err)
	}
}

func TestDownloadInactiveSession(t *testing.T) {
	mgr := NewSSHManager(nil)

	mgr.mu.Lock()
	mgr.sessions["test"] = &SSHSession{active: false}
	mgr.mu.Unlock()

	_, err := mgr.Download("test", "/tmp/foo", "/tmp/bar")
	if !errors.Is(err, ErrSessionInactive) {
		t.Fatalf("expected ErrSessionInactive, got: %v", err)
	}
}

func TestTransferErrorTyped(t *testing.T) {
	inner := errors.New("disk full")
	wrapped := fmt.Errorf("transfer wrapper: %w", &TransferError{
		Op:          "upload",
		Transferred: 7,
		Path:        "/tmp/big",
		Err:         inner,
	})

	te, ok := errors.AsType[*TransferError](wrapped)
	if !ok {
		t.Fatalf("expected to extract *TransferError via errors.AsType, got: %v", wrapped)
	}
	if te.Transferred != 7 || te.Path != "/tmp/big" || te.Op != "upload" {
		t.Fatalf("unexpected fields: %+v", te)
	}
	if !errors.Is(wrapped, inner) {
		t.Fatalf("expected errors.Is to find inner cause through TransferError.Unwrap")
	}
}

func TestDownloadDirNormalizedRoot(t *testing.T) {
	for _, suffix := range []string{"", "/", "/.", "//"} {
		t.Run("root"+suffix, func(t *testing.T) {
			remoteRoot := t.TempDir()
			if err := os.MkdirAll(filepath.Join(remoteRoot, "nested"), 0o755); err != nil {
				t.Fatal(err)
			}
			const content = "downloaded contents"
			if err := os.WriteFile(filepath.Join(remoteRoot, "nested", "file.txt"), []byte(content), 0o640); err != nil {
				t.Fatal(err)
			}
			serverConn, clientConn := net.Pipe()
			server, err := sftp.NewServer(serverConn)
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan struct{})
			go func() { defer close(done); _ = server.Serve() }()
			t.Cleanup(func() { _ = clientConn.Close(); _ = server.Close(); <-done })
			client, err := sftp.NewClientPipe(clientConn, clientConn)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()

			localRoot := t.TempDir()
			count, err := downloadDir(client, filepath.ToSlash(remoteRoot)+suffix, localRoot)
			if err != nil {
				t.Fatal(err)
			}
			if count != 1 {
				t.Fatalf("downloaded %d files, want 1", count)
			}
			data, err := os.ReadFile(filepath.Join(localRoot, "nested", "file.txt"))
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != content {
				t.Fatalf("content = %q, want %q", data, content)
			}
		})
	}
}
