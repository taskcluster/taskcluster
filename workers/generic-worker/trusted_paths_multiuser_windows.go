package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// mkdirTraversable creates dir so that Users can list and pass through it, as
// they can C:\Users, but only SYSTEM and Administrators can change it, or
// access what is created in it. Nothing is inherited from the parent: drive
// roots let users change the directories created in them.
func mkdirTraversable(dir string) error {
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;;0x1200a9;;;BU)")
	if err != nil {
		return err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(sizeOfSecurityAttributes)
	p, err := windows.UTF16PtrFromString(longPath(dir))
	if err != nil {
		return err
	}
	if err := windows.CreateDirectory(p, sa); err != nil {
		return &os.PathError{Op: "mkdir", Path: dir, Err: err}
	}
	return nil
}
