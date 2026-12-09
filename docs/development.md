# Development and packaging

Build with Go 1.26. The entry point in `cmd/hidevlab` passes interrupt cancellation and process streams to the Cobra command tree. Commands build requests in `internal/cli`; the same request drives both the offline preview and the live call. The HTTP client in `internal/api` owns timeouts, response decoding, CSRF rotation and replay. The CLI selects a credential store from `internal/config`.

## Local checks

```sh
go mod tidy
gofmt -w cmd internal scripts
go vet ./...
go test -race ./...
go build ./cmd/hidevlab
go mod verify
```

The race detector requires cgo and a compatible C compiler. Tests use local HTTP servers, mock keyrings and temporary files. To verify against a signed-in account, run `hidevlab account whoami`, `hidevlab account quota` and `hidevlab env list --json`. For an existing environment compare `hidevlab env status ID` with its console status.

## Distribution

```sh
go run ./scripts/package -version dev
```

The packager writes Linux and macOS tarballs, Windows zip files and SHA-256 checksums to `dist/`. Each platform has amd64 and arm64 builds. Archives include the binary, README and license.

CI checks formatting, vets, runs race tests and verifies modules on Linux, macOS and Windows. The shared build workflow packages the six binaries after tests pass. The release workflow runs for version tags such as `v1.2.3` and can be rerun manually on a version tag. It verifies and publishes the checksummed build artifacts. A tag with a suffix such as `-rc.1` creates a prerelease.
