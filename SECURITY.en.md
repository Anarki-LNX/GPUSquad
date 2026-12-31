# Reporting a security hole

[Deutsch](SECURITY.md) · **English**

**Please do not open a public issue for a security hole.** Use GitHub's private reporting instead:

1. Open the **Security** tab on the project page.
2. Click **Report a vulnerability**.
3. Describe what is possible and how to reproduce it.

Only you and the maintainers of the project can see the report.

## What to include

- the version (`kiserver version`) and your system
- what an attacker needs beforehand, for example an account or access to the same network
- the steps to reproduce it, ideally with `-simulate` or a test installation
- the worst that could happen

Only test on your own machine. Do not send real passwords, keys or conversations.

## What to expect

GPUSquad is a small hobby project. We cannot promise fixed response times, and there is no reward. We take every report seriously and will credit you once the hole is closed, if you like. Please give us time for a fix before you write about it in public.

## Supported versions

Only the latest one. At the moment that is 0.1.0, a preview.

## What GPUSquad is made for

A home network with people you trust. Running it on the open internet is not intended. No security company has audited it.

**Already known**, no need to report:

- An agent's command that you allowed to use the network can also reach devices in the home network.
- Whoever is root on the server can reach all data and recalculate the log.
- Without an installation, all parts run under one account. That is only meant for trying it out.
- On the other computer, the card helper normally runs under that person's account.

Please report holes in llama.cpp, stable-diffusion.cpp, SearXNG or other programs to those projects directly. If GPUSquad makes such a hole worse, we want to know too.

How the parts are separated is described in [Users and security](docs/en/users-and-security.md).
