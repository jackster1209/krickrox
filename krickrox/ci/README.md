# Automatic images when upstream latest changes

This fork's [KrickRox follow upstream latest](../../.github/workflows/krickrox-upstream-latest.yml)
checks the public `ghcr.io/silo-server/silo-server:latest` manifest twice an
hour (at minute 17 and 47 UTC). There is no webhook from upstream, so polling
latency is normally up to roughly 30 minutes plus GitHub's queue and build time.
It detects an OCI manifest digest change, not a repository push or release tag.
Unchanged digests do not trigger a rebuild.

1. Read the Linux AMD64 image config from that exact digest. Require the
   upstream source label and full commit ID, and verify the commit is on upstream
   main and does not roll back the last published upstream revision.
2. Merge the pinned upstream commit into the reviewed fork in a disposable
   checkout. The default branch is never updated by the job. The candidate
   retains the fork's workflow definitions. Fail on conflicts or changes to
   downstream patch tooling during the merge. Apply the entire declared series
   through the existing full-profile runner. Patch updates belong on fork main
   and must update both the series/hash checks and the runner where applicable.
3. Add the reviewed source-offer overlay and generate provenance from the
   candidate, including upstream digest and revision, fork revision and patch
   hashes. Build the standalone **Linux AMD64** image. Start it against fresh,
   disposable PostgreSQL with pgvector. Verify startup, the policy migration,
   source offer, shipped notices and FFmpeg. This does not test actual client hardware.
4. On the scheduled **default branch** (or a manual main run with Publish checked),
   publish the exact corresponding source to a new `source/auto-…` ref and
   verify an anonymous GitHub archive download. Push a build-specific
   `auto-…` image tag, verify its OCI revision/digest, then promote those exact
   bytes to public `ghcr.io/jackster1209/krickrox:latest`. Verify the two digests
   match. Concurrent runs are serialized; reject changed upstream, main, or
   downstream pointers immediately before promotion.

## Dry-run, conflicts and rollback

- Run **KrickRox follow upstream latest** manually with **Publish** unchecked.
  Check **Rebuild** to exercise the build even if that upstream digest is already
  covered. Manual runs on non-default branches and the feature-branch smoke
  trigger can never publish.
- A failure before promotion leaves the previous working image in place.
  Inspect the failed step in Actions. Resolve branding conflicts and refresh
  patches or the source overlay on a normal review branch. Do not silently skip
  a patch, use the inherited stock Docker workflow, or point build checks at a
  live database. GitHub can disable scheduled workflows on inactive public
  repositories; re-enable just this workflow if needed.
- For rollback in Dockge, pin the last known-good image digest or build-specific
  tag, and use a matching verified database backup if a migration was applied.
  Pause this workflow first if manually rolling back the shared `latest` tag.
  This workflow never deploys to Dockge or a live server.
- The corresponding-source config link is also served on each build's web
  sign-in and profile menu. Provide native-only users with your server's
  `/krickrox-source.html` link. Keep the published source refs for shipped images.
