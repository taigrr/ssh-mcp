package main

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/charmbracelet/x/vt"
)

// finalOutputReader exercises the io.Reader contract that permits data and
// an error in the same read, including the command's completion marker.
type finalOutputReader struct {
	data string
	err  error
}

func (reader *finalOutputReader) Read(buffer []byte) (int, error) {
	if reader.data == "" {
		return 0, reader.err
	}
	count := copy(buffer, reader.data)
	reader.data = reader.data[count:]
	if reader.data == "" {
		return count, reader.err
	}
	return count, nil
}

func TestPumpOutputPreservesDataWithReadError(t *testing.T) {
	for _, readErr := range []error{io.EOF, errors.New("connection lost")} {
		t.Run(readErr.Error(), func(t *testing.T) {
			markers := execMarkers{begin: "test_begin", end: "test_end"}
			watcher := newExecWatcher(markers)
			session := &SSHSession{
				active:   true,
				emulator: vt.NewSafeEmulator(defaultTermWidth, defaultTermHeight),
				tap:      watcher,
			}
			payload := markers.begin + "\r\nfinal output\r\n" + markers.end + ":7\r\n"
			session.pumpOutput(&finalOutputReader{data: payload, err: readErr})

			if session.isActive() {
				t.Error("session remains active after read error")
			}
			if screen := stripANSI(renderScreen(session.emulator)); !strings.Contains(screen, "final output") {
				t.Errorf("final output missing from screen: %q", screen)
			}
			select {
			case code := <-watcher.done:
				if code != 7 {
					t.Errorf("exit code = %d, want 7", code)
				}
			default:
				t.Error("final completion marker was not delivered")
			}
			if output, ok := watcher.output(); !ok || string(output) != "final output\r\n" {
				t.Errorf("captured output = %q, %v", output, ok)
			}
		})
	}
}
