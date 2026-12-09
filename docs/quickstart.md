# NanoHUB Quickstart Guide

This guide is a quick way to get a functioning NanoHUB reference server up and running. See the [Operations Guide](operations-guide.md) for details on configuring the server.

NanoHUB's requirements are the same as NanoMDM's: an APNs push certificate, an ACME (or SCEP) server to issue device identity certificates, an enrollment profile, and a TLS reverse proxy (NanoHUB itself only serves plain HTTP). The [NanoMDM Quickstart Guide](https://github.com/micromdm/nanomdm/blob/main/docs/quickstart.md) walks through setting these up. Where it uses NanoMDM, use NanoHUB with these differences:

1. Start NanoHUB with the SCEP CA certificate and an API key:
   ```bash
   ./nanohub -ca ca.pem -api-key supersecret -debug
   ```
   By default NanoHUB listens on port 9004 and stores its data in the `db` directory.
1. Upload your APNs push certificate and private key:
   ```bash
   cat /path/to/push.pem /path/to/push.key | curl -T - -u nanohub:supersecret 'http://[::1]:9004/api/v1/nanomdm/pushcert'
   ```
1. Enroll a device using an enrollment profile with its `ServerURL` pointing at NanoHUB's `/mdm` endpoint (through your TLS reverse proxy) and with `SignMessage` set to true.
1. Send the device an APNs push using its enrollment ID:
   ```bash
   curl -u nanohub:supersecret 'http://[::1]:9004/api/v1/nanomdm/push/99385AF6-44CB-5621-A678-A321F4D9A2C8'
   ```
1. Start a workflow. For example the device information logger workflow logs the device's responses to the NanoHUB log:
   ```bash
   curl -u nanohub:supersecret -X POST 'http://[::1]:9004/api/v1/nanocmd/workflow/io.micromdm.wf.devinfolog.v1/start?id=99385AF6-44CB-5621-A678-A321F4D9A2C8'
   ```

## Next steps

NanoHUB includes NanoMDM, NanoCMD, and KMFDDM, so their quickstart guides can pick up from here. Skip their server setup sections (NanoHUB already runs those components and connects them to NanoMDM) and use NanoHUB's API paths and username instead. See [Component APIs](operations-guide.md#component-apis) for the differences.

* [NanoMDM Quickstart Guide](https://github.com/micromdm/nanomdm/blob/main/docs/quickstart.md#send-a-command): continue at "Send a command" to send MDM commands with its `cmdr.py` tool. Where it uses `http://127.0.0.1:9000/v1/` and the `nanomdm` username, use `http://[::1]:9004/api/v1/nanomdm/` and `nanohub`.
* [NanoCMD Quick Start Guide](https://github.com/micromdm/nanocmd/blob/main/docs/quickstart.md#first-workflow-inventory): start at "First workflow: inventory" to run the inventory and profile workflows. Where it uses `http://[::1]:9003/v1/` and the `nanocmd` username, use `http://[::1]:9004/api/v1/nanocmd/` and `nanohub`.
* [KMFDDM Quickstart Guide](https://github.com/jessepeterson/kmfddm/blob/main/docs/quickstart.md#setup-environment): start at "Setup environment" to configure your first declarations. Use the `BASE_URL`, `API_BASE_URL`, `API_USER`, `API_KEY`, and `CURL_OPTS` values from [Tools and scripts](operations-guide.md#tools-and-scripts) instead of the ones it gives (still set its `ID` variable).
* The [Operations Guide](operations-guide.md) for the rest of NanoHUB's configuration.
