---
title: A //go:debug line sets a default that the GODEBUG environment variable overrides
date: 2026-12-02
category: best-practices
module: cmd/pql
problem_type: best_practice
component: tooling
severity: high
framework_version: Go 1.27.4
applies_when:
  - "A security property of a release build depends on a GODEBUG setting"
  - "Code must ignore an environment variable the standard library reads, such as SSL_CERT_FILE or SSL_CERT_DIR"
  - "A plan or review proposes a //go:debug directive as the guard"
tags: [godebug, go-debug-directive, tls, x509, ssl-cert-file, root-pool, darwin, relay]
---

# A //go:debug line sets a default that the GODEBUG environment variable overrides

## Context

The phase 5 plan for live and replay grading ([plan](../../plans/2026-12-02-1200-feat-live-and-replay-grading-plan.md), KTD6) needs a release `pql` to verify the upstream API's TLS certificate against the operating system's roots only, whatever `SSL_CERT_FILE` and `SSL_CERT_DIR` say (LR22). Otherwise a root file named in `pql`'s environment could make the relay trust a host that then receives the subject's real key.

Go 1.27's `crypto/x509` honours both variables on darwin too, unless the `x509sslcertoverrideplatform` setting is `0` (`loadSystemRoots`, in file `root.go` of package `crypto/x509` in the Go 1.27.4 source). The first draft of KTD6 put a `//go:debug x509sslcertoverrideplatform=0` directive in `cmd/pql` for darwin and unset the variables in `main` only on Linux. Three reviewers of the plan found the hole independently, and the Go source confirmed it.

## Guidance

A `//go:debug` line is a default, not a pin. Go's rule (the Go 1.27.4 source tree's `doc/godebug.md`, "Default GODEBUG Values") is: "When a GODEBUG setting is not listed in the environment variable, its value is derived from … explicit `//go:debug` lines in the program." When the setting is listed in `GODEBUG`, the environment wins. So `GODEBUG=x509sslcertoverrideplatform=1 SSL_CERT_FILE=<file> pql …` brings the on-disk root file back on darwin, directive or not.

Enforce a security-relevant setting in code:

1. Remove the variables the standard library would read before anything reads them. `loadSystemRoots` calls `os.Getenv` for both variables when the system pool first loads, so unsetting both as the first statement of `main` works on every system:

   ```go
   func main() {
       clearCertOverrides() // os.Unsetenv("SSL_CERT_FILE"); os.Unsetenv("SSL_CERT_DIR")
       // …
   }
   ```

2. Keep the `//go:debug` directive only as a second guard.
3. Test with the environment set against you. The gate test sets `SSL_CERT_FILE` to a test root and also sets `GODEBUG=x509sslcertoverrideplatform=1`, and expects the connection to be refused. A test that sets only `SSL_CERT_FILE` passes with the hole open.

The rule is in `CODING_STANDARDS.md` under Tests. It is the same family as [an appended environment value losing to the inherited copy](appended-environment-value-loses-to-inherited-copy.md): an environment value the code did not expect silently defeats the value it set.

## Why This Matters

A release build that trusts an attacker's root hands the subject's real API key to that host. Nothing in a normal run shows it: the directive is in the source, the build info lists the default, and a test without `GODEBUG` stays green. Enforcing in code also removes the plan's dependence on a GODEBUG setting that Go may retire in a later release, which the first draft carried as a toolchain-pin risk.

## When to Apply

Whenever a guarantee is phrased "whatever the environment says" and the standard library reads that environment: certificate locations, proxies (`HTTP_PROXY`, handled in this plan by `Proxy: nil` on the transport), or any behaviour a GODEBUG key switches.

## Examples

Before (plan draft, KTD6):

> On darwin, a `//go:debug x509sslcertoverrideplatform=0` directive goes in `cmd/pql`. On Linux, the first statement of `main` removes both variables from `pql`'s own environment, before any root pool loads.

After (plan, KTD6):

> On every system, the first statement of `main` removes both variables from `pql`'s own environment, before any root pool loads … On darwin, a `//go:debug x509sslcertoverrideplatform=0` directive in `cmd/pql` is a second guard only, because a `GODEBUG` environment value overrides a `//go:debug` line.
