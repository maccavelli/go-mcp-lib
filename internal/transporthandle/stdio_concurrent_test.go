package transporthandle

import (
	"bytes"
	"errors"
	"io"
	"os"
	"runtime"
	"sync"
	"testing"
)

// 0036 ST10: concurrent writes through one native stream arrive whole, each
// body contiguous. StdioStreams cannot show this: two locks above the native
// stream (go-sdk's write semaphore and frameWriter's gate) already serialise
// every write that reaches it through a session.
func TestStdioStreamsNativeConcurrentWrites(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	stream, err := newNativeStream(writer, true)
	if err != nil {
		_ = writer.Close()
		t.Fatal(err)
	}
	const size = 1 << 20
	bodies := [][]byte{bytes.Repeat([]byte{'a'}, size), bytes.Repeat([]byte{'b'}, size), bytes.Repeat([]byte{'c'}, size)}
	got := make(chan []byte, 1)
	go func() {
		body, err := io.ReadAll(reader)
		if err != nil {
			t.Errorf("FAIL ST10 read: %v", err)
		}
		got <- body
	}()
	start := make(chan struct{})
	var writers sync.WaitGroup
	for _, body := range bodies {
		writers.Go(func() {
			<-start
			if _, err := stream.Write(body); err != nil {
				t.Errorf("FAIL ST10 write: %v", err)
			}
		})
	}
	close(start)
	writers.Wait()
	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
	all := <-got
	runs := 0
	for index := range all {
		if index == 0 || all[index] != all[index-1] {
			runs++
		}
	}
	if len(all) != 3*size || runs != 3 {
		t.Errorf("FAIL ST10 concurrent writes interleaved: %d bytes in %d runs, want %d bytes in 3", len(all), runs, 3*size)
	}
}

// 0036 ST14: a read or a write pending when the stream closes returns
// os.ErrClosed on every OS, which the frame reader treats as a clean local
// close, so Shutdown returns nil.
func TestStdioStreamsCloseError(t *testing.T) {
	for _, leg := range []struct {
		name    string
		writing bool
	}{{"read", false}, {"write", true}} {
		t.Run(leg.name, func(t *testing.T) {
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				_ = reader.Close()
				_ = writer.Close()
			}()
			file, body := reader, make([]byte, 1)
			if leg.writing {
				// Nothing reads the pipe, so this write cannot finish.
				file, body = writer, make([]byte, 1<<20)
			}
			stream, err := newNativeStream(file, false)
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				var err error
				if leg.writing {
					_, err = stream.Write(body)
				} else {
					_, err = stream.Read(body)
				}
				done <- err
			}()
			// Close only once the transfer is under way, so the error is the
			// cancelled operation's and not the refusal of a closed stream.
			for !nativeCallPending(stream) {
				select {
				case err := <-done:
					t.Fatalf("FAIL ST14 %s returned before Close: %v", leg.name, err)
				default:
					runtime.Gosched()
				}
			}
			if err := stream.Close(); err != nil {
				t.Errorf("FAIL ST14 %s close: %v", leg.name, err)
			}
			if err := <-done; !errors.Is(err, os.ErrClosed) {
				t.Errorf("FAIL ST14 pending %s returned %v, want os.ErrClosed", leg.name, err)
			}
		})
	}
}
