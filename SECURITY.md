# Reporting security issues

Please do not open a public issue for a vulnerability. Once the repository is public, use GitHub private vulnerability reporting. Until then, share a report with the project owner through a private channel. Include a minimal reproduction, affected version or commit, and impact; do not include live credentials or private downstream repositories.

BreakGuard runs untrusted code inside restricted Docker workers, but the Docker daemon and host kernel remain trusted. Read the [security model and limits](docs/security.md) before running an untrusted project.
