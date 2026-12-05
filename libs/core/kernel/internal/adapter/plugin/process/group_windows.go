package process

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Group is a plugin process and the processes it starts: a job object holds them. The job ends them all when Kill
// or Wait terminates it or when the host exits and its handle closes.
type Group struct {
	mu       sync.Mutex
	process  *os.Process
	isReaped bool
	job      windows.Handle
}

func configureSysProcAttr(_ *exec.Cmd) {}

// NewGroup puts the process in a job object of its own, which the processes it starts join. A process the plugin
// starts before NewGroup returns stays outside the job. On an error the group holds the process alone.
func NewGroup(proc *os.Process) (*Group, error) {
	group := &Group{process: proc}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return group, fmt.Errorf("create job object: %w", err)
	}
	if err := assignJob(job, proc.Pid); err != nil {
		return group, errors.Join(err, windows.CloseHandle(job))
	}
	group.job = job
	return group, nil
}

func assignJob(job windows.Handle, pid int) error {
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE},
	}
	if _, err := windows.SetInformationJobObject(
		job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)),
	); err != nil {
		return fmt.Errorf("set the limits of the job object: %w", err)
	}
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("open process %d: %w", pid, err)
	}
	if err := windows.AssignProcessToJobObject(job, proc); err != nil {
		return errors.Join(fmt.Errorf("assign process %d to its job object: %w", pid, err), windows.CloseHandle(proc))
	}
	return windows.CloseHandle(proc)
}

// Wait waits for the process to exit and then ends the processes it started.
func (g *Group) Wait() (*os.ProcessState, error) {
	state, err := g.process.Wait()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.isReaped = true
	return state, errors.Join(err, g.terminateJob())
}

// Kill terminates the job object of the process, which ends the process and the processes it started. A process
// without a job is killed alone. A reaped process is no longer killed.
func (g *Group) Kill() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.isReaped {
		return nil
	}
	if g.job == 0 {
		return KillGroup(g.process)
	}
	return g.terminateJob()
}

func (g *Group) terminateJob() error {
	if g.job == 0 {
		return nil
	}
	job := g.job
	g.job = 0
	// TerminateProcess fails on a process the job already ended, so the process is not killed again.
	if err := windows.TerminateJobObject(job, 1); err != nil {
		return errors.Join(fmt.Errorf("terminate the job object of process %d: %w", g.process.Pid, err), windows.CloseHandle(job))
	}
	return windows.CloseHandle(job)
}

// KillGroup kills the process alone: the processes it started share a job object only through its Group. A process
// that no longer runs is no error: os.Process answers a kill with EINVAL once Wait has released its handle, and
// TerminateProcess answers ERROR_ACCESS_DENIED for a process that has exited.
func KillGroup(proc *os.Process) error {
	if err := proc.Kill(); err != nil && !hasExited(err) {
		return fmt.Errorf("kill process %d: %w", proc.Pid, err)
	}
	return nil
}

func hasExited(err error) bool {
	return errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.EINVAL) || errors.Is(err, windows.ERROR_ACCESS_DENIED)
}
