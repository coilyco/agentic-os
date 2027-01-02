package main

import (
	"crypto/rand"
	"crypto/subtle"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

const (
	// The only relying party. A page outside its domain cannot assert, so the
	// daemon-served client on the tailnet name stays read-only. See docs/aterm-daemon.md.
	passkeyRPID   = "coilyco.dev"
	passkeyOrigin = "https://coilyco.dev"
	// An enrollment code is single use, and five wrong guesses burn it.
	enrollCodeTTL  = 10 * time.Minute
	enrollAttempts = 5
	// Letters and digits that survive being read aloud, no 0/o/1/l/i.
	enrollAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	passkeyFeature = "passkey"
)

// passkeyUser is the one person who can enroll, held as WebAuthn's user.
type passkeyUser struct {
	ID          []byte                `json:"id"`
	Credentials []webauthn.Credential `json:"credentials"`
	DeviceKeys  []deviceKey           `json:"device_keys,omitempty"`
	// Meta is when each passkey enrolled and last asserted, keyed by its key_id.
	Meta map[string]credentialMeta `json:"meta,omitempty"`
}

type credentialMeta struct {
	Enrolled time.Time `json:"enrolled"`
	LastUsed time.Time `json:"last_used,omitempty"`
}

// passkeyEntry is one enrolled credential as `treectl passkey list` shows it.
type passkeyEntry struct {
	Kind     string    `json:"kind"`
	KeyID    string    `json:"key_id"`
	Enrolled time.Time `json:"enrolled,omitzero"`
	LastUsed time.Time `json:"last_used,omitzero"`
	// Level and PublicKey describe a device key, for the sudo trusted-keys export.
	Level     string `json:"level,omitempty"`
	PublicKey string `json:"public_key,omitempty"`
}

// list is every enrolled credential, passkeys first.
func (s *passkeyStore) list() []passkeyEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sync()
	var out []passkeyEntry
	for _, held := range s.user.Credentials {
		id := rawURL.EncodeToString(held.ID)
		meta := s.user.Meta[id]
		out = append(out, passkeyEntry{Kind: "passkey", KeyID: id, Enrolled: meta.Enrolled, LastUsed: meta.LastUsed})
	}
	for _, held := range s.user.DeviceKeys {
		out = append(out, passkeyEntry{Kind: "device_key", KeyID: held.KeyID, Enrolled: held.Enrolled, LastUsed: held.LastUsed,
			Level: held.Level, PublicKey: rawURL.EncodeToString(held.PublicKey)})
	}
	return out
}

// revokeOne forgets the one credential whose key_id is given, leaving the rest enrolled.
func (s *passkeyStore) revokeOne(keyID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.follow != "" {
		return errFollowing
	}
	u := &s.user
	for i, held := range u.Credentials {
		if rawURL.EncodeToString(held.ID) == keyID {
			u.Credentials = slices.Delete(u.Credentials, i, i+1)
			delete(u.Meta, keyID)
			return s.save()
		}
	}
	for i, held := range u.DeviceKeys {
		if held.KeyID == keyID {
			u.DeviceKeys = slices.Delete(u.DeviceKeys, i, i+1)
			return s.save()
		}
	}
	return fmt.Errorf("no credential has key_id %q, `treectl passkey list` shows them", keyID)
}

// stamp records an enrollment or an assertion of the passkey with this id.
func (u *passkeyUser) stamp(id []byte, now time.Time, enrolled bool) {
	key := rawURL.EncodeToString(id)
	if u.Meta == nil {
		u.Meta = map[string]credentialMeta{}
	}
	meta := u.Meta[key]
	if enrolled {
		meta.Enrolled = now
	} else {
		meta.LastUsed = now
	}
	u.Meta[key] = meta
}

