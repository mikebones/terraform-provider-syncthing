# terraform-provider-syncthing

A minimal Terraform provider for [Syncthing](https://syncthing.net/),
covering folder shares and remote device pairings via Syncthing's REST
config API.

**Local-only** - not published to any Terraform registry. Installed via a
filesystem mirror (see below), not `terraform init`'s normal registry
download.

## Why this exists

Originally scoped as a CronJob-based reconciler (declare desired state,
have a script idempotently PUT it via the REST API on a schedule), matching
an existing pattern in the consuming infra repo. Switched to a real
provider instead once it became clear Syncthing's REST API is a genuinely
good fit for one: real per-item CRUD endpoints already exist
(`GET/PUT/DELETE /rest/config/folders/{id}` and `/rest/config/devices/{id}`,
not just a monolithic whole-config PUT), and auth is a single static
`X-API-Key` header - no session/OAuth complexity, no risk of the kind of
redacted-field-clobber footguns a full-object-PUT-only API can have (see
`terraform-provider-autobrr` for what that actually looks like in
practice).

No usable existing provider was found - the only public
`terraform-provider-syncthing` on GitHub
(`randomcoww/terraform-provider-syncthing`) does something unrelated (derives
a Syncthing device ID from a TLS certificate, not config management).

## Resources

### `syncthing_folder`

A folder share. `id` must match Syncthing's own folder id and is
immutable (`RequiresReplace`).

| Attribute | Type | Notes |
|---|---|---|
| `id` | string, required | e.g. `"tv"` |
| `label` | string, required | Display label in the UI |
| `path` | string, required | Filesystem path inside the Syncthing container/host |
| `type` | string, required | `sendreceive`, `sendonly`, or `receiveonly` |
| `devices` | list(string), required | Device IDs shared with (besides this instance itself) |
| `fs_watcher_enabled` | bool, optional | Default `true` |
| `rescan_interval_s` | int64, optional | Default `3600` |
| `ignore_delete` | bool, optional | Default `false`. When `true`, deletions on other devices are not propagated - the local copy is kept. Meaningful on `receiveonly`/`sendreceive` folders; a no-op on `sendonly` (never receives anything to ignore). |

### `syncthing_device`

A remote device this instance can share folders with. `id` is the
Syncthing device ID and is immutable.

| Attribute | Type | Notes |
|---|---|---|
| `id` | string, required | Syncthing device ID |
| `name` | string, required | Display name |
| `addresses` | list(string), optional | Default `["dynamic"]` |
| `introducer` | bool, optional | Default `false` |
| `compression` | string, optional | `always`/`metadata`/`never`, default `metadata` |
| `paused` | bool, optional | Default `false` |

## Provider configuration

```hcl
provider "syncthing" {
  endpoint = "https://syncthing.example.com"
  api_key  = var.syncthing_api_key  # Syncthing UI: Settings -> General -> API Key
}
```

## Installing locally (filesystem mirror)

```bash
go build -o terraform-provider-syncthing_v0.1.0 .
mkdir -p ~/.terraform.d/plugins/local/costascomputers/syncthing/0.1.0/<os_arch>/
mv terraform-provider-syncthing_v0.1.0[.exe] ~/.terraform.d/plugins/local/costascomputers/syncthing/0.1.0/<os_arch>/
```

Then reference it as:

```hcl
terraform {
  required_providers {
    syncthing = {
      source  = "local/costascomputers/syncthing"
      version = "0.1.0"
    }
  }
}
```

**Windows gotcha**: Terraform's "implied local mirror directory"
auto-detection does *not* work for hostname-qualified sources like
`local/...` - it tries real DNS resolution against the literal string
`local` and fails. You need an explicit `provider_installation` block in
Terraform's CLI config file, and on Windows that file is
`%APPDATA%\terraform.rc` - `~/.terraformrc` is silently ignored even from
Git Bash, since Terraform is a native Windows binary.

```hcl
provider_installation {
  filesystem_mirror {
    path    = "C:/Users/<you>/.terraform.d/plugins"
    include = ["local/costascomputers/*"]
  }
  direct {
    exclude = ["local/costascomputers/*"]
  }
}
```

If you rebuild the binary, delete `.terraform.lock.hcl` in the consuming
directory and re-run `terraform init` - the lock file's locally-calculated
checksum won't match a changed binary otherwise.

## Development

```bash
go build ./...
go vet ./...
gofmt -l .
```

No test suite yet - verified so far by real `terraform import`/`plan`/`apply`
cycles against a live Syncthing instance (see the consuming repo's
`terraform/live/syncthing/` for a real usage example, including
`import.sh` for adopting pre-existing folders/devices into state).
