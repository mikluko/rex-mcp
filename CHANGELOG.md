# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/2.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.0] - 2026-12-13

### Added

- The MIT license.

### Fixed

- A binary built from the flake reports its version instead of `(devel)`.

## [0.1.0] - 2026-12-13

### Added

- An MCP server over standard input and output offers the methods of a Rex server as tools.
- The tools follow the method catalog of the connected Rex server, including after that server restarts.
- The `-access` flag limits the tools to `read-only`, `drive` or `admin`.
- The `-server` flag and `REX_SERVER` name a Rex server by its `unix://`, `http://` or `https://` address.
- The `-listen` flag serves MCP over HTTP to the users named by `-allow-subject`, who sign in with an OpenID Connect provider.
- The flake provides the package and `homeModules.default`, a home-manager module that runs the HTTP mode as a user service.
- The `terminal_capture` tool returns the last lines of a terminal.