func (u *passkeyUser) WebAuthnID() []byte                         { return u.ID }
func (u *passkeyUser) WebAuthnName() string                       { return "kai" }
func (u *passkeyUser) WebAuthnDisplayName() string                { return "Kai" }
func (u *passkeyUser) WebAuthnCredentials() []webauthn.Credential { return u.Credentials }

// passkeyStore holds the enrolled credentials on disk and the enrollment code
// in memory, so a restart keeps the passkeys and drops an unspent code.
type passkeyStore struct {
	mu   sync.Mutex
	path string
	rp   *webauthn.WebAuthn
	user passkeyUser
	// roots is what a device key's attestation chain must lead to.
	roots *x509.CertPool
	// revocations is Google's attestation status list, read at enrollment.
	revocations revocationSource

	code     string
	expires  time.Time
	failures int
	now      func() time.Time

	// follow is a file another daemon published, which makes this store read-only. COI-3542
	follow, followed string
}

// passkeyOrigins is the built-in origin plus each allowed hosted page the relying party
// covers, so a client moved to a subdomain keeps its passkeys (COI-4799).
func passkeyOrigins(allowed []string) []string {
	origins := []string{passkeyOrigin}
	for _, origin := range allowed {
		page, err := url.Parse(origin)
		if err != nil || page.Scheme != "https" || origin == passkeyOrigin {
			continue
		}
		if host := page.Hostname(); host == passkeyRPID || strings.HasSuffix(host, "."+passkeyRPID) {
			origins = append(origins, origin)
		}
	}
	return origins
}

// passkeyAppOrigins keeps the android:apk-key-hash: origins an app's Credential Manager
// call carries (COI-6530). tooling-aterm-client/references/android-passkey.md
func passkeyAppOrigins(configured []string) (kept, dropped []string) {
	for _, origin := range configured {
		if strings.HasPrefix(origin, protocol.OpaqueOriginPrefixAndroidAPKKeyHash) && protocol.IsKnownOpaqueOrigin(origin) {
			kept = append(kept, origin)
		} else {
			dropped = append(dropped, origin)
		}
	}
	return kept, dropped
}

// newPasskeyStore loads path when set. An empty path keeps credentials in memory only.
// appOrigins are opaque origins of native apps, matched byte for byte.
func newPasskeyStore(path, rpID string, origins []string, appOrigins ...string) (*passkeyStore, error) {
	rp, err := webauthn.New(&webauthn.Config{
		RPDisplayName:   "Treehouse",
		RPID:            rpID,
		RPOrigins:       origins,
		RPOpaqueOrigins: appOrigins,
		// Assertion without user verification would be possession of the device alone.
		AuthenticatorSelection: protocol.AuthenticatorSelection{UserVerification: protocol.VerificationRequired},
	})
	if err != nil {
		return nil, err
	}
	store := &passkeyStore{path: path, rp: rp, now: time.Now, roots: pinnedRoots(), revocations: newGoogleRevocations()}
	if path == "" {
		return store, nil
	}
	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return store, nil
	case err != nil:
		return nil, err
	}
	if err := json.Unmarshal(raw, &store.user); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return store, nil
}

func (s *passkeyStore) enrolled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sync()
	return len(s.user.Credentials) > 0
}

