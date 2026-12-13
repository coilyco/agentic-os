# AOS connectivity

## AOS standalone connectivity

AOS preserves the operator's MCP connectivity baseline when AOS owns the
container. This bootstrap behavior does not change the selected role's
authority.

## MCP inventory

AOS discovers the resolved host `~/.mcporter/mcporter.json` when that file is
present. The launcher mounts only that inventory read-only. It does not mount
host HOME, OAuth caches, or unrelated harness configuration.

Container bootstrap uses the AOS projector after projecting harness defaults.
Claude and Codex receive native MCP registrations. Every harness receives the
mcporter inventory as an on-demand CLI fallback. The same projector backs
[native environment convergence](aos-convergence.md), so staged and host
registries share one validation and rendering contract.

## Tailnet HTTP endpoints

AOS joins the shared `ward-tailnet` Docker network when it exists and exports
`AOS_TAILNET_SOCKS5=socks5h://tailscale-proxy:1055` for tools that support
SOCKS without a global proxy.

It also resolves each HTTP MCP hostname on the host. For an address inside a
Tailscale range it rewrites that endpoint in the ephemeral inventory to a
private loopback port, starts an unprivileged TCP bridge, and sends bridge
traffic through `tailscale-proxy:1055`. The bridge sends the resolved tailnet
address to the proxy, so it does not depend on proxy-side MagicDNS, and public
endpoints keep their URLs.

Bridging supports `http` only. AOS rejects a detected tailnet `https` endpoint
rather than silently breaking TLS hostname validation.

## Host network

`aoscompose` and `aoscomposed` launch with Docker host networking. Private tools
should bind `127.0.0.1:<port>`, which opens at that URL from the host browser.
This mode replaces `ward-tailnet` for these aliases. Bare `aos --role ...`
keeps network ownership.

## Outage behavior

MCP registration remains visible when the standing proxy is cycling. Calls to
tailnet-only endpoints fail until infrastructure restores the proxy. A running
standalone agent can use the bridge after the proxy returns because each bridge
dials the proxy for every new connection.

The infrastructure tailscale-proxy role owns proxy convergence. AOS neither
starts nor repairs that service.

The host inventory is operator configuration, not role policy. Projection adds
tool discovery and network reach only. `--role` still selects context
and `--composed` still selects agent-compose projection.

## AOS kubeconfig projection

AOS can project one operator-selected host kubeconfig into the full compatibility
container when AOS owns the standalone runtime:

```bash
aos \
  --agent codex \
  --role sysadmin-senior \
  --composed \
  --kubeconfig "/operator configs/homelab.yaml"
```

There is no default host path. The operator must select the source explicitly.
AOS resolves the path, requires a readable regular file, and verifies that it is
a single structurally valid Kubernetes `v1` `Config` document before Docker
starts.

### Role boundary

Every standalone role may receive the selected kubeconfig. The explicit
`--kubeconfig` flag is the only gate, so a launch either projects the source it
was handed or fails loudly on a missing, malformed, or irregular file. No role
slug narrows that, `engineer` and `qa` included.

The mount belongs to the standalone AOS runtime. It does not transfer a
permission into Ward, agent-compose, or AOSguard merely because those layers
use the same role slug.

### Container projection

AOS passes the selected path to Docker as one bind-mount argument, so host paths
containing spaces remain intact. The file mounts read-only at:

```text
/run/aos/kubeconfig
```

The child process receives:

```text
KUBECONFIG=/run/aos/kubeconfig
```

The mount exposes the selected document and nothing else from the host
Kubernetes configuration directory.

### Binary, credentials, and transport

The full dev-base image ships the `kubectl` client binary. A binary in an
image is not live cluster access. Access exists only when container bring-up
also supplies all of the following:

* an authorized standalone role
* an explicitly selected kubeconfig
* network transport that can reach the kubeconfig's cluster endpoint

Private-network composition remains independent, and projection does not infer
cluster transport from the credential document. AOS can attach the container
to `ward-tailnet` and expose `AOS_TAILNET_SOCKS5` alongside the kubeconfig
mount. The kubeconfig or invoked client still has to select the appropriate
proxy or otherwise use a reachable endpoint. Kubeconfig projection neither
starts nor repairs private-network infrastructure.
