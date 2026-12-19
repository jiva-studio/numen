//go:build windows

package usercheck

import (
	"errors"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

func getAvailabilityOperationIID() windows.GUID {
	// IAsyncOperation<UserConsentVerifierAvailability>, derived from its signature as getVerificationOperationIID is.
	return windows.GUID{Data1: 0xddd384f3, Data2: 0xd818, Data3: 0x5d83, Data4: [8]byte{0xab, 0x4b, 0x32, 0x11, 0x9c, 0x28, 0x58, 0x7c}}
}

// TestAvailabilityOperationAnswersToTheDerivedIID asks this machine for the availability of Windows Hello and
// checks that the operation it returns answers to the IID derived from its signature, as the IID the verification
// passes is.
func TestAvailabilityOperationAnswersToTheDerivedIID(t *testing.T) {
	procs := loadProcedures()
	stop, err := startRuntime()
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	statics, err := getFactory(procs, getUserConsentVerifierStaticsIID())
	if err != nil {
		t.Fatal(err)
	}
	defer statics.release()
	var operation *comObject
	if err := readHRESULT(syscall.SyscallN(statics.vtable[slotCheckAvailability], uintptr(unsafe.Pointer(statics)), uintptr(unsafe.Pointer(&operation)))); err != nil {
		t.Fatal(err)
	}
	defer operation.release()
	typed, err := operation.query(getAvailabilityOperationIID())
	if err != nil {
		t.Fatal(err)
	}
	typed.release()
	present, err := waitForResult(t.Context(), operation)
	if err != nil {
		t.Fatal(err)
	}
	if present < 0 || present > 4 {
		t.Errorf("availability = %d, want a value of UserConsentVerifierAvailability", present)
	}
}

func TestGetMessageMakesTheReasonASentence(t *testing.T) {
	if got := getMessage("show the recovery words of your identity"); got != "Show the recovery words of your identity." {
		t.Errorf("message = %q", got)
	}
}

func TestIsCheckAbsentForAMachineWithoutWindowsHello(t *testing.T) {
	for present, want := range map[int32]bool{0: false, 1: true, 2: true, 3: true, 4: false} {
		if got := isCheckAbsent(present); got != want {
			t.Errorf("isCheckAbsent(%d) = %v, want %v", present, got, want)
		}
	}
}

func TestReadVerificationPassesOnlyAVerifiedOrAbsentCheck(t *testing.T) {
	for result, isPassed := range map[int32]bool{0: true, 1: true, 2: true, 3: true, 4: false, 5: false, 6: false, 7: false} {
		err := readVerification(result)
		if isPassed && err != nil {
			t.Errorf("result %d: error = %v, want nil", result, err)
		}
		if !isPassed && !errors.Is(err, identitydomain.ErrUserCheckFailed) {
			t.Errorf("result %d: error = %v, want ErrUserCheckFailed", result, err)
		}
	}
}
