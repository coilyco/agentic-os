/* Calls the shim as sudo would, for user argv[1] and ruser argv[2], and prints it. */
#include <security/pam_modules.h>
#include <stdio.h>

int pam_sm_authenticate(pam_handle_t *pamh, int flags, int argc, const char **argv);

static const char *who, *ruser;
int pam_get_item(const pam_handle_t *pamh, int item_type, const void **item) {
	(void)pamh;
	(void)item_type;
	*item = ruser;
	return PAM_SUCCESS;
}

int pam_get_user(pam_handle_t *pamh, const char **user, const char *prompt) {
	(void)pamh;
	(void)prompt;
	*user = who;
	return PAM_SUCCESS;
}

int main(int argc, char **argv) {
	who = argc > 1 ? argv[1] : NULL;
	ruser = argc > 2 && argv[2][0] ? argv[2] : NULL;
	printf("%d\n", pam_sm_authenticate(NULL, 0, 0, NULL));
	return 0;
}
