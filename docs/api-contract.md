# HiDevLab HTTP API & Authentication Contract

Verified against HiDevLab production web bundle (`https://hidevlab.huawei.com`, bundle `HiDevLabWeb/lst/static/index-DykY4JxA.js` and route chunks) and live gateway probe on 2026-12-09.

## 1. Base URL and Envelope

- **Origin**: `https://hidevlab.huawei.com`
- **Gateway prefix**: `/hidevlabgatewayservice/com.huawei.ipd.hicomputing.lab:hidevlabservice`
- **Full default base URL**:
  `https://hidevlab.huawei.com/hidevlabgatewayservice/com.huawei.ipd.hicomputing.lab:hidevlabservice`
- **Timeout**: Frontend uses `60s`; CLI defaults to `30s` (configurable via `--timeout`).
- **Standard JSON response envelope**:
  ```json
  {
    "code": 200,
    "msg": "success",
    "data": {}
  }
  ```
- **Observed live unauthenticated response** (`GET .../hidevlabservice/hwaccount/getUserInfo`):
  - HTTP `200`, header `x-login-url` present
  - Body: `{"code":401,"msg":"身份认证失败"}`
- **Status codes defined by frontend (`hr`)**:
  - `200`: `OK`
  - `400`: `BAD_REQUEST`
  - `401`: `UNAUTHORIZED` (session cookie missing or expired)
  - `403`: `FORBIDDEN` (also wraps CSRF expiration when JSON `httpCode == 412`)
  - `412`: `CSRF_OUTDATE`

## 2. Authentication, CSRF Refresh, and Caching Strategy

### Login Providers (Browser SSO)

HiDevLab authenticates users via browser OAuth/SSO redirects that issue session cookies on `hidevlab.huawei.com`:

- Huawei ID: `<base>/hidevlabservice/hwaccount/login?loginType=login&redirect=<url>`
- GitCode OAuth: `<base>/hidevlabservice/gitCode/oauth/login?loginType=login&redirect=<url>`
- GitHub OAuth: `<base>/hidevlabservice/gitHub/oauth/login?loginType=login&redirect=<url>`
- Logout: `<base>/hidevlabservice/hwaccount/logout?redirect=<url>`

The CLI never automates browser SSO or CAPTCHAs. The user logs into `https://hidevlab.huawei.com` in their browser and supplies their authenticated `Cookie` header (and optional initial `x-csrf-token`).

### Credential Precedence and Storage (mirroring `autodl-cli`)

- **Precedence**: `--cookie` -> `HIDEVLAB_COOKIE` -> system keyring (service `hidevlab-cli`, account `session-cookie`).
- **CSRF token cache**: Stored separately in the system keyring (service `hidevlab-cli`, account `csrf-token`), overridable via `--csrf-token` or `HIDEVLAB_CSRF_TOKEN`.
- **Explicit plaintext file**: `--config PATH` selects a plaintext JSON file (`0600` on Unix) instead of the system keyring. Keyring failures must never silently fall back to plaintext.
- **No secret leakage**: Never print raw cookies, CSRF tokens, or SSH passwords in logs, errors, `--dry-run`, or default table output. `env ssh` hides passwords unless `--show-password` is explicitly passed.

### CSRF Token Lifecycle and Single-Flight Refresh

Exact behavior mirrored from the production frontend client:

1. **Attach header**: On every request, send `Cookie: <cookie>` and, if a cached CSRF token exists, `x-csrf-token: <csrf_token>`. Also send `Referer: https://hidevlab.huawei.com/`.
2. **Capture rotated token**: On every HTTP response, if the `x-csrf-token` response header is non-empty, update the in-memory CSRF token and persist it to the configured credential store/cache.
3. **Bootstrap when missing**: Before mutating requests (`POST`/`PUT`/`DELETE`) when no cached CSRF token exists, or when triggered by `412`, call `GET /hidevlabservice/hwaccount/getUserInfo` to obtain a fresh `x-csrf-token` response header.
4. **Refresh on CSRF expiration (max 1 retry)**:
   - Trigger condition: HTTP status `412` (`CSRF_OUTDATE`), OR HTTP status `403` with response body `httpCode == 412` (or `code == 412`), provided the failing request URL is not `/hidevlabservice/hwaccount/getUserInfo`.
   - Action: Execute a single-flight `GET /hidevlabservice/hwaccount/getUserInfo`, persist the returned `x-csrf-token`, and replay the original request **at most once** (`MAX_REFRESH_TOKEN_TIME = 1`).
5. **Session expiration (`code == 401` or HTTP `401`)**:
   - Do **not** retry, do **not** open a browser, and do **not** erase or overwrite stored credentials.
   - Return a clear error instructing the user to refresh their session cookie via `hidevlab config set-cookie`.

## 3. Verified HTTP API Endpoints

All paths below are relative to `<baseURL>`.

### Account, Permission, and Quota

| Method | Path | Purpose | Key Request / Response Notes |
| --- | --- | --- | --- |
| `GET` | `/hidevlabservice/hwaccount/getUserInfo` | Current user info & CSRF refresh | Returns `userName`, `loginID`, `userId`, `accountType` (`external`/`inner`), etc. Response header carries `x-csrf-token`. |
| `GET` | `/hidevlabservice/account/linkedAccounts` | Linked third-party accounts | HWID, GitCode, GitHub binding list |
| `GET` | `/hidevlabservice/webIde/hasPermission` | Online-develop access status | `data`: `"true"`, `"pending"`, etc. |
| `GET` | `/hidevlabservice/webIde/configuration` | Environment quota config | `data.maxEnvItems` |
| `GET` | `/hidevlabservice/webIde/get-npu-card-hours?experienceScene=normal` | NPU card-hour balance | `experienceScene`: `normal` or `beta`; returns `usable` and usage fields |
| `GET` | `/hidevlabservice/webIde/getUserUsedTime` | User time usage summary | Usage breakdown |
| `GET` | `/hidevlabservice/ide/listApplyExperienceDuration` | Duration application records | List of card-hour extension requests |

