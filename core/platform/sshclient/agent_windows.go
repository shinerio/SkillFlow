//go:build windows

package sshclient

import (
	"fmt"
	"net"
	"os"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

const windowsDefaultOpenSSHAgentPipe = `\\.\pipe\openssh-ssh-agent`

func dialSSHAgent() (ssh.AuthMethod, func() error, error) {
	sock := strings.TrimSpace(os.Getenv("SSH_AUTH_SOCK"))
	if sock != "" {
		if isWindowsNamedPipe(sock) {
			return dialWindowsNamedPipeAgent(sock)
		}
		conn, err := net.Dial("unix", sock)
		if err != nil {
			return nil, nil, fmt.Errorf("connect ssh-agent (%s): %w", sock, err)
		}
		ag := agent.NewClient(conn)
		return ssh.PublicKeysCallback(ag.Signers), conn.Close, nil
	}

	// Default on Windows: built-in OpenSSH Authentication Agent named pipe.
	am, closer, err := dialWindowsNamedPipeAgent(windowsDefaultOpenSSHAgentPipe)
	if err != nil {
		return nil, nil, fmt.Errorf("connect Windows OpenSSH agent (%s): %w (start the ssh-agent service, set SSH_AUTH_SOCK, or use local key file / vault key)", windowsDefaultOpenSSHAgentPipe, err)
	}
	return am, closer, nil
}

func isWindowsNamedPipe(p string) bool {
	lower := strings.ToLower(strings.TrimSpace(p))
	return strings.HasPrefix(lower, `\\.\pipe\`) || strings.HasPrefix(lower, `//./pipe/`)
}

func dialWindowsNamedPipeAgent(pipePath string) (ssh.AuthMethod, func() error, error) {
	pipePath = strings.ReplaceAll(strings.TrimSpace(pipePath), "/", `\`)
	f, err := os.OpenFile(pipePath, os.O_RDWR, 0)
	if err != nil {
		return nil, nil, err
	}
	ag := agent.NewClient(f)
	return ssh.PublicKeysCallback(ag.Signers), f.Close, nil
}
