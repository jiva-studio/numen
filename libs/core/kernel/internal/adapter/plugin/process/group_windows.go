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

var jobs = struct {
	mu    sync.Mutex
	byPID map[int]windows.Handle
}{byPID: make(map[int]windows.Handle)}

func configureSysProcAttr(_ *exec.Cmd) {}

// CreateGroup puts the process with the pid in a job object of its own, which the processes it starts join. The
// job ends them all when KillGroup terminates it or when the host exits and its handle closes. A process the
// plugin starts before CreateGroup returns stays outside the job.
func CreateGroup(pid int) error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("create job object: %w", err)
	}
	if err := assignJob(job, pid); err != nil {
		return errors.Join(err, windows.CloseHandle(job))
	}
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	jobs.byPID[pid] = job
	return nil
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

// KillGroup terminates the job object of the process, which ends the process and the processes it started, and
// closes the job. A process without a job is killed alone. A process that no longer runs is no error: os.Process
// answers a kill with EINVAL once Wait has released its handle, and TerminateProcess answers ERROR_ACCESS_DENIED
// for a process that has exited.
func KillGroup(proc *os.Process) error {
	jobs.mu.Lock()
	job, ok := jobs.byPID[proc.Pid]
	delete(jobs.byPID, proc.Pid)
	jobs.mu.Unlock()
	if !ok {
		if err := proc.Kill(); err != nil && !hasExited(err) {
			return fmt.Errorf("kill process %d: %w", proc.Pid, err)
		}
		return nil
	}
	// TerminateProcess fails on a process the job already ended, so the process is not killed again.
	if err := windows.TerminateJobObject(job, 1); err != nil {
		return errors.Join(fmt.Errorf("terminate the job object of process %d: %w", proc.Pid, err), windows.CloseHandle(job))
	}
	return windows.CloseHandle(job)
}

func hasExited(err error) bool {
	return errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.EINVAL) || errors.Is(err, windows.ERROR_ACCESS_DENIED)
}
