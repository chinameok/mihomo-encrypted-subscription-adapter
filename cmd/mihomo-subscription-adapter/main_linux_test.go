//go:build linux

package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

const (
	linuxTIOCGPTN   = 0x80045430
	linuxTIOCSPTLCK = 0x40045431
)

func openLinuxPTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	ptmx, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("unable to open /dev/ptmx: %v", err)
	}
	var ptyNum uint32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, ptmx.Fd(), linuxTIOCGPTN, uintptr(unsafe.Pointer(&ptyNum))); errno != 0 {
		_ = ptmx.Close()
		t.Skipf("TIOCGPTN failed: %v", errno)
	}
	var unlock int32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, ptmx.Fd(), linuxTIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); errno != 0 {
		_ = ptmx.Close()
		t.Skipf("TIOCSPTLCK failed: %v", errno)
	}
	slavePath := fmt.Sprintf("/dev/pts/%d", ptyNum)
	pts, err := os.OpenFile(slavePath, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		_ = ptmx.Close()
		t.Skipf("unable to open %s: %v", slavePath, err)
	}
	t.Cleanup(func() {
		_ = pts.Close()
		_ = ptmx.Close()
	})
	return ptmx, pts
}

func getTermios(fd uintptr) (syscall.Termios, error) {
	var termios syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TCGETS, uintptr(unsafe.Pointer(&termios)))
	if errno != 0 {
		return termios, errno
	}
	return termios, nil
}

func TestReadSecretRealPTYHidesEchoWithoutStty(t *testing.T) {
	t.Setenv("PATH", "")

	master, slave := openLinuxPTY(t)
	slaveFD := slave.Fd()
	if !isTerminal(int(slaveFD)) {
		t.Fatalf("expected PTY slave fd %d to be detected as terminal", slaveFD)
	}

	before, err := getTermios(slaveFD)
	if err != nil {
		t.Fatalf("TCGETS before read: %v", err)
	}
	if before.Lflag&syscall.ECHO == 0 {
		t.Fatalf("expected PTY ECHO enabled initially")
	}

	const secret = "synthetic-pty-secret"
	errCh := make(chan error, 1)
	go func() {
		// Wait until readSecretFrom disables ECHO on the PTY slave so the
		// write never races ahead of term.ReadPassword.
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			cur, err := getTermios(slaveFD)
			if err == nil && cur.Lflag&syscall.ECHO == 0 {
				break
			}
			time.Sleep(time.Millisecond)
		}
		_, err := master.WriteString(secret + "\n")
		errCh <- err
	}()

	var promptOut bytes.Buffer
	got, err := readSecretFrom(slave, &promptOut, "Password: ")
	if writeErr := <-errCh; writeErr != nil {
		t.Fatalf("write to PTY master: %v", writeErr)
	}
	if err != nil {
		t.Fatalf("readSecretFrom on PTY returned error: %v", err)
	}
	if got != secret {
		t.Fatalf("got %q, want %q", got, secret)
	}
	if promptOut.String() != "Password: \n" {
		t.Fatalf("prompt output = %q, want %q", promptOut.String(), "Password: \n")
	}

	after, err := getTermios(slaveFD)
	if err != nil {
		t.Fatalf("TCGETS after read: %v", err)
	}
	if after.Lflag&syscall.ECHO == 0 {
		t.Fatalf("expected PTY ECHO restored after readSecretFrom")
	}

	// Capture masterFD once before setting O_NONBLOCK; calling master.Fd()
	// again would reset the descriptor back to blocking mode.
	masterFD := int(master.Fd())
	if err := syscall.SetNonblock(masterFD, true); err != nil {
		t.Fatalf("set nonblock on PTY master: %v", err)
	}
	buf := make([]byte, 256)
	n, _ := syscall.Read(masterFD, buf)
	if n > 0 && strings.Contains(string(buf[:n]), secret) {
		t.Fatalf("PTY echoed secret back to master")
	}
}
