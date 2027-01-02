/* A stand-in for the PAM headers, so the shim compiles where libpam-dev is absent. */
#ifndef STUB_PAM_APPL_H
#define STUB_PAM_APPL_H
typedef struct pam_handle pam_handle_t;
#define PAM_SUCCESS 0
#define PAM_AUTHINFO_UNAVAIL 9
#define PAM_RUSER 8
int pam_get_user(pam_handle_t *pamh, const char **user, const char *prompt);
int pam_get_item(const pam_handle_t *pamh, int item_type, const void **item);
#endif
