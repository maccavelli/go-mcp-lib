//go:build darwin || linux

package transporthandle

import (
	"errors"
	"io"
	"os"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

// nativeStream owns a duplicate and a private poll wake pipe. Stdio exclusively
// uses the protocol streams until Close; original descriptor flags are restored
// before borrowed output is returned to the application.
type nativeStream struct {
	fd     int
	wake   [2]int
	flags  int
	owned  *os.File
	mu     sync.Mutex
	closed atomic.Bool
	once   sync.Once
	err    error
}

func newNativeStream(file *os.File, owned bool) (*nativeStream, error) {
	raw, err := file.SyscallConn()
	if err != nil {
		return nil, err
	}
	stream := &nativeStream{fd: -1, wake: [2]int{-1, -1}}
	var acquired error
	err = raw.Control(func(fd uintptr) {
		stream.fd, acquired = unix.Dup(int(fd))
		if acquired == nil {
			unix.CloseOnExec(stream.fd)
			stream.flags, acquired = unix.FcntlInt(uintptr(stream.fd), unix.F_GETFL, 0)
		}
	})
	if err = errors.Join(err, acquired); err != nil {
		if stream.fd >= 0 {
			err = errors.Join(err, unix.Close(stream.fd))
		}
		return nil, err
	}
	if err = unix.Pipe(stream.wake[:]); err != nil {
		return nil, errors.Join(err, unix.Close(stream.fd))
	}
	for _, fd := range stream.wake {
		unix.CloseOnExec(fd)
		if err = unix.SetNonblock(fd, true); err != nil {
			return nil, errors.Join(err, unix.Close(stream.fd), unix.Close(stream.wake[0]), unix.Close(stream.wake[1]))
		}
	}
	if err = unix.SetNonblock(stream.fd, true); err != nil {
		return nil, errors.Join(err, unix.Close(stream.fd), unix.Close(stream.wake[0]), unix.Close(stream.wake[1]))
	}
	if owned {
		stream.owned = file
	}
	return stream, nil
}

func (s *nativeStream) transfer(body []byte, writing bool) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(body) == 0 {
		return 0, nil
	}
	event := int16(unix.POLLIN)
	if writing {
		event = unix.POLLOUT
	}
	poll := []unix.PollFd{{Fd: int32(s.fd), Events: event}, {Fd: int32(s.wake[0]), Events: unix.POLLIN}}
	total := 0
	for {
		if s.closed.Load() {
			return total, os.ErrClosed
		}
		if _, err := unix.Poll(poll, -1); err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return total, err
		}
		if s.closed.Load() || poll[1].Revents != 0 {
			return total, os.ErrClosed
		}
		var n int
		var err error
		if writing {
			n, err = unix.Write(s.fd, body[total:])
		} else {
			n, err = unix.Read(s.fd, body)
		}
		if errors.Is(err, unix.EINTR) || errors.Is(err, unix.EAGAIN) {
			continue
		}
		if n > 0 {
			total += n
		}
		if err != nil {
			return total, err
		}
		if !writing {
			if n == 0 {
				return 0, io.EOF
			}
			return total, nil
		}
		if total == len(body) {
			return total, nil
		}
		if n == 0 {
			return total, io.ErrShortWrite
		}
	}
}

func (s *nativeStream) Read(body []byte) (int, error)  { return s.transfer(body, false) }
func (s *nativeStream) Write(body []byte) (int, error) { return s.transfer(body, true) }

func (s *nativeStream) Close() error {
	s.once.Do(func() {
		s.closed.Store(true)
		_, wakeErr := unix.Write(s.wake[1], []byte{1})
		s.mu.Lock()
		defer s.mu.Unlock()
		flags, flagErr := unix.FcntlInt(uintptr(s.fd), unix.F_GETFL, 0)
		if flagErr == nil {
			_, flagErr = unix.FcntlInt(uintptr(s.fd), unix.F_SETFL, flags&^unix.O_NONBLOCK|s.flags&unix.O_NONBLOCK)
		}
		s.err = errors.Join(wakeErr, flagErr, unix.Close(s.fd), unix.Close(s.wake[0]), unix.Close(s.wake[1]))
		if s.owned != nil {
			s.err = errors.Join(s.err, s.owned.Close())
		}
	})
	return s.err
}
