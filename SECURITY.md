# Security Policy

## Reporting a vulnerability

Please **do not** open a public GitHub issue for security vulnerabilities.

Use GitHub's [Private Vulnerability Reporting](https://docs.github.com/en/code-security/how-tos/report-and-fix-vulnerabilities/report-privately) instead:

1. Go to the [Security tab](../../security) of this repository.
2. Click **"Report a vulnerability"**.
3. Fill in the form — include reproduction steps and any proposed fix.

You will be notified through GitHub when the report is acknowledged. Expect a first response within **7 days**.

## Supported versions

Only `main` is supported. There are no released versions yet.

## Scope

In scope:
- Tracker credentials, cookies, passkeys or API keys leaking into logs, errors, HTTP responses or download links.
- Requests without a valid API key getting results or downloads.
- An indexer definition making Stogarr send requests or credentials to a host other than the tracker it describes.
- File writes outside Stogarr's configured directories.

Out of scope:
- Findings that require pre-existing access to the host running Stogarr or to its configuration and environment.
- Vulnerabilities in trackers, download clients or other upstream software (report those upstream).
- Misconfigurations in deployments that are not this repository's defaults.
