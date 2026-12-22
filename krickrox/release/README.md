# KrickRox AMD64 corresponding source

This snapshot is already patched. For an unpatched wrapper checkout use
[the modular patch runner](../README.md); do not apply the patches again here.
The [playback manifest](playback-source.json) records merged main, upstream,
the three ordered patch digests, and the applied tree before release packaging.
The source commit in the image's OCI revision label identifies this complete
snapshot, including build instructions and the Source Code links.

Build with Docker Engine and Buildx on an AMD64 host:

```sh
sh krickrox/release/build-amd64.sh krickrox:local FULL_SOURCE_COMMIT_SHA
```

For a Git checkout the second argument defaults to HEAD; in a downloaded
archive pass the full corresponding source commit from the image. This script
builds a local image only. The inherited Dockerfile uses package mirrors and
moving base-image tags. Source correspondence is not a guarantee of
byte-for-byte rebuilds at different times.

This image is the standalone server, not the omnibus image. Run it with
external PostgreSQL with pgvector and the project's other configured services.
Use the isolated-stack guidance in the [project documentation](../../README.md)
and [advanced Compose example](../../docker-compose.advanced.yml). Back up and
verify an upgrade on disposable data. Pin a digest when rolling back.

The server software is AGPL-3.0-or-later; see [LICENSE](../../LICENSE),
[third-party notices](../../THIRD_PARTY_NOTICES.md), the [upstream trademark
policy](../../TRADEMARK.md), and [KrickRox artwork provenance](../../branding/NOTICE.md).
This is an independent distribution, not an official Silo Server build.
Source for the Linux FFmpeg build, including its overlay, build scripts and
pinned inputs, is at [Silo FFmpeg v8.1.3-silo7](https://github.com/Silo-Server/silo-ffmpeg/tree/v8.1.3-silo7).
System packages retain their installed notices; the Dockerfile lists their
source repositories. The embedded WebAssembly decoder build inputs are
documented in the third-party notices.

The server offers source on the sign-in screen and in the profile menu.
Operators should also give native-only users the same source offer: share
the server's `/krickrox-source.html` URL with their connection instructions.
This does not require any change to official clients or their APIs.
