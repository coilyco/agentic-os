package main

import (
	"errors"
	"strings"
)

// passkeyGate is a check a mint or revoke meets: enforce acts, probe only reports. One
// list serves both, so a dry run cannot pass a gate the real call refuses.
type passkeyGate struct {
	enforce func() error
	probe   func() passkeyCheck
}

// mintOff is a server's answer to a mint: a device unlocks through its Google account
// at Treehouse accounts, so a durable or ephemeral host mints no enrollment code.
func mintOff() error {
	return withReason(reasonMintOff, errors.New("this host is a server, so a device unlocks through its Google account at Treehouse accounts and no enrollment code is minted here"))
}

const mintWhat = "mint a code that lets a new device type into treehouse seats"

// adminGates are kind's gates in the order it meets them.
func (u *localUsers) adminGates(cl *client, kind string) []passkeyGate {
	browser := func() error {
		if cl.web {
			return withExit(exitUsage, errors.New("a passkey is minted and revoked from a terminal, not a browser"))
		}
		return nil
	}
	gates := []passkeyGate{{enforce: browser, probe: func() passkeyCheck {
		// A browser is refused as itself, and Kai's terminal is not one.
		return gateResult("caller", browser(), func(error) bool { return true })
	}}}
	if kind == "passkey_mint" {
		gates = append(gates, passkeyGate{enforce: u.passkeys.primary, probe: func() passkeyCheck {
			return gateResult("primary", u.passkeys.primary(), func(error) bool { return false })
		}})
	}
	switch {
	case u.personalHost() && kind == "passkey_mint" && u.approveEnrollments && u.passkeys.enrolledAny():
		gates = append(gates, passkeyGate{
			enforce: func() error { return u.awaitApproval(cl, kind, mintWhat) },
			probe: func() passkeyCheck {
				return passkeyCheck{Name: "approval", State: checkPass, Detail: "a personal host holding a key asks an enrolled device to approve, for up to 5 minutes"}
			},
		})
	case u.personalHost():
		gates = append(gates, passkeyGate{
			enforce: func() error { return u.provePresence(cl, kind) },
			probe: func() passkeyCheck {
				if err := touchIDProbe(); err != nil {
					return passkeyCheck{Name: "touch_id", State: checkFail, Detail: "a personal host asks Touch ID, which is not ready here: " + err.Error()}
				}
				return passkeyCheck{Name: "touch_id", State: checkPass, Detail: "a personal host asks Touch ID, which is ready, so a real enroll prompts for it here"}
			},
		})
	default:
		walk := func() error {
			return u.host.typingRefusal(cl, "a process inside a treehouse session cannot mint or revoke a passkey, use a terminal of your own")
		}
		gates = append(gates, passkeyGate{enforce: walk, probe: func() passkeyCheck {
			return gateResult("session", walk(), func(err error) bool {
				return cl.web || cl.remote || reasonFor(err) == reasonSessionDescendant
			})
		}})
		if kind == "passkey_mint" {
			gates = append(gates, passkeyGate{enforce: mintOff, probe: func() passkeyCheck {
				return gateResult("mint_off", mintOff(), func(error) bool { return false })
			}})
		}
	}
	return gates
}

// touchIDProbe is whether Touch ID could prompt, asked with no interaction allowed, which
// LocalAuthentication answers -1004 when it would have prompted. TestMain swaps it.
var touchIDProbe = func() error {
	err := touchIDPrompt("check that Touch ID is ready", true)
	if err == nil || strings.Contains(err.Error(), "(-1004)") {
		return nil
	}
	return err
}

// passkeyCheckFrame answers passkey_check with every mint gate's probe, and the publish
// target when the caller names one. It mints nothing and prompts for nothing.
func (u *localUsers) passkeyCheckFrame(cl *client, message frame) error {
	var checks []passkeyCheck
	for _, gate := range u.adminGates(cl, "passkey_mint") {
		checks = append(checks, gate.probe())
	}
	if message.PasskeysSSM != "" {
		detail, err := publishReady(message.PasskeysSSM)
		checks = append(checks, publishResult(detail, err))
	}
	return cl.c.write(frame{Type: "passkey_checked", ID: message.ID, PasskeyChecks: checks})
}
