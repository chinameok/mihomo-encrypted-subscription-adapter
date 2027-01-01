# Changelog

All notable user-visible changes are recorded here. The project is pre-1.0;
minor releases may contain compatibility changes. Release notes are also
published on GitHub.

## [Unreleased]

## [0.1.1] - 2027-01-02

### Added

- `linux/arm64` static cross-build (`CGO_ENABLED=0`) and release archive
  (`mihomo-subscription-adapter-linux-arm64-<version>.tar.gz` with SHA-256
  checksum and GitHub build provenance).
- Manual release validation for all four platform archives, checksums, and
  GitHub provenance, with publishing disabled by default.

### Changed

- `set-password` now suppresses terminal echo in-process via
  `golang.org/x/term` instead of invoking an external `stty` binary, enabling
  interactive password entry on minimal BusyBox/OpenWrt systems and Windows
  while preserving non-TTY stdin input and mode-0600 credential storage.
- Release publishing now requires package and provenance verification and an
  unambiguous existing version tag. Validation creates only Actions artifacts
  and attestations, without creating a tag or formal release.
- CI and release builds now use Go `1.26.12` (patched standard library).

## [0.1.0] - 2026-10-31

### Added

- Initial local adapter for FlClash-encrypted Clash/Mihomo subscriptions.
- Bounded HTTPS fetch, AES-128-CBC/PKCS7 decryption, profile validation, and
  atomic last-known-good provider updates.
- Optional Mihomo controller refresh, protected local credentials, rollback,
  status, disable/enable commands, and a macOS LaunchAgent template.
- Public CI, cross-build and release workflows with checksums.

[unreleased]: https://github.com/chinameok/mihomo-encrypted-subscription-adapter/compare/v0.1.1...HEAD
[0.1.1]: https://github.com/chinameok/mihomo-encrypted-subscription-adapter/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/chinameok/mihomo-encrypted-subscription-adapter/releases/tag/v0.1.0
