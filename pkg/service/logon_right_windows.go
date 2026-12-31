//go:build windows

package service

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	policyCreateAccount = 0x00000010
	policyLookupNames   = 0x00000800
	serviceLogonRight   = "SeServiceLogonRight"
)

var (
	modAdvapi32              = windows.NewLazySystemDLL("advapi32.dll")
	procLsaOpenPolicy        = modAdvapi32.NewProc("LsaOpenPolicy")
	procLsaAddAccountRights  = modAdvapi32.NewProc("LsaAddAccountRights")
	procLsaClose             = modAdvapi32.NewProc("LsaClose")
	procLsaNtStatusToWinCode = modAdvapi32.NewProc("LsaNtStatusToWinError")
)

type lsaObjectAttributes struct {
	Length                   uint32
	RootDirectory            windows.Handle
	ObjectName               *windows.NTUnicodeString
	Attributes               uint32
	SecurityDescriptor       uintptr
	SecurityQualityOfService uintptr
}

// grantServiceLogonRight lets account log on as a service. Windows refuses to
// start a service under an account without this right, and creating the service
// does not grant it. The call adds to the account's rights and leaves the other
// holders of the right alone; repeating it is harmless.
func grantServiceLogonRight(account string) error {
	sid, err := lookupAccountSID(account)
	if err != nil {
		return fmt.Errorf("look up account: %w", err)
	}
	right, err := windows.NewNTUnicodeString(serviceLogonRight)
	if err != nil {
		return err
	}
	attrs := lsaObjectAttributes{Length: uint32(unsafe.Sizeof(lsaObjectAttributes{}))}
	var policy windows.Handle
	status, _, _ := procLsaOpenPolicy.Call(0, uintptr(unsafe.Pointer(&attrs)),
		policyCreateAccount|policyLookupNames, uintptr(unsafe.Pointer(&policy)))
	if status != 0 {
		return fmt.Errorf("open security policy: %w", lsaError(status))
	}
	defer func() { _, _, _ = procLsaClose.Call(uintptr(policy)) }()
	status, _, _ = procLsaAddAccountRights.Call(uintptr(policy), uintptr(unsafe.Pointer(sid)),
		uintptr(unsafe.Pointer(right)), 1)
	if status != 0 {
		return fmt.Errorf("add %s: %w", serviceLogonRight, lsaError(status))
	}
	return nil
}

func lsaError(status uintptr) error {
	code, _, _ := procLsaNtStatusToWinCode.Call(status)
	return windows.Errno(code)
}

// lookupAccountSID resolves DOMAIN\user, or .\user for an account of this computer.
func lookupAccountSID(account string) (*windows.SID, error) {
	if name, ok := strings.CutPrefix(account, `.\`); ok {
		computer, err := windows.ComputerName()
		if err != nil {
			return nil, err
		}
		account = computer + `\` + name
	}
	sid, _, _, err := windows.LookupSID("", account)
	return sid, err
}
