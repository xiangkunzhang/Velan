//go:build windows

package keyring

import (
	"fmt"
	"syscall"
	"unsafe"
)

const (
	credTypeGeneric        = 1
	credPersistLocalMachine = 2
	winErrNotFound         = syscall.Errno(1168)
)

var (
	advapi32    = syscall.NewLazyDLL("advapi32.dll")
	procCredW   = advapi32.NewProc("CredWriteW")
	procCredR   = advapi32.NewProc("CredReadW")
	procCredDel = advapi32.NewProc("CredDeleteW")
	procCredFre = advapi32.NewProc("CredFree")
)

type windowsCredential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        syscall.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

type windowsCredStore struct{}

func newPlatformProvider() Provider {
	return &windowsCredStore{}
}

func targetName(service, account string) string {
	return service + ":" + account
}

func (w *windowsCredStore) Set(service, account, secret string) error {
	if err := validateArgs(service, account); err != nil {
		return err
	}
	targetPtr, err := syscall.UTF16PtrFromString(targetName(service, account))
	if err != nil {
		return err
	}
	userPtr, err := syscall.UTF16PtrFromString(account)
	if err != nil {
		return err
	}
	blob := []byte(secret)
	var blobPtr *byte
	if len(blob) > 0 {
		blobPtr = &blob[0]
	}
	cred := windowsCredential{
		Type:               credTypeGeneric,
		TargetName:         targetPtr,
		CredentialBlobSize: uint32(len(blob)),
		CredentialBlob:     blobPtr,
		Persist:            credPersistLocalMachine,
		UserName:           userPtr,
	}
	r1, _, e1 := procCredW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	if r1 == 0 {
		return fmt.Errorf("keyring windows set: %w", e1)
	}
	return nil
}

func (w *windowsCredStore) Get(service, account string) (string, error) {
	if err := validateArgs(service, account); err != nil {
		return "", err
	}
	targetPtr, err := syscall.UTF16PtrFromString(targetName(service, account))
	if err != nil {
		return "", err
	}
	var credPtr *windowsCredential
	r1, _, e1 := procCredR.Call(uintptr(unsafe.Pointer(targetPtr)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&credPtr)))
	if r1 == 0 {
		if e1 == winErrNotFound {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("keyring windows get: %w", e1)
	}
	defer procCredFre.Call(uintptr(unsafe.Pointer(credPtr)))

	if credPtr.CredentialBlobSize == 0 || credPtr.CredentialBlob == nil {
		return "", nil
	}
	blob := unsafe.Slice(credPtr.CredentialBlob, credPtr.CredentialBlobSize)
	return string(blob), nil
}

func (w *windowsCredStore) Delete(service, account string) error {
	if err := validateArgs(service, account); err != nil {
		return err
	}
	targetPtr, err := syscall.UTF16PtrFromString(targetName(service, account))
	if err != nil {
		return err
	}
	r1, _, e1 := procCredDel.Call(uintptr(unsafe.Pointer(targetPtr)), credTypeGeneric, 0)
	if r1 == 0 {
		if e1 == winErrNotFound {
			return nil
		}
		return fmt.Errorf("keyring windows delete: %w", e1)
	}
	return nil
}
