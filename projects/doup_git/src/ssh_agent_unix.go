//go:build !windows

package src

import (
	"net"
	"os/exec"
	"path/filepath"
)

// agentPlatform holds what the agent needs on this platform alone.
type agentPlatform struct {
	// socket is the unix socket's path.
	socket string
}

// listen serves the agent on a unix socket in its owner-only dir.
func (a *sshAgent) listen() error {
	a.socket = filepath.Join(a.dir, "agent.sock")
	listener, err := net.Listen("unix", a.socket)
	if err != nil {
		return err
	}
	a.listener = listener
	return nil
}

// lookPath finds a program on PATH, swapped out by unit tests so they don't need ssh installed.
var lookPath = exec.LookPath

// sshProgram is the OpenSSH client on PATH. It is named rather than given by its full path, as git's shell resolves
// GIT_SSH_COMMAND against the same PATH.
func sshProgram() (string, error) {
	if _, err := lookPath("ssh"); err != nil {
		return "", &SSHNotFoundError{Path: "ssh"}
	}
	return "ssh", nil
}

func (a *sshAgent) agentArgs() []string { return []string{"-o", "IdentityAgent=SSH_AUTH_SOCK"} }

func (a *sshAgent) agentEnv() []string { return []string{"SSH_AUTH_SOCK=" + a.socket} }
