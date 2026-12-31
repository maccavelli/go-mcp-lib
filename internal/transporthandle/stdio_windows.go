package transporthandle

import (
	"errors"
	"io"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"
)

var cancelSynchronousIO = windows.NewLazySystemDLL("kernel32.dll").NewProc("CancelSynchronousIo")

type nativeCall struct {
	thread windows.Handle
	done   chan struct{}
}

// nativeStream owns a duplicated handle. Each synchronous operation pins its
// thread until cancellation and cleanup finish; no unrelated thread IO is canceled.
type nativeStream struct {
	handle windows.Handle
	owned  *os.File
	mu     sync.Mutex
	state  sync.Mutex
	active *nativeCall
	closed atomic.Bool
	once   sync.Once
	err    error
}

func newNativeStream(file *os.File, owned bool) (*nativeStream, error) {
	raw, err := file.SyscallConn()
	if err != nil {
		return nil, err
	}
	stream := &nativeStream{}
	var acquired error
	err = raw.Control(func(handle uintptr) {
		process := windows.CurrentProcess()
		acquired = windows.DuplicateHandle(process, windows.Handle(handle), process, &stream.handle, 0, false, windows.DUPLICATE_SAME_ACCESS)
	})
	if err = errors.Join(err, acquired); err != nil {
		return nil, err
	}
	if owned {
		stream.owned = file
	}
	return stream, nil
}

func (s *nativeStream) transfer(body []byte, writing bool) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed.Load() {
		return 0, os.ErrClosed
	}
	if len(body) == 0 {
		return 0, nil
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	thread, err := windows.OpenThread(windows.THREAD_TERMINATE, false, windows.GetCurrentThreadId())
	if err != nil {
		return 0, err
	}
	call := &nativeCall{thread: thread, done: make(chan struct{})}
	s.state.Lock()
	if s.closed.Load() {
		s.state.Unlock()
		return 0, errors.Join(os.ErrClosed, windows.CloseHandle(thread))
	}
	s.active = call
	s.state.Unlock()
	defer func() {
		s.state.Lock()
		s.active = nil
		s.err = errors.Join(s.err, windows.CloseHandle(thread))
		close(call.done)
		s.state.Unlock()
	}()
	var n uint32
	if writing {
		err = windows.WriteFile(s.handle, body, &n, nil)
	} else {
		err = windows.ReadFile(s.handle, body, &n, nil)
		if errors.Is(err, windows.ERROR_BROKEN_PIPE) || err == nil && n == 0 {
			err = io.EOF
		}
	}
	// A transfer that fails once Close has begun was cancelled by it: report
	// os.ErrClosed, as unix does, so the session ends as a local close.
	if err != nil && s.closed.Load() {
		err = os.ErrClosed
	}
	return int(n), err
}

func (s *nativeStream) Read(body []byte) (int, error)  { return s.transfer(body, false) }
func (s *nativeStream) Write(body []byte) (int, error) { return s.transfer(body, true) }

func (s *nativeStream) Close() error {
	s.once.Do(func() {
		s.closed.Store(true)
		// Repeated cancellation covers the race where close wins immediately
		// before ReadFile/WriteFile enters the kernel. The active thread stays
		// pinned and protected from handle reuse until its done signal.
		for {
			s.state.Lock()
			call := s.active
			if call == nil {
				s.state.Unlock()
				break
			}
			ok, _, err := cancelSynchronousIO.Call(uintptr(call.thread))
			if ok == 0 && !errors.Is(err, windows.ERROR_NOT_FOUND) {
				s.err = errors.Join(s.err, err)
			}
			s.state.Unlock()
			select {
			case <-call.done:
			case <-time.After(time.Millisecond):
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.err = errors.Join(s.err, windows.CloseHandle(s.handle))
		if s.owned != nil {
			s.err = errors.Join(s.err, s.owned.Close())
		}
	})
	return s.err
}
