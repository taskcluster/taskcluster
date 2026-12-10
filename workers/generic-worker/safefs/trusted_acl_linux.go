package safefs

import (
	"errors"

	"golang.org/x/sys/unix"
)

// Extended POSIX ACLs can grant access the mode bits don't show (the group
// bits then only show their mask), so a trusted path must not have any.
var posixACLXattrs = []string{"system.posix_acl_access", "system.posix_acl_default"}

func checkNoExtendedACL(fd int, path string) error {
	for _, name := range posixACLXattrs {
		var n int
		var err error
		if fd >= 0 {
			n, err = unix.Fgetxattr(fd, name, nil)
		} else {
			n, err = unix.Lgetxattr(path, name, nil)
		}
		switch {
		case errors.Is(err, unix.ENODATA), errors.Is(err, unix.ENOTSUP), errors.Is(err, unix.EOPNOTSUPP):
		case err != nil:
			return untrusted(path, "could not read its ACL: %v", err)
		case n > 0:
			return untrusted(path, "has an extended ACL (%v), which can grant access the mode doesn't show", name)
		}
	}
	return nil
}
