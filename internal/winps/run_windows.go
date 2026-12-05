//go:build windows

// Package winps runs fixed PowerShell programs without a visible console.
package winps

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
)

// Run passes data through stdin, never command interpolation or command-line secrets.
func Run(ctx context.Context, script string, input, output any) error {
	raw, err := json.Marshal(input)
	if err != nil {
		return err
	}
	// Windows PowerShell serializes uncaught errors as CLIXML under
	// -EncodedCommand. Catch at the process boundary and write only the message;
	// JSON input remains data and script source/passwords are not echoed.
	program := "$ErrorActionPreference='Stop'; $ProgressPreference='SilentlyContinue'; [Console]::InputEncoding = [System.Text.UTF8Encoding]::new($false); [Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false); try { $inputData = [Console]::In.ReadToEnd() | ConvertFrom-Json;\n" + script + "\n} catch { [Console]::Error.WriteLine($_.Exception.Message); exit 1 }"
	units := utf16.Encode([]rune(program))
	b := make([]byte, len(units)*2)
	for i, u := range units {
		binary.LittleEndian.PutUint16(b[i*2:], u)
	}
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	cmd.Stdin = bytes.NewReader(raw)
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("Windows networking operation failed: %s", message)
	}
	if output != nil {
		if err := json.Unmarshal(bytes.TrimPrefix(out.Bytes(), []byte{0xef, 0xbb, 0xbf}), output); err != nil {
			return fmt.Errorf("invalid Windows networking response: %w", err)
		}
	}
	return nil
}
