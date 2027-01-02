/*
 * pam_treehouse asks a root-owned helper whether Kai's phone approved this sudo.
 * Success only when the helper exits 0. Every other result is PAM_AUTHINFO_UNAVAIL, so
 * a stack line of `auth sufficient` falls through to Touch ID and then the password.
 * COI-6535, references/sudo-approval.md
 */
#include <security/pam_appl.h>
#include <security/pam_modules.h>

#include <ctype.h>
#include <errno.h>
#include <stdio.h>
#include <string.h>
#include <sys/stat.h>
#include <sys/types.h>
#include <sys/wait.h>
#include <unistd.h>

#ifndef TREEHOUSE_HELPER
#define TREEHOUSE_HELPER "/Library/Security/pam/treehouse-sudo-approve"
#endif
#ifndef TREEHOUSE_KEYS
#define TREEHOUSE_KEYS "/Library/Security/pam/treehouse-sudo-keys"
#endif
#ifndef TREEHOUSE_AUDIT
#define TREEHOUSE_AUDIT "/var/log/treehouse-sudo.log"
#endif
#ifndef TREEHOUSE_OWNER
#define TREEHOUSE_OWNER 0
#endif

/* The helper is trusted only when its owner is root and nobody else can write it. */
static int helper_is_trusted(void) {
	struct stat info;
	if (lstat(TREEHOUSE_HELPER, &info) != 0 || !S_ISREG(info.st_mode)) return 0;
	return info.st_uid == TREEHOUSE_OWNER && (info.st_mode & (S_IWGRP | S_IWOTH)) == 0;
}

static int name_is_plain(const char *name) {
	if (name == NULL || *name == '\0' || strlen(name) > 64) return 0;
	for (; *name; name++)
		if (!isalnum((unsigned char)*name) && *name != '.' && *name != '_' && *name != '-') return 0;
	return 1;
}

PAM_EXTERN int pam_sm_authenticate(pam_handle_t *pamh, int flags, int argc, const char **argv) {
	const char *name = NULL;
	char uid[32];
	(void)flags;
	(void)argc;
	(void)argv;
	if (pam_get_user(pamh, &name, NULL) != PAM_SUCCESS || !name_is_plain(name)) return PAM_AUTHINFO_UNAVAIL;
	if (!helper_is_trusted()) return PAM_AUTHINFO_UNAVAIL;
	/* The invoking user's real uid picks whose daemon is asked, not a name lookup. */
	snprintf(uid, sizeof uid, "%u", (unsigned)getuid());
	pid_t child = fork();
	if (child < 0) return PAM_AUTHINFO_UNAVAIL;
	if (child == 0) {
		char *args[] = {"treehouse", "sudo-approve", "--uid", uid, "--user", (char *)name,
		                "--keys", TREEHOUSE_KEYS, "--audit", TREEHOUSE_AUDIT, NULL};
		char *empty[] = {NULL};
		execve(TREEHOUSE_HELPER, args, empty);
		_exit(127);
	}
	int status = 0;
	while (waitpid(child, &status, 0) < 0)
		if (errno != EINTR) return PAM_AUTHINFO_UNAVAIL;
	return WIFEXITED(status) && WEXITSTATUS(status) == 0 ? PAM_SUCCESS : PAM_AUTHINFO_UNAVAIL;
}

PAM_EXTERN int pam_sm_setcred(pam_handle_t *pamh, int flags, int argc, const char **argv) {
	(void)pamh;
	(void)flags;
	(void)argc;
	(void)argv;
	return PAM_SUCCESS;
}
