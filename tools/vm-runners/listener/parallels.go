package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	prlctlCommand = "prlctl"
	prlctlList    = "list"
)

type Parallels struct {
	SSHKey        string
	SSHUser       string
	BootWait      time.Duration
	NetworkPrefix string
	CopyOnWrite   bool
	Clones        *sync.Mutex
}

func listVirtualMachines(ctx context.Context) ([]string, error) {
	out, err := exec.CommandContext(ctx, prlctlCommand, prlctlList, "-a", "-o", "name", "--no-header").Output()
	if err != nil {
		return nil, fmt.Errorf("list the virtual machines: %w", err)
	}
	var names []string
	for line := range strings.SplitSeq(string(out), "\n") {
		if name := strings.TrimSpace(line); name != "" {
			names = append(names, name)
		}
	}
	return names, nil
}

func (p Parallels) FindImage(ctx context.Context, prefix string) (string, error) {
	all, err := listVirtualMachines(ctx)
	if err != nil {
		return "", err
	}
	var names []string
	for _, name := range all {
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
	if err := p.cloneImage(ctx, image, name); err != nil {
		return instance, fmt.Errorf("clone %s: %w", image, err)
	}
	if err := run(ctx, prlctlCommand, "start", name); err != nil {
		return instance, fmt.Errorf("start %s: %w", name, err)
	}
	bootCtx, cancel := context.WithTimeout(ctx, p.BootWait)
	defer cancel()
	for bootCtx.Err() == nil {
		host := p.readAddress(bootCtx, name)
		if host == "" && p.NetworkPrefix != "" {
			host = p.findAddressByMAC(bootCtx, name)
		}
		if host != "" {
			instance.Host = host
			if _, err := p.RunCommand(bootCtx, instance, "hostname", ""); err == nil {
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
	out, err := exec.CommandContext(ctx, prlctlCommand, prlctlList, "-f", name).Output()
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
	stopErr := run(ctx, prlctlCommand, "stop", instance.Name, "--kill")
	if err := run(ctx, prlctlCommand, "delete", instance.Name); err != nil {
		return errors.Join(err, stopErr)
	}
	return nil
}

func run(ctx context.Context, name string, args ...string) error {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (p Parallels) DestroyLeftovers(ctx context.Context, prefix string) error {
	names, err := listVirtualMachines(ctx)
	if err != nil {
		return err
	}
	for _, name := range names {
		if strings.HasPrefix(name, prefix) {
			if err := p.DestroyInstance(ctx, Instance{Name: name}); err != nil {
				return err
			}
		}
	}
	return nil
}

var macPattern = regexp.MustCompile(`mac=([0-9A-Fa-f]{12})`)

func normalizeMAC(raw string) string {
	pairs := make([]string, 0, 6)
	for i := 0; i+2 <= len(raw); i += 2 {
		pairs = append(pairs, strings.TrimPrefix(strings.ToLower(raw[i:i+2]), "0"))
		if pairs[len(pairs)-1] == "" {
			pairs[len(pairs)-1] = "0"
		}
	}
	return strings.Join(pairs, ":")
}

func findAddressInTable(table, mac string) string {
	for line := range strings.SplitSeq(table, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 4 && fields[2] == "at" && strings.EqualFold(fields[3], mac) {
			return strings.Trim(fields[1], "()")
		}
	}
	return ""
}

func (p Parallels) findAddressByMAC(ctx context.Context, name string) string {
	out, err := exec.CommandContext(ctx, prlctlCommand, prlctlList, "-i", name).Output()
	if err != nil {
		return ""
	}
	found := macPattern.FindStringSubmatch(string(out))
	if found == nil {
		return ""
	}
	sweep := fmt.Sprintf("for i in $(seq 2 254); do ping -c1 -t1 %s.$i >/dev/null 2>&1 & done; wait; arp -an", p.NetworkPrefix)
	table, err := exec.CommandContext(ctx, "sh", "-c", sweep).Output()
	if err != nil {
		return ""
	}
	return findAddressInTable(string(table), normalizeMAC(found[1]))
}

func (p Parallels) cloneImage(ctx context.Context, image, name string) (err error) {
	if !p.CopyOnWrite {
		return run(ctx, prlctlCommand, "clone", image, "--name", name, "--linked")
	}
	p.Clones.Lock()
	defer p.Clones.Unlock()
	home, err := readHome(ctx, image)
	if err != nil {
		return err
	}
	target := filepath.Join(filepath.Dir(home), name+filepath.Ext(home))
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(target))
		}
	}()
	if err := run(ctx, "cp", "-Rc", home, target); err != nil {
		return err
	}
	if err := renameInConfig(filepath.Join(target, "config.pvs"), image, name); err != nil {
		return err
	}
	if err := run(ctx, prlctlCommand, "register", target, "--regenerate-src-uuid"); err != nil {
		return err
	}
	return confirmRegistered(ctx, name)
}

func renameInConfig(path, oldName, newName string) error {
	config, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	from := "<VmName>" + escapeXMLText(oldName) + "</VmName>"
	if !strings.Contains(string(config), from) {
		return fmt.Errorf("%s does not name the machine %s", path, oldName)
	}
	return os.WriteFile(path, []byte(strings.Replace(string(config), from, "<VmName>"+escapeXMLText(newName)+"</VmName>", 1)), 0o600)
}

func confirmRegistered(ctx context.Context, name string) error {
	names, err := listVirtualMachines(ctx)
	if err != nil {
		return err
	}
	for _, candidate := range names {
		if candidate == name {
			return nil
		}
	}
	return fmt.Errorf("the copy %s was not registered", name)
}

func readHome(ctx context.Context, machine string) (string, error) {
	out, err := exec.CommandContext(ctx, prlctlCommand, prlctlList, "-i", machine).Output()
	if err != nil {
		return "", fmt.Errorf("read %s: %w", machine, err)
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if home, found := strings.CutPrefix(strings.TrimSpace(line), "Home: "); found {
			return filepath.Clean(strings.TrimSpace(home)), nil
		}
	}
	return "", fmt.Errorf("%s has no home folder", machine)
}

func escapeXMLText(text string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(text)
}
