# Security Policy

## Supported Versions

We provide security updates and patches for the current and previous minor versions of container-ctl:

| Version | Supported          |
| ------- | ------------------ |
| 0.23.x  | :white_check_mark: |
| 0.22.x  | :white_check_mark: |
| < 0.22  | :x:                |

## Reporting a Vulnerability

We take the security of container-ctl seriously. If you believe you have found a security vulnerability in container-ctl, please report it responsibly so that we can address it before public disclosure.

### How to Report

- **Preferred Method**: Use GitHub [Private Vulnerability Reporting](https://github.com/AndreyJVM/container-ctl/security/advisories/new) directly in this repository.
- **Alternative Method**: If you cannot use GitHub Advisories, email the maintainers at `andrey.vorobev.aqa@gmail.com` with the subject line `[SECURITY] container-ctl Vulnerability Report`.

Please include in your report:
- A description of the vulnerability and its potential impact.
- Clear steps to reproduce the issue (proof-of-concept script, terminal commands, or Docker configuration).
- The version of container-ctl, Docker engine, and host operating system where the issue was observed.

### What to Expect

- **Acknowledgment**: You will receive an acknowledgment of your report within 48 hours.
- **Assessment**: We will confirm the vulnerability and determine its severity and affected versions.
- **Fix & Disclosure**: We will work on a fix in a private branch, coordinate a release date with you, and credit you in the release notes (unless you prefer to remain anonymous).

Please **do not** report security vulnerabilities through public GitHub issues or discussions.
