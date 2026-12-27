package kubectlread

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKubeconfig(t *testing.T) {
	home := t.TempDir()
	read := filepath.Join(home, ".kube", "aosguard-read", "one.yaml")
	if err := os.MkdirAll(filepath.Dir(read), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(read, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args, kubeconfig, want string
	}{
		{args: "ops kubectl get pods --context one", want: read},
		{args: "ops kubectl get pods --context=one", want: read},
		{args: "ops kubectl get pods --context other --context one", want: read},
		{args: "ops kubectl rollout status deploy/x --context one", want: read},
		{args: "ops kubectl rollout restart deploy/x --context one"},
		{args: "ops kubectl apply -f x.yml --context one"},
		{args: "ops kubectl diff -f x.yml --context one"},
		{args: "ops kubectl get pods --context other"},
		{args: "ops kubectl get pods --context one --context other"},
		{args: "ops kubectl get pods --context ../aosguard-read/one"},
		{args: "ops kubectl get pods"},
		{args: "ops helm get pods --context one"},
		{args: "ops kubectl get pods --context one", kubeconfig: "/explicit"},
	} {
		env := map[string]string{"AOS_NATIVE_CANONICAL_HOME": home, "KUBECONFIG": tc.kubeconfig}
		got := Kubeconfig(strings.Fields(tc.args), func(name string) string { return env[name] })
		if got != tc.want {
			t.Errorf("Kubeconfig(%q, KUBECONFIG=%q) = %q, want %q", tc.args, tc.kubeconfig, got, tc.want)
		}
	}
}
