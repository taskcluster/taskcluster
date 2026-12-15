package gdm3

import "testing"

func TestSetAutoLogin(t *testing.T) {
	source := []byte(`
[fred]
[mary]
[daemon]
AutomaticLogin = user4
[john]
AutomaticLoginEnable = true
AutomaticLogin = user5`)
	result := SetAutoLogin("pete", source)
	expected := []byte(`
[fred]
[mary]
[daemon]
# Set by generic-worker
AutomaticLoginEnable = true
AutomaticLogin = pete

[john]
AutomaticLoginEnable = true
AutomaticLogin = user5`)
	if string(result) != string(expected) {
		t.Logf("Expected:\n%s", expected)
		t.Fatalf("Got:\n%s", result)
	}
}

func TestGnomeSessionUsers(t *testing.T) {
	wOutput := ` 10:00:00 up 1 day,  2:03,  2 users,  load average: 0.00, 0.01, 0.05
USER                 TTY      FROM             LOGIN@   IDLE   JCPU   PCPU WHAT
task_1234567890123   tty2     tty2             09:00    1:00m  0.05s  0.04s /usr/libexec/gnome-session-binary
root                 pts/0    10.0.0.1         09:30    0.00s  0.02s  0.00s w
`
	users := gnomeSessionUsers(wOutput)
	if len(users) != 1 || users[0] != "task_1234567890123" {
		t.Fatalf("expected [task_1234567890123], got %#v", users)
	}
	if users := gnomeSessionUsers("USER TTY\n"); len(users) != 0 {
		t.Fatalf("expected no users, got %#v", users)
	}
}
