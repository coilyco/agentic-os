package main

// harnessCredential is what one harness reads from the launch environment.
// Accepting a key and forwarding it share this entry.
type harnessCredential struct {
	harness string
	// plain keys tune the provider and cross with or without --auth.
	plain []string
	// auth keys are logins, forwarded only under --auth. Any one set means no
	// credential file is projected.
	auth []string
}

// harnessCredentials is ordered because forwardedEnvironment keeps this order,
// plain keys first, and a launch plan lists the forwarded names in it.
var harnessCredentials = []harnessCredential{
	{harness: "goose", plain: []string{"GOOSE_PROVIDER", "GOOSE_MODEL", "OLLAMA_HOST"}},
	{harness: "claude", auth: []string{"ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"}},
	{harness: "codex", auth: []string{"CODEX_API_KEY", "CODEX_ACCESS_TOKEN", "OPENAI_API_KEY"}},
}

// environmentAuthKeys is the login keys one harness accepts from the environment.
func environmentAuthKeys(harness string) []string {
	for _, entry := range harnessCredentials {
		if entry.harness == harness {
			return entry.auth
		}
	}
	return nil
}

// forwardedCredentialKeys is every key a launch may forward, in forwarding order.
func forwardedCredentialKeys(includeAuth bool) []string {
	var keys []string
	for _, entry := range harnessCredentials {
		keys = append(keys, entry.plain...)
	}
	if includeAuth {
		for _, entry := range harnessCredentials {
			keys = append(keys, entry.auth...)
		}
	}
	return keys
}
