package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/chinameok/mihomo-encrypted-subscription-adapter/internal/credentials"
)

func TestReadSecretNonTTY(t *testing.T) {
	t.Setenv("PATH", "")

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	if _, err := w.WriteString("  synthetic-pipe-secret  \n"); err != nil {
		w.Close()
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	var promptOut bytes.Buffer
	got, err := readSecretFrom(r, &promptOut, "Password: ")
	if err != nil {
		t.Fatalf("readSecretFrom returned error: %v", err)
	}
	if got != "synthetic-pipe-secret" {
		t.Fatalf("got %q, want %q", got, "synthetic-pipe-secret")
	}
	if promptOut.String() != "Password: " {
		t.Fatalf("prompt output = %q, want %q", promptOut.String(), "Password: ")
	}
	if strings.Contains(promptOut.String(), "synthetic-pipe-secret") {
		t.Fatalf("secret leaked into prompt output")
	}
}

func TestReadSecretNonTTYEmptyEOF(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	var promptOut bytes.Buffer
	if _, err := readSecretFrom(r, &promptOut, "Password: "); err == nil || !strings.Contains(err.Error(), "no input") {
		t.Fatalf("got error %v, want no input", err)
	}
}

func TestReadSecretTTYUsesTermReadPassword(t *testing.T) {
	t.Setenv("PATH", "")

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()

	origIsTerminal := isTerminal
	origReadPassword := readPassword
	t.Cleanup(func() {
		isTerminal = origIsTerminal
		readPassword = origReadPassword
	})

	buf := []byte("  synthetic-tty-secret \r\n")
	var gotFD int
	isTerminal = func(fd int) bool {
		return fd == int(r.Fd())
	}
	readPassword = func(fd int) ([]byte, error) {
		gotFD = fd
		return buf, nil
	}

	var promptOut bytes.Buffer
	got, err := readSecretFrom(r, &promptOut, "Password: ")
	if err != nil {
		t.Fatalf("readSecretFrom returned error: %v", err)
	}
	if gotFD != int(r.Fd()) {
		t.Fatalf("readPassword fd = %d, want %d", gotFD, int(r.Fd()))
	}
	if got != "synthetic-tty-secret" {
		t.Fatalf("got %q, want %q", got, "synthetic-tty-secret")
	}
	if promptOut.String() != "Password: \n" {
		t.Fatalf("prompt output = %q, want %q", promptOut.String(), "Password: \n")
	}
	for i, b := range buf {
		if b != 0 {
			t.Fatalf("password buffer byte %d was not cleared", i)
		}
	}
}

func TestReadSecretTTYErrors(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()

	origIsTerminal := isTerminal
	origReadPassword := readPassword
	t.Cleanup(func() {
		isTerminal = origIsTerminal
		readPassword = origReadPassword
	})

	isTerminal = func(int) bool { return true }

	t.Run("eof maps to no input", func(t *testing.T) {
		readPassword = func(int) ([]byte, error) {
			return nil, io.EOF
		}
		var promptOut bytes.Buffer
		if _, err := readSecretFrom(r, &promptOut, "Password: "); err == nil || !strings.Contains(err.Error(), "no input") {
			t.Fatalf("got error %v, want no input", err)
		}
	})

	t.Run("terminal error is wrapped without secret", func(t *testing.T) {
		buf := []byte("synthetic-partial")
		readPassword = func(int) ([]byte, error) {
			return buf, errors.New("termios failure")
		}
		var promptOut bytes.Buffer
		_, err := readSecretFrom(r, &promptOut, "Password: ")
		if err == nil || !strings.Contains(err.Error(), "hide terminal input") {
			t.Fatalf("got error %v, want hide terminal input", err)
		}
		if strings.Contains(err.Error(), "synthetic-partial") {
			t.Fatalf("error leaked secret: %v", err)
		}
		for i, b := range buf {
			if b != 0 {
				t.Fatalf("partial buffer byte %d was not cleared", i)
			}
		}
	})
}

func TestSetPasswordCommandWithoutSttyKeepsMode0600(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MEOK_SUBSCRIPTION_ADAPTER_DIR", dir)
	t.Setenv("PATH", "")

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteString("synthetic-cli-secret\n"); err != nil {
		r.Close()
		w.Close()
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		r.Close()
		t.Fatal(err)
	}

	origStdin := os.Stdin
	os.Stdin = r
	t.Cleanup(func() {
		os.Stdin = origStdin
		_ = r.Close()
	})

	if err := run([]string{"set-password"}); err != nil {
		t.Fatalf("run(set-password) returned error: %v", err)
	}

	store := credentials.FileStore{Dir: dir}
	got, err := store.Get("password")
	if err != nil || got != "synthetic-cli-secret" {
		t.Fatalf("stored credential = %q, %v", got, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(dir, "password"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("credential file mode = %o, want 0600", info.Mode().Perm())
		}
	}
}
