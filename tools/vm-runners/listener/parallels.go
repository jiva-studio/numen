package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"
)

type Parallels struct {
	SSHKey   string
	SSHUser  string
	BootWait time.Duration
}

func (p Parallels) FindImage(ctx context.Context, prefix string) (string, error) {
	out, err := exec.CommandContext(ctx, "prlctl", "list", "-a", "-o", "name", "--no-header").Output()
	if err != nil {
		return "", fmt.Errorf("list the virtual machines: %w", err)
	}
	var names []string
	for _, line := range strings.Split(string(out), "\n") {
		name := strings.TrimSpace(line)
		if strings.HasPrefix(name, prefix) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return "", fmt.Errorf("no virtual machine name starts with %q", prefix)
	}
	sort.Strings(names)
	return names[len(names)-1], nil
}

func (p Parallels) CreateInstance(ctx context.Context, image, name string) (Instance, error) {
	instance := Instance{Name: name}
	if err := run(ctx, "prlctl", "clone", image, "--name", name, "--linked"); err != nil {
		return instance, fmt.Errorf("clone %s: %w", image, err)
	}
	if err := run(ctx, "prlctl", "start", name); err != nil {
		return instance, fmt.Errorf("start %s: %w", name, err)
	}
	bootCtx, cancel := context.WithTimeout(ctx, p.BootWait)
	defer cancel()
	for bootCtx.Err() == nil {
		host := p.readAddress(ctx, name)
		if host != "" {
			instance.Host = host
			if _, err := p.RunCommand(ctx, instance, "hostname", ""); err == nil {
				return instance, nil
			}
		}
		select {
		case <-bootCtx.Done():
		case <-time.After(2 * time.Second):
		}
	}
	return instance, fmt.Errorf("%s did not accept a connection in %s", name, p.BootWait)
}

func (p Parallels) readAddress(ctx context.Context, name string) string {
	out, err := exec.CommandContext(ctx, "prlctl", "list", "-f", name).Output()
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		return ""
	}
	fields := strings.Fields(lines[1])
	if len(fields) < 3 || fields[2] == "-" {
		return ""
	}
	return fields[2]
}

func (p Parallels) RunCommand(ctx context.Context, instance Instance, script, stdin string) (string, error) {
	cmd := exec.CommandContext(ctx, "ssh",
		"-i", p.SSHKey, "-o", "IdentitiesOnly=yes", "-o", "StrictHostKeyChecking=no",
		"-o", "UserKnownHostsFile=/dev/null", "-o", "BatchMode=yes", "-o", "ConnectTimeout=4",
		p.SSHUser+"@"+instance.Host, script)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	cmd.Stdin = strings.NewReader(stdin)
	err := cmd.Run()
	return out.String(), err
}

func (p Parallels) DestroyInstance(ctx context.Context, instance Instance) error {
	_ = run(ctx, "prlctl", "stop", instance.Name, "--kill")
	return run(ctx, "prlctl", "delete", instance.Name)
}

func run(ctx context.Context, name string, args ...string) error {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (p Parallels) DestroyLeftovers(ctx context.Context, prefix string) error {
	out, err := exec.CommandContext(ctx, "prlctl", "list", "-a", "-o", "name", "--no-header").Output()
	if err != nil {
		return fmt.Errorf("list the virtual machines: %w", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		name := strings.TrimSpace(line)
		if strings.HasPrefix(name, prefix) {
			if err := p.DestroyInstance(ctx, Instance{Name: name}); err != nil {
				return err
			}
		}
	}
	return nil
}