### Catalog (Defaults, Device Types, Images, Flavors)

| Method | Path | Purpose | Key Request / Response Notes |
| --- | --- | --- | --- |
| `GET` | `/hidevlabservice/webIde/loadDefaultData` | Default env name & max count | `data`: `{devEnvName, maxEnvItems}` |
| `GET` | `/hidevlabservice/webIde/listDeviceType` | Available NPU chip generations | `data`: `{devices: [...], defaultDevice: "910C"}` |
| `GET` | `/hidevlabservice/webIde/listImage?modelType=<MODEL>` | Recommended images for modelType | `data`: `{result: [...], category: [...]}` |
| `GET` | `/hidevlabservice/webIde/listFlavor?computeType=2&modelType=<MODEL>[&imageId=<ID>]` | Available compute flavors | `computeType=2` for online-develop; returns flavor array (`value`, label, specs) |
| `GET` | `/hidevlabservice/webIde/validateCustomImageUrl?url=<URL>` | Validate custom container image | `data`: empty/falsy when valid, error message string when invalid |

### Online-Develop Environment Lifecycle (`webIde` & `multipleIde`)

| Method | Path | Purpose | Request Body / Notes |
| --- | --- | --- | --- |
| `GET` | `/hidevlabservice/webIde/listDevEnv` | List all environments | Returns array of env objects (`id`, `devEnvName`, `status`, `envIdleFlag`, `flavor`, `modelType`, etc.) |
| `GET` | `/hidevlabservice/webIde/getStatus/{id}` | Lightweight env status | `data`: status string (`running`, `stopped`, `starting`, `disconnecting`, `deleting`, `disconnect`, `deleted`) |
| `POST` | `/hidevlabservice/webIde/checkStatus/{id}` | Detailed env status & WebIDE URL | `data`: `{status, ideRequestUrl, overLimitTime, exceptionDesc, isConnectOvertime}` |
| `POST` | `/hidevlabservice/multipleIde/batchQueryStatus` | Batch status query | `{"devEnvIds": ["id1", ...]}` |
| `POST` | `/hidevlabservice/multipleIde/createEnv` | Create one or more environments | `{"computeType": 2, "envType": "multiple", "ideDevs": [{"computeType": "2", "modelType": "910C", "image": "<imgId>", "customImageUrl": "", "devEnvName": "<name>", "flavor": "<flavor>", "storeSize": <size>}]}` |
| `POST` | `/hidevlabservice/webIde/connect/{id}` | Start / boot environment (starts card-hour billing) | Returns `{waitFlag, overLimitTime, status, exceptionDesc}` (`waitFlag: true` means resource contention/queuing) |
| `POST` | `/hidevlabservice/multipleIde/batchConnect` | Batch start environments | `{"devEnvIds": ["id1", ...]}` |
| `POST` | `/hidevlabservice/webIde/stop/{id}` | Stop / power off environment (stops billing, preserves mounted dir) | Empty body |
| `POST` | `/hidevlabservice/multipleIde/batchStop` | Batch stop environments | `{"devEnvIds": ["id1", ...]}` |
| `POST` | `/hidevlabservice/webIde/delete/{id}` | Permanently delete environment | Destructive; CLI requires `--yes` |
| `POST` | `/hidevlabservice/multipleIde/batchDelete` | Batch delete environments | `{"devEnvIds": ["id1", ...]}`; destructive; CLI requires `--yes` |
| `GET` | `/hidevlabservice/multipleIde/{id}/spec/switchable-generations` | Query switchable NPU generations | `data`: `{allowedGenerations: [...], currentGeneration: "..."}` |
| `PUT` | `/hidevlabservice/multipleIde/{id}/spec` | Switch environment flavor (takes effect on next boot) | `{"newFlavor": "<flavorValue>"}` |
| `GET` | `/hidevlabservice/webIde/listLongTermIdleEnv` | List long-term idle environments | Returns array with `idleDuration` |

### SSH, Resource Info, and CANN Upgrade

| Method | Path | Purpose | Notes |
| --- | --- | --- | --- |
| `GET` | `/hidevlabservice/webIde/querySshConnection/{id}` | Fetch SSH connection command | `data`: SSH command string (e.g. `ssh -p <port> <user>@<host>`) |
| `GET` | `/hidevlabservice/webIde/querySshPassword/{id}` | Fetch SSH password | **Sensitive**; only call when user passes `--show-password` |
| `GET` | `/hidevlabservice/webIde/resourceInfo/{id}` | Environment resource details | Hardware & mount info |
| `POST` | `/hidevlabservice/webIde/reportConnect` | Report connect event | `{"connectType": "ssh-link" \| "webIde", "devEnvId": "<id>"}` |
| `GET` | `/hidevlabservice/cann/queryVersion/{id}` | Query installed/available CANN versions | `currentVersion`, `versionList`, `status`, `process` |
| `POST` | `/hidevlabservice/cann/upgrade` | Upgrade CANN version | `{"devEnvId": "<id>", "version": "<ver>", "isForce": 1}` |
