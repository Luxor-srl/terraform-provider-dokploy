# Changelog

All notable changes to this project will be documented in this file.

## Unreleased

### Added

- `dokploy_compose`: `env_unmanaged_keys` lists environment variables written outside Terraform, such as `IMAGE_TAG` set by CI before a deployment. Updates keep their current values in Dokploy instead of dropping them, imports leave them out of `env`, and defining one of them in `env` is a validation error.

## 0.1.0 (Unreleased)

### Initial Release

- Implemented different resources for managing Dokploy.
- Added Acceptance Tests for projects.
- Added manual testing sandbox.
