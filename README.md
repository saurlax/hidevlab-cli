# HiDevLab CLI

[![Build](https://github.com/saurlax/hidevlab-cli/actions/workflows/build.yml/badge.svg?branch=main)](https://github.com/saurlax/hidevlab-cli/actions/workflows/build.yml)
[![Go](https://img.shields.io/badge/go-1.26-blue)](go.mod)

Manage HiDevLab NPU development environments from the terminal. Inspect your card-hour balance, choose a device and image, start or stop environments, and retrieve SSH connection details.

## Getting started

From a checkout of this repository, install with Go 1.26 and add your Go binary directory to `PATH`.

```sh
go install ./cmd/hidevlab
hidevlab --version
hidevlab config set-cookie
hidevlab account whoami
hidevlab account quota
hidevlab env list
```

At the hidden prompt, paste the `sessionId` cookie value from Developer Tools → Application → Cookies → `https://hidevlab.huawei.com` (no `sessionId=` prefix required; full `Cookie` headers are also accepted). The default store is the system keyring. See the [authentication guide](docs/authentication.md) for browser instructions and headless use.

## Use

Choose a model, image and flavor from the catalog. Substitute the returned values for `IMAGE_ID` and `FLAVOR` before creating an environment.

```sh
hidevlab catalog devices
hidevlab catalog images --model-type 910C
hidevlab catalog flavors --model-type 910C --image-id IMAGE_ID
hidevlab env create --name training --model-type 910C --image IMAGE_ID --flavor FLAVOR --dry-run
```

Remove `--dry-run` to create the environment. Use its ID in subsequent commands. Starting an environment consumes card hours. If startup returns `waitFlag: true`, check its status before issuing another start.

```sh
hidevlab env start ID
hidevlab env check ID
hidevlab env ssh ID --ssh-config --host-alias training
hidevlab env stop ID
```

| Command group | Operations |
| --- | --- |
| `account` | `whoami`, `permission`, `quota`, `usage`, `linked` |
| `catalog` | `defaults`, `devices`, `images`, `flavors`, `validate-image` |
| `env` | `list`, `status`, `check`, `create`, `start`, `stop`, `delete`, `spec-generations`, `switch-spec`, `ssh`, `resource`, `idle`, `cann-version`, `cann-upgrade` |
| `config` | `set-cookie`, `set-csrf-token`, `clear-csrf-token`, `status` |
| `completion` | `bash`, `zsh`, `fish`, `powershell` |

`env status`, `start`, `stop` and `delete` accept multiple IDs. Deletion requires `--yes`. Use `--help` on a command for its arguments and options.

## Scripting

`--json` emits the complete successful gateway envelope. `--dry-run` prints the request method, URL and body offline. Request previews include values supplied in command arguments. Use `--timeout` to change the 30-second per-request limit. Supply a trusted gateway with `--base-url` when overriding the production destination.

| Exit code | Meaning |
| --- | --- |
| 0 | Success or help |
| 1 | Credential, network, gateway or output error |
| 2 | Usage error, with command help |

## Development

```sh
go vet ./...
go test -race ./...
go build ./cmd/hidevlab
```

See the [development and packaging guide](docs/development.md) and the [gateway contract](docs/api-contract.md).
