# Dockerfile to Distrobuilder Converter

This tool converts a Dockerfile into a [Distrobuilder](https://github.com/lxc/distrobuilder) definition for building Incus images.

## Supported instructions

| Dockerfile instruction | Generated configuration |
| --- | --- |
| `FROM` | Selects the source image with `source.downloader: docker-http` and `source.url`. The image name, tag, and optional `--platform` also populate the `image` section. |
| `RUN` | Generates a `post-unpack` action. Consecutive commands are chained with `&&`. |
| `COPY` | Reads files relative to the Dockerfile and generates `files` entries with `generator: dump`. Directories are copied recursively. |
| `ENTRYPOINT` | Generates `/usr/local/bin/docker-entrypoint` with mode `0755`. |
| `CMD` | Supplies the default arguments to the generated entrypoint script. |
| `EXPOSE` | Adds a YAML comment documenting the port. Configure the corresponding Incus device on the instance separately. |

Unsupported instructions are emitted as YAML comments. Multi-stage Dockerfiles and `FROM scratch` are not supported. The architecture defaults to `amd64`; for example, `FROM --platform=linux/arm64 ubuntu:22.04` selects `arm64`.

The package manager is inferred for common distributions and defaults to `apt`. Check the generated `packages.manager` value for images not based on Debian or Ubuntu.

## Installation

Install Go 1.21 or later, Distrobuilder, and Incus, then build the converter:

```bash
go build -o AI-Test .
```

## Convert a Dockerfile

```bash
./AI-Test nginx.dkf > distrobuilder.yaml
```

`COPY` sources are resolved relative to the Dockerfile, not relative to the directory from which the converter is launched.

For example:

```dockerfile
FROM ubuntu:22.04
RUN apt-get update && apt-get install -y nginx
ENTRYPOINT ["/docker-entrypoint.sh"]
CMD ["nginx", "-g", "daemon off;"]
```

The generated definition contains the selected source image and an executable entrypoint script:

```yaml
image:
  distribution: "ubuntu"
  release: "22.04"
  architecture: "amd64"
source:
  downloader: "docker-http"
  url: "ubuntu:22.04"
packages:
  manager: "apt"
targets:
  incus: {}
files:
  - generator: dump
    path: "/usr/local/bin/docker-entrypoint"
    mode: "0755"
    content: |
      #!/bin/sh
      exec /docker-entrypoint.sh nginx -g 'daemon off;'
actions:
  - trigger: post-unpack
    action: |
      #!/bin/sh
      set -e
      apt-get update && apt-get install -y nginx
```

## Build an Incus image with Distrobuilder

Run Distrobuilder with an account that has the privileges required to build images:

```bash
sudo distrobuilder build-incus distrobuilder.yaml
```

By default, this creates a split image consisting of `incus.tar.xz` and `rootfs.squashfs`. To build and import the image into the local Incus server with the alias `my-nginx`:

```bash
sudo distrobuilder build-incus distrobuilder.yaml --import-into-incus=my-nginx
incus launch my-nginx my-nginx-container
```

The `docker-http` downloader needs network access to the image registry. Registry authentication, when required, must be configured for Distrobuilder.

## Entrypoint and container startup

Incus system containers do not use Docker's OCI startup semantics. The converter writes the combined `ENTRYPOINT` and `CMD` to `/usr/local/bin/docker-entrypoint`, but does not automatically execute it when the instance starts.

The script can be run manually:

```bash
incus exec my-nginx-container -- /usr/local/bin/docker-entrypoint
```

For automatic startup, install and enable an init service in the image or configure the instance's startup mechanism separately.

## Development

```bash
go test ./...
go vet ./...
go build ./...
```

## Contributing

Contributions are welcome. Please open an issue or submit a pull request.

## License

This project is licensed under the MIT License.
