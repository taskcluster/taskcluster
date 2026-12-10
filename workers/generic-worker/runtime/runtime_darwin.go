package runtime

import (
	"fmt"
	"log"
	"strings"

	"github.com/taskcluster/taskcluster/v118/workers/generic-worker/host"
	"github.com/taskcluster/taskcluster/v118/workers/generic-worker/kc"
)

func (user *OSUser) CreateNew(okIfExists bool) (err error) {
	if okIfExists {
		panic("(*(runtime.OSUser)).CreateNew(true) not implemented on darwin")
	}

	createUserScript := `
		set -eu
		username="${0}"
		homedir="/Users/${0}"
		fullname="${0}"
		password="${1}"
		reuse_ids="${2}"
		echo "Creating user '${username}' with home directory '${homedir}'..."
		# dscl -create silently updates an existing record, so check first
		if /usr/bin/dscl . -read "/Users/${username}" >/dev/null 2>&1; then
			echo "User '${username}' already exists" >&2
			exit 1
		fi
		if [ "${reuse_ids}" = "true" ]; then
			# The lowest free UID from 502, and a GeneratedUID derived from it, so
			# that per-user macOS state keyed by the GeneratedUID (such as
			# usermanagerd personas) is reused rather than accumulating.
			used=" $(dscl . -list '/Users' 'UniqueID' | awk '{print $2}' | tr '\n' ' ') "
			uid=502
			while [[ "${used}" == *" ${uid} "* ]]; do
				uid=$((uid+1))
			done
			guid="$(printf 'CAFECAFE-AAAA-BBBB-CCCC-%012X' "${uid}")"
			if [ -n "$(dscl . -search /Users GeneratedUID "${guid}")" ]; then
				echo "GeneratedUID ${guid} is already in use" >&2
				exit 1
			fi
			# Group membership is resolved through GroupMembers GeneratedUIDs, so
			# remove any left by a previous user with this GeneratedUID.
			dscl . -search /Groups GroupMembers "${guid}" | awk -F '\t' '/GroupMembers = / { print $1 }' | while read -r group; do
				echo "Removing stale member ${guid} from group ${group}"
				/usr/bin/dscl . -delete "/Groups/${group}" GroupMembers "${guid}"
			done
			/usr/bin/dscl . -create "/Users/${username}"
			/usr/bin/dscl . -create "/Users/${username}" 'GeneratedUID' "${guid}"
		else
			maxid=$(dscl . -list '/Users' 'UniqueID' | awk '{print $2}' | sort -un | tail -1)
			uid=$((maxid+1))
			/usr/bin/dscl . -create "/Users/${username}"
		fi
		/usr/bin/dscl . -create "/Users/${username}" 'UserShell' '/bin/bash'
		/usr/bin/dscl . -create "/Users/${username}" 'RealName' "${fullname}"
		/usr/bin/dscl . -create "/Users/${username}" 'UniqueID' "${uid}"
		/usr/bin/dscl . -passwd "/Users/${username}" "${password}"
		staffGID="$(dscl . -read /Groups/staff | awk '($1 == "PrimaryGroupID:") { print $2 }')"
		/usr/bin/dscl . -create "/Users/${username}" 'PrimaryGroupID' "${staffGID}"
		/usr/bin/dscl . -create "/Users/${username}" 'NFSHomeDirectory' "${homedir}"
		cp -R '/System/Library/User Template/English.lproj' "${homedir}"
		chown -R "${username}:staff" "${homedir}"
	`

	return host.Run("/usr/bin/env", "bash", "-c", createUserScript, user.Name, user.Password, fmt.Sprint(user.ReuseIDs))
}

func DeleteUser(username string) (err error) {
	err = host.Run("/usr/bin/find", "/private/var/folders", "-user", username, "-delete")
	if err != nil {
		log.Printf("WARNING: Error when trying to delete files under /private/var/folders belonging to %v: %v", username, err)
	}
	err = host.Run("/usr/bin/env", "bash", "-c", `/usr/bin/dscl . -delete '/Users/`+username+`'`)
	if err != nil {
		return fmt.Errorf("error when trying to delete user account %v: %v", username, err)
	}
	return nil
}

func ListUserAccounts() (usernames []string, err error) {
	var out string
	out, err = host.Output("/usr/bin/dscl", ".", "-list", "/Users")
	if err != nil {
		return
	}
	for line := range strings.SplitSeq(out, "\n") {
		trimmedLine := strings.Trim(line, "\n ")
		usernames = append(usernames, trimmedLine)
	}
	return
}

func UserHomeDirectoriesParent() string {
	return "/Users"
}

func SetAutoLogin(user *OSUser) error {
	return kc.SetAutoLogin(user.Name, []byte(user.Password))
}
