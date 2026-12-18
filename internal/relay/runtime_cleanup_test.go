package relay

import (
	"os"
	"syscall"
	"testing"
)

func TestGroupCleanupRequiresConfirmedExit(t *testing.T) {
	unexpected := func() error {
		t.Fatal("unexpected process probe")
		return nil
	}
	for _, err := range []error{nil, syscall.EINVAL} {
		if got := groupSignalResult(err, unexpected); got != err {
			t.Fatalf("signal result changed from %v to %v", err, got)
		}
	}
	if groupSignalResult(syscall.ESRCH, unexpected) != os.ErrProcessDone {
		t.Fatal("missing process group")
	}
	calls := 0
	if groupSignalResult(syscall.EPERM, func() error {
		calls++
		if calls == 1 {
			return syscall.EPERM
		}
		return syscall.ESRCH
	}) != os.ErrProcessDone || calls != 2 {
		t.Fatal("did not confirm a disappearing process group")
	}
	for _, result := range []error{nil, syscall.EPERM} {
		if groupSignalResult(syscall.EPERM, func() error { return result }) != syscall.EPERM {
			t.Fatal("a live or inaccessible process group must block cleanup")
		}
	}
}
