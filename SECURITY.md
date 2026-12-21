# Security policy

Ornadoc is built to render untrusted documents safely, so we treat escapes from that promise as vulnerabilities: HTML, CSS or JS injection, reading files outside the document's folder, requests to private networks during PDF export, and documents that hang or exhaust a build.

## Reporting a vulnerability

Please report it privately through [GitHub's private vulnerability reporting](https://github.com/ornadoc/ornadoc/security/advisories/new). Do not open a public issue.

Include the Ornadoc version (`orna version`), a minimal document that shows the problem, and what you expected to happen. We will reply as soon as we can and credit you in the release notes unless you prefer otherwise.

## Supported versions

Only the latest release gets security fixes.
