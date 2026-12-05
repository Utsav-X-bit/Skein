//go:build windows

package hotspot

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

type nativeResponse struct {
	Ready  bool    `json:"ready"`
	Status *Status `json:"status"`
	Error  string  `json:"error"`
}
type nativeApplicationError struct{ message string }

func (e *nativeApplicationError) Error() string { return e.message }

type nativeProcess struct {
	cmd     *exec.Cmd
	input   io.WriteCloser
	scanner *bufio.Scanner
	done    chan struct{}
	job     windows.Handle
	once    sync.Once
}

func startNativeProcess(ctx context.Context, program, source string) (*nativeProcess, error) {
	units := utf16.Encode([]rune(program))
	bytes := make([]byte, len(units)*2)
	for i, v := range units {
		binary.LittleEndian.PutUint16(bytes[2*i:], v)
	}
	encoded := base64.StdEncoding.EncodeToString(bytes)
	if len(encoded) > 30000 {
		return nil, errors.New("native hotspot program exceeds the Windows command-line limit")
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("create hotspot process lifetime: %w", err)
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	// WinRT callbacks must keep running while the protocol waits for stdin.
	// Use the same multithreaded apartment as Microsoft's classic desktop sample.
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Mta", "-EncodedCommand", encoded)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	input, err := cmd.StdinPipe()
	if err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		windows.CloseHandle(job)
		return nil, err
	}
	cmd.Stderr = io.Discard // protocol reports bounded messages; never print inputs
	if err = cmd.Start(); err != nil {
		input.Close()
		output.Close()
		windows.CloseHandle(job)
		return nil, err
	}
	p := &nativeProcess{cmd: cmd, input: input, scanner: bufio.NewScanner(output), done: make(chan struct{}), job: job}
	p.scanner.Buffer(make([]byte, 4096), 256*1024)
	go func() { _ = cmd.Wait(); close(p.done) }()
	handle, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, handle)
		windows.CloseHandle(handle)
	}
	if err != nil {
		p.abort()
		return nil, fmt.Errorf("bind hotspot lifetime to Skein: %w", err)
	}
	response, err := p.exchange(ctx, struct {
		Source string `json:"source"`
	}{source})
	if err != nil {
		p.abort()
		return nil, err
	}
	if !response.Ready {
		p.abort()
		return nil, errors.New("native hotspot did not initialize")
	}
	return p, nil
}
func (p *nativeProcess) exchange(ctx context.Context, request any) (nativeResponse, error) {
	type result struct {
		response nativeResponse
		err      error
	}
	completed := make(chan result, 1)
	go func() {
		if err := json.NewEncoder(p.input).Encode(request); err != nil {
			completed <- result{err: errors.New("native hotspot host closed")}
			return
		}
		if !p.scanner.Scan() {
			completed <- result{err: errors.New("native hotspot host stopped responding")}
			return
		}
		var response nativeResponse
		if err := json.Unmarshal(p.scanner.Bytes(), &response); err != nil {
			completed <- result{err: errors.New("invalid native hotspot response")}
			return
		}
		if response.Error != "" {
			completed <- result{err: &nativeApplicationError{response.Error}}
			return
		}
		completed <- result{response: response}
	}()
	select {
	case result := <-completed:
		return result.response, result.err
	case <-ctx.Done():
		p.abort()
		return nativeResponse{}, ctx.Err()
	}
}
func (p *nativeProcess) abort() {
	p.once.Do(func() { p.input.Close(); _ = windows.CloseHandle(p.job); _ = p.cmd.Process.Kill() })
}
