/* Calls the shim as sudo would, for the user named in argv[1], and prints its result. */
#include <security/pam_modules.h>
#include <stdio.h>

int pam_sm_authenticate(pam_handle_t *pamh, int flags, int argc, const char **argv);

static const char *who;
int pam_get_user(pam_handle_t *pamh, const char **user, const char *prompt) {
	(void)pamh;
	(void)prompt;
	*user = who;
	return PAM_SUCCESS;
}

int main(int argc, char **argv) {
	who = argc > 1 ? argv[1] : NULL;
	printf("%d\n", pam_sm_authenticate(NULL, 0, 0, NULL));
	return 0;
}
