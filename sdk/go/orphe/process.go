package orphe

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ManagedNode owns a child orphe-core sidecar process started in --embedded mode.
type ManagedNode struct {
	*Client
	Ready ReadyInfo

	cmd       *exec.Cmd
	stdinPipe io.WriteCloser
	waitCh    chan error
	closeOnce sync.Once
}

// StartManaged launches a prebuilt orphe-core binary in embedded sidecar mode,
// waits for the JSON ready signal, and returns a connected Client.
func StartManaged(ctx context.Context, opts LaunchOptions) (*ManagedNode, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(opts.Relay) == "" {
		return nil, errors.New("relay address is required (LaunchOptions.Relay)")
	}
	if strings.TrimSpace(opts.Identification) == "" {
		return nil, errors.New("identification address is required (LaunchOptions.Identification)")
	}
	bin := opts.BinaryPath
	if bin == "" {
		bin = "orphe-core"
	}
	timeout := opts.StartTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}

	args := []string{"start", "--embedded", "--watch-stdin"}
	if opts.StateDir != "" {
		args = append(args, "--state", opts.StateDir)
	}
	if opts.ListenIP != "" {
		args = append(args, "--listen", opts.ListenIP)
	}
	if opts.ListenPort > 0 {
		args = append(args, "--port", strconv.Itoa(opts.ListenPort))
	}
	if opts.Advertise != "" {
		args = append(args, "--advertise", opts.Advertise)
	}
	if opts.Relay != "" {
		args = append(args, "--relay", opts.Relay)
	}
	if opts.Identification != "" {
		args = append(args, "--identification", opts.Identification)
	}
	if opts.UDPMode != "" {
		args = append(args, "--udp-mode", opts.UDPMode)
	}
	if opts.MDNS {
		args = append(args, "--mdns")
	}
	if opts.DHT {
		args = append(args, "--dht")
	}
	if opts.LowMemory {
		args = append(args, "--low-memory")
	}
	if opts.MemLimitMB > 0 {
		args = append(args, "--mem-limit-mb", strconv.Itoa(opts.MemLimitMB))
	}
	if opts.Bootstrap != "" {
		args = append(args, "--bootstrap", opts.Bootstrap)
	}
	if opts.Pair != "" {
		args = append(args, "--pair", opts.Pair)
	}
	if opts.APIListen != "" {
		args = append(args, "--api-listen", opts.APIListen)
	}

	cmd := exec.Command(bin, args...)
	if opts.APIToken != "" {
		cmd.Env = append(os.Environ(), "ORPHE_CORE_API_TOKEN="+opts.APIToken)
	}
	stdinPipe, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start orphe-core sidecar: %w", err)
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	readyCh := make(chan ReadyInfo, 1)
	scanErrCh := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(stdoutPipe)
		scanner.Buffer(make([]byte, 4096), 256*1024)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if !strings.HasPrefix(line, "{") {
				continue
			}
			var info ReadyInfo
			if json.Unmarshal([]byte(line), &info) == nil && info.Event == "ready" {
				readyCh <- info
				// Drain remaining stdout so the child never blocks on a full pipe.
				_, _ = io.Copy(io.Discard, stdoutPipe)
				return
			}
		}
		if err := scanner.Err(); err != nil {
			scanErrCh <- err
			return
		}
		scanErrCh <- errors.New("sidecar closed stdout before ready")
	}()

	startCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var ready ReadyInfo
	select {
	case ready = <-readyCh:
	case err := <-waitCh:
		_ = stdinPipe.Close()
		return nil, fmt.Errorf("sidecar exited early (%v): %s", err, strings.TrimSpace(stderrBuf.String()))
	case err := <-scanErrCh:
		_ = stdinPipe.Close()
		_ = cmd.Process.Kill()
		<-waitCh
		return nil, fmt.Errorf("sidecar startup failed (%v): %s", err, strings.TrimSpace(stderrBuf.String()))
	case <-startCtx.Done():
		_ = stdinPipe.Close()
		_ = cmd.Process.Kill()
		<-waitCh
		return nil, fmt.Errorf("timed out waiting for sidecar ready: %w", startCtx.Err())
	}

	client, err := Connect(ready.APIAddress, ready.APIToken)
	if err != nil {
		_ = stdinPipe.Close()
		<-waitCh
		return nil, err
	}
	return &ManagedNode{
		Client:    client,
		Ready:     ready,
		cmd:       cmd,
		stdinPipe: stdinPipe,
		waitCh:    waitCh,
	}, nil
}

// Close closes the stdin watchdog pipe, sends an interrupt if needed, and
// waits for the sidecar process to exit cleanly.
func (m *ManagedNode) Close() error {
	if m == nil {
		return nil
	}
	var closeErr error
	m.closeOnce.Do(func() {
		if m.stdinPipe != nil {
			_ = m.stdinPipe.Close()
		}
		select {
		case err := <-m.waitCh:
			closeErr = err
		case <-time.After(5 * time.Second):
			if m.cmd != nil && m.cmd.Process != nil {
				_ = m.cmd.Process.Signal(os.Interrupt)
			}
			select {
			case err := <-m.waitCh:
				closeErr = err
			case <-time.After(3 * time.Second):
				if m.cmd != nil && m.cmd.Process != nil {
					_ = m.cmd.Process.Kill()
				}
				closeErr = <-m.waitCh
			}
		}
	})
	return closeErr
}
