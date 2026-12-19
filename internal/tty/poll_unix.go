//go:build unix

package tty

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// waitReadable blocks until fd has data to read or timeout passes, in which
// case it returns os.ErrDeadlineExceeded. It waits with select(2), not
// poll(2): macOS's poll can't watch /dev/tty (it answers POLLNVAL at once),
// and the shell widget talks to the terminal through /dev/tty. A descriptor
// select can't watch fails with an error rather than reading as ready, so the
// read that follows never blocks on a terminal that never answers.
func waitReadable(fd int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return os.ErrDeadlineExceeded
		}
		var set unix.FdSet
		set.Set(fd)
		tv := unix.NsecToTimeval(remaining.Nanoseconds())
		n, err := unix.Select(fd+1, &set, nil, nil, &tv)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
	}
}
