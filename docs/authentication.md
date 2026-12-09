# Authentication

Sign in to [HiDevLab](https://hidevlab.huawei.com/) in your browser. In Developer Tools → **Application → Cookies → `https://hidevlab.huawei.com`**, copy the value of the `sessionId` cookie (for example `HIDEVGW...`; no `sessionId=` prefix is required—bare `sessionId` values, `sessionId=...`, and full `Cookie` headers are all accepted) and run:

```sh
hidevlab config set-cookie
hidevlab config status
hidevlab account whoami
```

Paste the `sessionId` value at the hidden prompt (`hidevlab config set-session` is an alias for `set-cookie`). The setter also reads a single line from piped stdin and automatically formats bare `sessionId` values as `sessionId=<value>`. Status prints each credential’s source and whether it is configured.

| Credential | Flag | Environment | Keyring account |
| --- | --- | --- | --- |
| Session cookie | `--cookie` | `HIDEVLAB_COOKIE` | `session-cookie` |
| Cached CSRF token | `--csrf-token` | `HIDEVLAB_CSRF_TOKEN` | `csrf-token` |

Each value is resolved independently in the order shown. Flags containing credentials may be visible in shell history and process listings. The keyring service is `hidevlab-cli` on Windows Credential Manager, macOS Keychain and Linux Secret Service.

For a headless environment, choose a private file with `--config PATH` on both setup and API commands. The file holds plaintext JSON and is written with mode 0600 on Unix. On Windows restrict access to your user with filesystem permissions. Use separate files for different accounts. A keyring failure is reported to the caller.

```sh
hidevlab config set-cookie --config ./session.json
hidevlab account whoami --config ./session.json
```

The client caches CSRF response headers. Before the first write with an empty cache it gets a token from the account endpoint. On CSRF expiry, concurrent requests share a refresh and each affected request is replayed once. An explicit CSRF flag or environment value seeds the in-memory token for that invocation. Use `config set-csrf-token` to seed the persistent cache or `config clear-csrf-token` to clear it.

A 401 ends the command and preserves saved credentials. Sign in again and run `hidevlab config set-cookie`. If an environment variable or flag supplies the cookie, update that source.

`env ssh ID --show-password` retrieves the SSH password and prints it to stdout. For a password-free configuration stanza use `env ssh ID --ssh-config`.
