package main

import "testing"

// COI-6487: the environment check a launch outside the daemon's gate still meets.
func TestUnattendedCrossRoleLaunchRules(t *testing.T) {
	cases := []struct {
		name, caller, origin, authorized, role string
		refused                                bool
	}{
		{"a person's shell", "", "", "", "sysadmin-access", false},
		{"an attended seat", "eng-platform", "window", "", "sysadmin-access", false},
		{"an unattended seat, its own role", "eng-platform", "headless", "", "eng-platform", false},
		{"an unattended seat, another role", "eng-platform", "headless", "", "sysadmin-access", true},
		{"a director, any role", "prod-director", "headless", "", "sysadmin-access", false},
		{"the daemon allowed this role", "eng-platform", "headless", "sysadmin-access", "sysadmin-access", false},
		{"the daemon allowed another role", "eng-platform", "headless", "game-dev", "sysadmin-access", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("AGENT_GIT_ATTRIBUTION_ROLE", c.caller)
			t.Setenv(atermSessionOriginEnv, c.origin)
			t.Setenv(launchAuthorizedEnv, c.authorized)
			if err := refuseUnattendedCrossRoleLaunch(c.role); (err != nil) != c.refused {
				t.Fatalf("refused = %v, want %v (%v)", err != nil, c.refused, err)
			}
		})
	}
}
