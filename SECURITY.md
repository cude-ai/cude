# Reporting a security issue

For a suspected vulnerability, use **Security → Report a vulnerability** on GitHub if available. If private reporting is unavailable, ask the maintainers for a private channel without disclosing details. Never share credentials, dashboard links, logs containing personal information or exploit details in public issues.

## Trust boundaries

- Treat the private CLI dashboard link as installation-wide owner access. Use [separate organization workspaces](docs/organizations.md) and dedicated Runner accounts or machines. Keep the hub on loopback or behind a trusted HTTPS proxy. Protect the private administrator link and the entire data volume.
- All members can operate their organization’s registered machines and manage its development resources. Use trusted runners under dedicated accounts. Keep secrets out of instructions, tasks and examples.
- Check every change against the intended repository and revision. Treat generated code, repository content and provider responses as untrusted input.
- Only the Hub operator may provision [temporary bot credentials](docs/bot-preflight.md) through the private container socket. Keep credential material out of Runner workspaces and command arguments. Independently revoke credentials at the provider when finished.
- This is a developer preview. Binaries are unsigned. Build from a reviewed revision and keep independent backups of the hub and runner data before upgrades.
- Cude has no responsibility for releases or environments. Project owners manage downstream automation outside Cude.
