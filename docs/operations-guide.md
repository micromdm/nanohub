# NanoHUB Operations Guide

This is a brief overview of configuring and running the NanoHUB reference server. To get started quickly see the [Quickstart Guide](quickstart.md).

NanoHUB adapts and unifies NanoMDM, NanoCMD, and KMFDDM into a single MDM server. You'll want to explore those projects' documentation for specific operation.

> [!NOTE]
> The NanoMDM, NanoCMD, and KMFDDM APIs are at different URL paths, and use a different username, in NanoHUB than when those components run standalone. See [Component APIs](#component-apis).

> [!NOTE]
> NanoHUB depends on specific versions of each project. The upstream documentation links in this guide point to each project's latest (`main` branch) documentation, which may describe features or changes not in the version your NanoHUB release uses. Consult the [go.mod](../go.mod) file for which project versions correspond to your NanoHUB release.

## Command line flags

Command line flags can be specified using command line arguments or environment variables (in NanoHUB versions later than v0.1). Flags take precedence over environment variables, which take precedence over default values. Environment variables are denoted in square brackets below (e.g., [HELLO]), and default values are shown in parentheses (e.g., (default "world")). If an environment variable is currently set then the help output will add "is set" as an indicator.

### -h, -help

Built-in flag that prints all other available flags, environment variables, and defaults.

### -api-key string

* API key for API endpoints [NANOHUB_API_KEY]

API authentication is simply HTTP Basic authentication using "nanohub" as the username and the API key (from this flag) as the password. Omitting this flag turns off all API endpoints (and the `/migration` endpoint). See [Component APIs](#component-apis) below.

### -ca string

* path to PEM CA cert(s) [NANOHUB_CA]

Required. See the [`-ca` switch of NanoMDM](https://github.com/micromdm/nanomdm/blob/main/docs/operations-guide.md#-ca-string). Operation should be very similar.

### -intermediate string

* path to PEM intermediate cert(s) [NANOHUB_INTERMEDIATE]

See the [`-intermediate` switch of NanoMDM](https://github.com/micromdm/nanomdm/blob/main/docs/operations-guide.md#-intermediate-string). Operation should be very similar.

### -cert-header string

* HTTP header containing TLS client certificate [NANOHUB_CERT_HEADER]

See the [`-cert-header` switch of NanoMDM](https://github.com/micromdm/nanomdm/blob/main/docs/operations-guide.md#-cert-header-string). Operation should be very similar. If this option is not specified then `Mdm-Signature` header extraction is used (which requires the `SignMessage` MDM enrollment profile key to be set to true.)

### -checkin

* enable separate HTTP endpoint for MDM check-ins [NANOHUB_CHECKIN]

See the [`-checkin` switch of NanoMDM](https://github.com/micromdm/nanomdm/blob/main/docs/operations-guide.md#-checkin). Operation should be very similar.

### -debug

* log debug messages [NANOHUB_DEBUG]

Enable additional debug logging.

### -dump

* dump MDM requests and responses to stdout [NANOHUB_DUMP]

Dump MDM request bodies (i.e. complete Plists) to standard output for each request.

### -listen string

* HTTP listen address [NANOHUB_LISTEN] (default ":9004")

Specifies the listen address (interface & port number) for the server to listen on.

### -storage, -storage-dsn, & -storage-options

* -storage string
  * storage backend [NANOHUB_STORAGE] (default "file")
* -storage-dsn string
  * storage backend data source name [NANOHUB_STORAGE_DSN]
* -storage-options string
  * storage backend options [NANOHUB_STORAGE_OPTIONS]

The `-storage`, `-storage-dsn`, and `-storage-options` flags together configure the storage backend. `-storage` specifies the name of backend type while `-storage-dsn` specifies the backend data source name (e.g. the connection string). The optional `-storage-options` flag specifies options for the backend if it supports them. Currently only the `mysql` backend supports options; specifying any for the other backends is an error. If no `-storage` backend is specified then `file` is used as a default.

#### file backend

* `-storage file`

Configure the `file` storage backend. This backend manages MDM, DM, and workflow data within plain filesystem files and directories using a key-value storage system. It has zero dependencies, no options, and should run out of the box. The `-storage-dsn` flag specifies the root filesystem directory for the database. If no `-storage-dsn` is specified then `db` is used as a default. Subdirectories within this root are created for each subsystem:

* `mdm`: NanoMDM
* `dm`: KMFDDM
* `cmd`: the NanoCMD workflow engine
* `subsys-inventory`, `subsys-fvkey`, `subsys-profile`, and `subsys-cmdplan`: the NanoCMD subsystems

*Example:* `-storage file -storage-dsn /path/to/my/db`

#### mysql backend

* `-storage mysql`

Configures the MySQL storage backend. The `-storage-dsn` flag should be in the [format the SQL driver expects](https://github.com/go-sql-driver/mysql#dsn-data-source-name). MySQL 8.0.19 or later is required.

Be sure to create the storage tables in your database with the `schema.sql` file from each of:

* [NanoMDM](https://github.com/micromdm/nanomdm/blob/main/storage/mysql/schema.sql)
* [NanoCMD engine](https://github.com/micromdm/nanocmd/blob/main/engine/storage/mysql/schema.sql)
* [NanoCMD profile subsystem](https://github.com/micromdm/nanocmd/blob/main/subsystem/profile/storage/mysql/schema.sql)
* [KMFDDM](https://github.com/jessepeterson/kmfddm/blob/main/storage/mysql/schema.sql)

Use the schema files from the project versions that correspond to your NanoHUB release (see [go.mod](../go.mod)). Also consult each of those projects' documentation and monitor release notes for schema changes.

> [!WARNING]
> The mysql backend only provides storage for the NanoCMD profile subsystem, not the inventory, FileVault, or command plan subsystems. As a result the inventory, lock, FileVault enable, FileVault rotate, and command plan workflows are not available, nor are the inventory and command plan APIs. See [Workflows](#workflows) below.

Options are specified as a comma-separated list of "key=value" pairs. The mysql backend supports these options:

* `delete_completed_commands=1`, `delete_completed_commands=0`
  * This option turns on or off NanoMDM's command and response deleter. It is disabled by default. When enabled (with `delete_completed_commands=1`) command responses, queued commands, and commands themselves will be deleted from the NanoMDM tables after enrollments have responded to a command (with any status other than `NotNow`). This is the same as NanoMDM's own `delete` storage option. See the [NanoMDM docs](https://github.com/micromdm/nanomdm/blob/main/docs/operations-guide.md#mysql-storage-backend).

*Example:* `-storage mysql -storage-dsn nanohub:nanohub@/mydb`

*Example:* `-storage mysql -storage-dsn nanohub:nanohub@/mydb -storage-options delete_completed_commands=1`

#### inmem backend

* `-storage inmem`

Configures the `inmem` storage backend. Data is stored entirely in-memory and is completely volatile — the database will disappear the moment the server process exits. The `-storage-dsn` flag is ignored for this storage backend.

> [!CAUTION]
> All data is lost when the server process exits when using the in-memory storage backend.

*Example:* `-storage inmem`

### -dmshard

* enable DM shard management properties declaration [NANOHUB_DMSHARD]

Enable an always-on management properties declaration for every enrollment containing a `shard` payload key. See the [upstream docs](https://github.com/jessepeterson/kmfddm/blob/main/docs/operations-guide.md#-shard).

### -webhook-hmac-key string

* attaches an HMAC HTTP header to each webhook request using this key [NANOHUB_WEBHOOK_HMAC_KEY]

See the [`-webhook-hmac-key` switch of NanoMDM](https://github.com/micromdm/nanomdm/blob/main/docs/operations-guide.md#-webhook-hmac-key-string). Operation should be very similar. Only applies if `-webhook-url` is set.

### -webhook-url string

* URL to send requests to [NANOHUB_WEBHOOK_URL]

NanoMDM supports a MicroMDM-compatible [webhook callback](https://github.com/micromdm/micromdm/blob/main/docs/user-guide/api-and-webhooks.md) option. This switch turns on the webhook and specifies the target URL. Each webhook event includes the HTTP request's trace ID as its `event_id`.

### -auth-proxy-url string

* Reverse proxy URL target for MDM-authenticated HTTP requests [NANOHUB_AUTH_PROXY_URL]

Enables the authentication proxy and reverse proxies HTTP requests from the server's `/authproxy/` endpoints to this URL if the client provides the device's enrollment authentication. The proxied requests include the enrollment ID in the `X-Enrollment-ID` header and the request's trace ID in the `X-Trace-ID` header. See [docs](https://github.com/micromdm/nanomdm/blob/main/docs/operations-guide.md#authentication-proxy) for more.

### -ua-zl-dc

* reply with zero-length DigestChallenge for UserAuthenticate [NANOHUB_UA_ZL_DC]

By default NanoMDM will respond to a `UserAuthenticate` message with an HTTP 410. This effectively declines management of the user channel for that MDM user. Enabling this option turns on the "zero-length" Digest Challenge mode where NanoMDM replies with an empty Digest Challenge to enable management each time a client enrolls. See [docs](https://github.com/micromdm/nanomdm/blob/main/docs/operations-guide.md#-ua-zl-dc) for more.

### -migration

* HTTP endpoint for enrollment migrations [NANOHUB_MIGRATION]

NanoMDM supports a lossy form of MDM enrollment "migration." Essentially if a source MDM server can assemble enough of both Authenticate and TokenUpdate messages for an enrollment you can "migrate" enrollments by sending those Plist requests to the migration endpoint. Importantly this transfers the needed Push topic, token, and push magic to continue to send APNs push notifications to enrollments. The migration endpoint requires the `-api-key` flag to be set.

### -worker-interval uint

* interval for worker in seconds [NANOHUB_WORKER_INTERVAL] (default 300)

See the [`-worker-interval` switch of NanoCMD](https://github.com/micromdm/nanocmd/blob/main/docs/operations-guide.md#-worker-interval-uint). Operation should be very similar. Setting this flag to zero turns off the worker.

### -repush-interval uint

* interval for repushes in seconds [NANOHUB_REPUSH_INTERVAL] (default 86400)

See the [`-repush-interval` switch of NanoCMD](https://github.com/micromdm/nanocmd/blob/main/docs/operations-guide.md#-repush-interval-uint). Operation should be very similar. Repushes are sent by the worker, so this has no effect if the worker is turned off.

### -retro

* Allow retroactive certificate-authorization association [NANOHUB_RETRO]

By default NanoMDM disallows requests which did not have a certificate association setup in their Authenticate message. For new enrollments this is fine. However for enrollments that did not have a full Authenticate message (i.e. for enrollments that were migrated) they will lack such an association and be denied the ability to connect.

> [!WARNING]
> This switch turns on the ability for enrollments with no existing certificate association to create one, bypassing the authorization check and potentially spoofing migrated devices. Note if an enrollment already has an association this will not overwrite it; only if no existing association exists.

### -version

* print version and exit

Print version and exit.

## HTTP endpoints

### MDM

* Endpoint: `/mdm`

The primary MDM endpoint handling both command and report as well as check-in requests by default. If the check-in endpoint is enabled this endpoint only handles command and report requests.

### MDM Check-in

* Endpoint: `/checkin`

If enabled with the `-checkin` switch the check-in handler handles MDM check-ins and the primary MDM endpoint `/mdm` only handles command and report requests.

### Migration

* Endpoint: `/migration`

If enabled with the `-migration` switch this will allow MDM check-ins using just the supplied `-api-key` switch for authentication. In this way we effectively support MDM "migration."

### Authproxy

* Endpoint(s): `/authproxy/`

See the above `-auth-proxy-url` switch. If configured, URLs under this path will be reverse proxied with MDM authentication.

### Component APIs

* Endpoint(s): `/api/v1/`

The NanoHUB reference server "mounts" each project's API under its own web server. The API endpoints work the same as they do in each project, so their documentation (including their OpenAPI documentation) applies. However the URL paths and API authentication differ from running each project on its own:

| | Standalone project | NanoHUB |
|---|---|---|
| [NanoMDM](https://github.com/micromdm/nanomdm/) API | `/v1/…` | `/api/v1/nanomdm/…` |
| [NanoCMD](https://github.com/micromdm/nanocmd) API (including subsystems) | `/v1/…` | `/api/v1/nanocmd/…` |
| [KMFDDM](https://github.com/jessepeterson/kmfddm) API | `/v1/…` | `/api/v1/ddm/…` |
| KMFDDM DDM protocol endpoints | `/declaration-items`, `/tokens`, and `/declaration/{type}/{id}` | `/api/v1/ddm/declaration-items`, `/api/v1/ddm/tokens`, and `/api/v1/ddm/declaration/{type}/{id}`, with API authentication |
| API username | `nanomdm`, `nanocmd`, or `kmfddm` | `nanohub` |
| API key flag | `-api` | `-api-key` |

In other words: replace a project's `/v1` path prefix with its NanoHUB path and use `nanohub` as the API username. For example:

* To send an APNs push to ID `9876-5432-1012` you would send a request to `http://example.com:9004/api/v1/nanomdm/push/9876-5432-1012` using the `nanohub` username and NanoHUB API key and normal NanoMDM HTTP API semantics.
* To start the [io.micromdm.wf.devinfolog.v1 workflow](https://github.com/micromdm/nanocmd/blob/main/docs/operations-guide.md#device-information-logger-workflow)  on ID `9876-5432-1012` you would send a POST request to `http://example.com:9004/api/v1/nanocmd/workflow/io.micromdm.wf.devinfolog.v1/start?id=9876-5432-1012` using the `nanohub` username and NanoHUB API key and normal NanoCMD HTTP API semantics.
  * This also includes the "subsystem" API endpoints. For example to retrieve the FileVault Enable profile template you would send a GET to `http://example.com:9004/api/v1/nanocmd/fvenable/profiletemplate`.
* To retrieve a list of declarations you would send a GET to `http://example.com:9004/api/v1/ddm/declarations` using the NanoHUB API key and normal KMFDDM HTTP API semantics.
  * The three read-only DDM "protocol" endpoints mimic what an *actual device* might see when provided with the `X-Enrollment-ID` header.

The IDs used by all three APIs are NanoMDM enrollment IDs. See [NanoMDM's documentation on enrollment IDs](https://github.com/micromdm/nanomdm/blob/main/docs/operations-guide.md#enrollment-ids).

Some standalone project endpoints are not present in NanoHUB because NanoHUB handles them internally:

* KMFDDM's `/status` endpoint: devices send their DDM status reports over the MDM endpoints (`/mdm` or `/checkin`) instead. The reference server uses each request's trace ID as the status report ID.
* NanoCMD's `/webhook` endpoint: NanoCMD receives MDM events directly from NanoMDM instead of by webhook.

#### Tools and scripts

Some of these projects include tools and scripts that use their APIs. These need to be told the NanoHUB URL path and API username. For example, to use the [KMFDDM tools](https://github.com/jessepeterson/kmfddm/blob/main/docs/operations-guide.md#tools-and-scripts) with NanoHUB:

```bash
# port 9004 is the default NanoHUB port
export BASE_URL='http://[::1]:9004/api/v1/ddm'
export API_BASE_URL="$BASE_URL"
export API_USER='nanohub'
# the -api-key flag of NanoHUB
export API_KEY='supersecret'
# the ddm-*.sh scripts don't send API authentication but NanoHUB requires it
export CURL_OPTS="-u $API_USER:$API_KEY"
```

Note that some of tools may not support differing base URLs or paths.

### Version

* Endpoint: `/version`

Returns a JSON response with the version of the running NanoHUB server.

## Workflows

The reference server includes these [NanoCMD workflows](https://github.com/micromdm/nanocmd/blob/main/docs/operations-guide.md#workflows):

| Workflow | Name | Available with the mysql backend |
|---|---|---|
| [Certificate-Profile](https://github.com/micromdm/nanocmd/blob/main/docs/operations-guide.md#certificate-profile-workflow) | `io.micromdm.wf.certprof.v1` | yes |
| [Command Plan](https://github.com/micromdm/nanocmd/blob/main/docs/operations-guide.md#command-plan-workflow) | `io.micromdm.wf.cmdplan.v1` | no |
| [Device Information Logger](https://github.com/micromdm/nanocmd/blob/main/docs/operations-guide.md#device-information-logger-workflow) | `io.micromdm.wf.devinfolog.v1` | yes |
| [FileVault Enable](https://github.com/micromdm/nanocmd/blob/main/docs/operations-guide.md#filevault-enable-workflow) | `io.micromdm.wf.fvenable.v1` | no |
| [FileVault Rotate](https://github.com/micromdm/nanocmd/blob/main/docs/operations-guide.md#filevault-rotate-workflow) | `io.micromdm.wf.fvrotate.v1` | no |
| [Inventory](https://github.com/micromdm/nanocmd/blob/main/docs/operations-guide.md#inventory-workflow) | `io.micromdm.wf.inventory.v1` | no |
| [Lock](https://github.com/micromdm/nanocmd/blob/main/docs/operations-guide.md#lock-workflow) | `io.micromdm.wf.lock.v1` | no |
| [Profile](https://github.com/micromdm/nanocmd/blob/main/docs/operations-guide.md#profile-workflow) | `io.micromdm.wf.profile.v1` | yes |

All workflows are available with the file and inmem backends.
