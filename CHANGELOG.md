# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed

- Each package builds its scoped logger once instead of cloning the `slog`
  handler on every log call (`sdk`, `bot`, `news`, `pusher`, `core`).
- Renamed the per-package log attribute `component` to `pkg`
  (`2026/09/21 16:11:49 INFO ✓ node started pkg=sdk`) in `sdk`, `core`,
  `bot`, `news`, `pusher` and `migrations`.

## [v0.1.0] - 2026-09-20

### Backward Incompatible Changes

- Removed the SDK logging helpers `sdk.LogInit`, `sdk.LogMsg`, `bot.Logf`
  and `news.Service.Logf`; use `log/slog` directly.

### Added

- `GHOST_LOG_LEVEL` environment variable controls the bot log level
  (`info` by default, `debug` enables the trace logs).

### Changed

- Replaced the standard `log` package with `log/slog` in `sdk/**`, `core`
  and `storage/migrations`, using the default plain-text handler
  (`2026/09/20 13:57:28 INFO ✓ node started component=sdk`).
- Errors are logged at `Error` level with the cause in an `error` attribute
  instead of being formatted into the message; high-frequency traces moved
  to `Debug` and transient failures to `Warn`.
- Each package scopes its records with a `component` attribute (`sdk`, `bot`,
  `news`, `pusher`, `core`, `migrations`); migrations also add the
  `migration` name.
- Key lifecycle and failure lines keep the `✓`/`✕` markers.
