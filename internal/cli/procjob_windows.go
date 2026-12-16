package cli

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// KillChildrenOnExit makes the system end every process RepOps started when
// RepOps itself ends, however it ends (UC-05 D-069 (1), QA-S7-1). The process
// assigns itself to a new job object with JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE and
// keeps the only handle to it until it ends, so the system closes the handle
// when the process is gone, a hard kill included, and ends everything still in
// the job.
//
// Why: the git copier creates git suspended and assigns it to its own job right
// after (ADR-0006, plan §5.4). A hard kill of RepOps between the two steps
// would leave a suspended git with the token in its environment. A process
// created by a member of a job is a member too, so with this job the suspended
// git is already covered when it is created. The copier's own per-process job
// is nested under this one (Windows 8 and later).
//
// It is best effort: a failure (for example a restrictive outer job) returns
// the error and RepOps goes on without the protection, which is the limitation
// of the UC-05 spec section 10. It is called once, first thing in main, and
// never from a test of another package that must not be killed with its
// children.
func KillChildrenOnExit() error {
	job, err := windows.CreateJobObject(nil, nil) // not inheritable
	if err != nil {
		return err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		_ = windows.CloseHandle(job)
		return err
	}
	if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
		_ = windows.CloseHandle(job)
		return err
	}
	// The handle is deliberately never closed: its closing is what ends the
	// children.
	return nil
}
