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
#include <pwd.h>
#include <signal.h>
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
/* The helper answers by 60 seconds and cuts itself at 65, so 75 catches only a hang. */
#ifndef TREEHOUSE_WAIT_MS
#define TREEHOUSE_WAIT_MS 75000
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

/* sudo may have raised its real uid by now, so the invoking user is named, not read. */
static const char *invoking_name(pam_handle_t *pamh) {
	const void *ruser = NULL;
	const char *name = NULL;
	if (pam_get_item(pamh, PAM_RUSER, &ruser) == PAM_SUCCESS && ruser != NULL && *(const char *)ruser != '\0')
		return (const char *)ruser;
	return pam_get_user(pamh, &name, NULL) == PAM_SUCCESS ? name : NULL;
}

PAM_EXTERN int pam_sm_authenticate(pam_handle_t *pamh, int flags, int argc, const char **argv) {
	const char *name = invoking_name(pamh);
	char uid[32];
	(void)flags;
	(void)argc;
	(void)argv;
	if (!name_is_plain(name) || !helper_is_trusted()) return PAM_AUTHINFO_UNAVAIL;
	struct passwd *account = getpwnam(name);
	if (account == NULL || account->pw_uid == 0) return PAM_AUTHINFO_UNAVAIL;
	snprintf(uid, sizeof uid, "%u", (unsigned)account->pw_uid);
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
	for (int waited = 0;; waited += 50) {
		pid_t done = waitpid(child, &status, WNOHANG);
		if (done == child) break;
		if ((done < 0 && errno != EINTR) || waited >= TREEHOUSE_WAIT_MS) {
			kill(child, SIGKILL);
			waitpid(child, &status, 0);
			return PAM_AUTHINFO_UNAVAIL;
		}
		usleep(50 * 1000);
	}
	return WIFEXITED(status) && WEXITSTATUS(status) == 0 ? PAM_SUCCESS : PAM_AUTHINFO_UNAVAIL;
}

PAM_EXTERN int pam_sm_setcred(pam_handle_t *pamh, int flags, int argc, const char **argv) {
	(void)pamh;
	(void)flags;
	(void)argc;
	(void)argv;
	return PAM_SUCCESS;
}