// save writes the credentials through a rename, 0600, since a lost half-write
// would lock Kai out of her own seats.
func (s *passkeyStore) save() error {
	if s.path == "" || s.follow != "" {
		return nil
	}
	raw, err := json.Marshal(&s.user)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	temp := s.path + ".tmp"
	if err := os.WriteFile(temp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(temp, s.path)
}

// primary refuses on a store that follows another daemon's. Mint meets it as a gate and
// passkey_check reports it. COI-4003
func (s *passkeyStore) primary() error {
	if s.follow != "" {
		return errFollowing
	}
	return nil
}

// mintCode issues the one live enrollment code, replacing any earlier one.
func (s *passkeyStore) mintCode() (string, time.Duration, error) {
	if err := s.primary(); err != nil {
		return "", 0, err
	}
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		return "", 0, err
	}
	code := make([]byte, len(random))
	for i, b := range random {
		code[i] = enrollAlphabet[int(b)%len(enrollAlphabet)]
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.code, s.expires, s.failures = string(code), s.now().Add(enrollCodeTTL), 0
	return string(code), enrollCodeTTL, nil
}

func normalizeCode(code string) string {
	return strings.ToLower(strings.NewReplacer("-", "", " ", "").Replace(code))
}

// spendCode consumes the code when it matches, and burns it after too many misses.
func (s *passkeyStore) spendCode(given string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code == "" || !s.now().Before(s.expires) {
		s.code = ""
		return errors.New("no enrollment code is live, run `treectl passkey enroll` in a terminal")
	}
	if subtle.ConstantTimeCompare([]byte(normalizeCode(given)), []byte(s.code)) != 1 {
		if s.failures++; s.failures >= enrollAttempts {
			s.code = ""
		}
		return errors.New("that is not the enrollment code")
	}
	s.code = ""
	return nil
}

func (s *passkeyStore) beginEnroll() (*protocol.CredentialCreation, *webauthn.SessionData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.follow != "" {
		return nil, nil, errFollowing
	}
	if len(s.user.ID) == 0 {
		s.user.ID = make([]byte, 64)
		if _, err := rand.Read(s.user.ID); err != nil {
			return nil, nil, err
		}
	}
	var exclude []protocol.CredentialDescriptor
	for _, credential := range s.user.Credentials {
		exclude = append(exclude, credential.Descriptor())
	}
	return s.rp.BeginRegistration(&s.user, webauthn.WithExclusions(exclude))
}

func (s *passkeyStore) finishEnroll(session webauthn.SessionData, raw []byte) error {
	parsed, err := protocol.ParseCredentialCreationResponseBytes(raw)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.follow != "" {
		return errFollowing
	}
	credential, err := s.rp.CreateCredential(&s.user, session, parsed)
	if err != nil {
		return err
	}
	s.user.Credentials = append(s.user.Credentials, *credential)
	s.user.stamp(credential.ID, s.now().UTC(), true)
	return s.save()
}

func (s *passkeyStore) beginAssert(options ...webauthn.LoginOption) (*protocol.CredentialAssertion, *webauthn.SessionData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sync()
	if len(s.user.Credentials) == 0 {
		return nil, nil, errors.New("no passkey is enrolled, run `treectl passkey enroll` in a terminal")
	}
	return s.rp.BeginLogin(&s.user, options...)
}

// finishAssert verifies the signature, the origin, and user verification, then
// stores the credential back so its signature counter moves forward.
func (s *passkeyStore) finishAssert(session webauthn.SessionData, raw []byte) error {
	parsed, err := protocol.ParseCredentialRequestResponseBytes(raw)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sync()
	credential, err := s.rp.ValidateLogin(&s.user, session, parsed)
	if err != nil {
		return err
	}
	for i, held := range s.user.Credentials {
		if string(held.ID) == string(credential.ID) {
			s.user.Credentials[i] = *credential
		}
	}
	s.user.stamp(credential.ID, s.now().UTC(), false)
	return s.save()
}

// revoke forgets every passkey and device key, so a lost device stops mattering.
func (s *passkeyStore) revoke() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.follow != "" {
		return errFollowing
	}
	s.user = passkeyUser{}
	if s.path == "" {
		return nil
	}
	if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// passkeyStatePath is beside the session ledger, under the real home.
func passkeyStatePath() string {
	return filepath.Join(filepath.Dir(ledgerDir()), "passkeys.json")
}

func defaultPasskeys() *passkeyStore {
	store, err := newPasskeyStore("", passkeyRPID, []string{passkeyOrigin})
	if err != nil {
		panic("aterm: the passkey relying party is a constant and failed to build: " + err.Error())
	}
	return store
}
