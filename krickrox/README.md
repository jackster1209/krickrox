# Playback for KrickRox

**An ordinary checkout and the upstream build targets produce branded stock Silo.**
Run `./krickrox/playback build --output ../krickrox-build` to build the server
and embedded web app with playback policies and Upcoming requests. Use a clean full clone, Python 3.10+,
Git, make and the Go, libvips, WebP, Node and pinned pnpm dependencies in the
upstream build instructions. The output directory must be new. The command
produces a local binary, source archive and manifest. It has no publication step.

## Source and testing

The runner reads committed inputs. It verifies the upstream ancestor, exact
series and SHA-256 checksums, applies each patch with `git apply --check --index`
then `git apply --index` in a fresh detached worktree. For profiles with core,
it adds the precompiled playback policy messages to the generated English and
pseudo-locale catalogs and extends `MessageKey`. It checks all languages for
collisions and stops if a key overlaps or the catalog and types disagree.
Stock keeps Silo's catalogs untouched. The runner checks the capabilities
and commits the result locally before archiving or building. On failure it
discards that worktree. An intentional partial profile is for development only.
The build accepts only full. Hashes detect drift. Review changes to the runner, manifest and patches together.

```sh
for p in stock core hevc bandwidth playback upcoming full
do
  ./krickrox/playback verify --profile "$p" || exit 1
  ./krickrox/playback test --profile "$p" || exit 1
done
./krickrox/playback archive --output ../review-source
```

Set SILO_TEST_DATABASE_URL to an isolated disposable PostgreSQL with pgvector
migrated by the corresponding source. Database tests may skip without it.
Use separate databases for stock and patched sources. Never point these
commands at a live server. The test command runs focused Go tests. For full
review, extract the archive in an empty directory and use the project validation
instructions, including race tests, API and fixture checks, the administrator
Vitest suite, lint and production web build. Use a Git worktree for targets
that inspect history.

The manifest records the public base, upstream, ordered patch digests, profile,
local commit and tree. Build output also records tool versions, flags and hashes.
To reproduce the source, check out the public base, run the archive command
with the same upstream and profile, and compare tree IDs and patch hashes.
Keep the manifest and matching archive with a binary. Toolchain, system library
and environment changes can affect binary bytes.

| Patch | Changes and review targets | Retirement condition |
| --- | --- | --- |
| 010 policy core | Attempt and audit schema, planstore, handler snapshots, acting-admin API, generated contract and web controls | Retire both features first and review a separate data migration |
| 020 HEVC copy | Playback planner, copy decoder, level bound, handler diagnostics and tests | Stock passes the same TV cases with equivalent controls |
| 030 bandwidth | Connection handling, settings projection, probe recommendations and replan intent | Stock meets remote playback and recovery requirements |
| 040 Upcoming requests | Admin queue, release evidence, API contract and web labels | Upstream offers an equivalent split and compatible pagination |
| 050 Playback Policy Engine | Off-by-default policy objects, admin console and attempt enforcement | Retain migration and snapshots after deployment |

The `playback` profile selects 010 through 030. The `upcoming` and `full` profiles add 040, whose
generated API contract is based on the complete playback profile. No other
profile installs its messages, migration, worker or capability. To regenerate
its labels, follow the catalog steps below in a second clean checkout. Pass
`--upcoming` after the checkout path to catalog.py and before `--extract` to
locales.py. Keep the fragments under `krickrox/catalog/upcoming/` in 040.

Before rollout retain a verified backup and the previous image. To remove 040
before deployment, remove its series and checksum entries, profile selection,
marker, focused tests and locale option together. After deployment prefer a
forward revert of the UI, capability, SQL reads and worker together. Keep
Goose version 20261230181005 and the table classification in that build.
Rehearse on a restored copy before changing binaries. Never down-migrate a
live server to switch views. The projection is disposable and rebuilds from
active requests after restore, with rows visible under In Progress meanwhile.


Both options depend only on core. Use `git apply --stat krickrox/patches/020-hevc-copy.patch`
for the exact file list of a patch. The last integration target is upstream
`c010f9d0b48cd1f3ddeed5a87b2025028640d1c1`. Check the corresponding review
report for results and outstanding hardware tests.

## Administration

In Admin, use Devices for defaults, a user detail page for an account or a
device detail page for that account's registered receiver. Live activity shows
the saved decision. The acting administrator API is in [admin-api](../docs/admin-api.md).
Each edit appends a revision. Reload after a stale write. Each field uses device,
then account, then global, then stock. Automatic and Reported explicitly cancel
a broader setting. A device rule needs a matching active login on that account.
Profiles on one login share the account policy. Verify enrollment after identity
changes. Reset device rules before transferring a device.

A new start pins its decision. Replays, seeks and recovery keep that attempt.
A legacy empty snapshot uses stock behavior. End the attempt and start again
to pick up an edit. Removing a module hides its controls and rejects edits to
its fields. Other edits preserve stored dormant values, which can take effect
again when the module returns. Zero measurements can mean evidence was absent.

* **HEVC** changes original-video eligibility only. For a 40,300 kbps source
  blocked by a 40,000 kbps decoder, test an 80,000 kbps decoder limit on that
  receiver first. “No explicit limit” removes only the reported decoder bitrate
  bound. For a higher level tag, the separate device exception adjusts only
  the bitrate in Silo’s exact hardware level check. Across picture families,
  Silo still requires evidence that the coded picture and decoded picture
  buffer fit. Profile, sample rate, frame rate, dimensions, bit depth and
  output HDR limits still apply.
  Offline validation and encode targets keep their original checks.
* **Automatic** retains stock estimate, connection and learned-limit behavior,
  including the Direct lone-sample rule. **Advisory** records observations and
  eligible learning without imposing automatic estimates. **Disabled** also
  suppresses new automatic restrictions and automatic probe recommendations.
  Clients can still run probes. Manual tests and grouped accounting are unchanged.
  An explicit quality, cellular, group, access or server limit still applies.
  Returning to Automatic may reactivate a stored limit. Clear it explicitly if
  necessary. A route over Direct and a Direct Play recipe are distinct.
  A genuine path change can reuse a recipe once. An unchanged estimate-only
  retry must leave the current stream intact.

## Playback Policy Engine (050)

Full builds add **Dashboard → Manage → Playback → Playback Policy Engine**
at `/admin/playback/policies`. Existing global, account and device editors
still work. A new installation or upgrade starts with the engine **off**.
Saving an object, enabling the object or linking it does not turn it on.
Every edit includes the generation that the administrator read. Reload after
a conflict. The editor saves the entire ordered list for one scope at a time.

1. Create a disabled object. Pick a template, set its value, save, then
   enable the object. Review every listed scope before changing a shared object.
2. Link it to Global, a type, a platform under a type, or a registered receiver.
   For a first trial use a single test receiver. Enable the engine in Overview.
   Start a **new** playback attempt and check Results from Live Activity.
3. To limit phones, link a 1080p maximum to Phone. For Android TV, link
   Prohibit VC-1 video copy to TV → Android. A receiver can clear an ordinary
   inherited dimension limit or prohibition. Enforced ancestors take precedence
   over descendants. At equal scope, enforcement wins, then the lowest position.
   Block inheritance removes ordinary ancestor links only. Manual quality,
   access, decoder, hardware and server limits still apply.

A missing setting inherits the old policy, including explicit resets. Decoder
mode and bitrate change together. HEVC exceptions need an enrolled receiver.
Only receiver links can change the HEVC level bitrate. Network rules allow
only Global and receiver links and account or receiver filters. Pre-start
settings and probe requests have no reliable form factor or platform.
A receiver match needs the current account, an active login and its device
inventory entry. Compatibility hints cannot grant access. The type and
platform lists accept only known spellings. Android alone has no implied type.
Conditions combine with AND. Values within a list combine with OR, exclusions
veto the match and a missing required fact never matches.

Results show the captured facts, generation, winners, rejected links,
legacy values and resulting method. Old attempts may have no trace. Coverage
counts explicit local settings. A same-value winner owns that field.
Unobserved or session-dependent winners may be conditional. The list shows
up to 50 rows at once, with inactive receivers marked separately.

Native online playback checks copies, alternative versions and bounded
encodes. Software autorotation and hardware scaling can see opposite
orientations. Where rotation is unknown, both must fit, so a portrait encode
may be smaller than the cap. Unknown size under a cap can lead to refusal.
The Jellyfin-compatible adapter has account and network-location facts only.
It omits restricted sources when it cannot guarantee a compliant recipe.
It has no native receiver exception or native attempt trace. File downloads,
offline encoding and audio-only playback retain their existing behavior.
No official player update is required.

### Mobile limits and policy deletion

In Policy Objects, create **Remote Mobile Devices**. Include **Phone** and
**Tablet** under Device type and **Remote** under Location. Choose **1080p**
and enter **5** in Maximum playback bitrate. Leave the other settings blank.
Save, enable the object and add an ordinary Global link. Test first with
an additional account filter. Activation remains a separate Overview action.

Search by name or identifier. Receiver selections include their owning
account. Offline devices stay searchable while registered. A missing directory
entry leaves a removable identifier in the rule. A lookup failure does not
remove the condition. Exclusions take priority over inclusions.

Maximum playback bitrate accepts 0.1 through 1,000 Mbps with up to three
decimal places. Blank inherits. Link precedence picks one policy value, then
the tightest positive viewer, server and policy limit applies. A 5 Mbps rule
allows a compatible 5,000 kbps file, including audio. Unknown totals require
a bounded encode or refusal. The planner reserves audio before sizing video.
Direct files are checked against their aggregate and switchable tracks.
Variable-rate peaks, transport overhead and buffering can exceed the displayed
rate. This setting controls media per stream and does not shape traffic.

**Delete policy** lists every affected scope. Confirming removes the saved
object and all its links in one audited edit. Cancel or reload after a conflict
to review the new impact before confirming again. Existing attempts keep
their captured decisions. Disabling the engine will not undo deletion.

Version 1.1 adds no migration. Before downgrading to 1.0, back up the
configuration and audit data, clear the bitrate field in **every** object
(including disabled and unlinked ones), then drain capped sessions. The old
validator rejects the new key even on disabled objects. Avoid mixed versions
during enforcement. Rehearse the older reader against a restored copy first.

### Storage and recovery

Goose `20270101070337` adds a singleton with a validated configuration
document, an edit log and an index for observed device facts. Edits lock that
row, check generation, validate the complete graph and record the actor and
time in the same transaction. The graph is limited to 256 objects, 512 scopes,
64 links per scope and 512 KiB. A trace retains at most 48 rejection reasons.
Enabled configuration read errors stop new starts. The off switch works
without decoding the saved document.

Retain a verified backup and previous binary before rollout. Turn the engine
off to restore the prior behavior on new starts. Existing attempts stay pinned.
Check the old settings, audit rows and a new start on a restored copy. Do not
down-migrate a live database. Rehearse any application downgrade separately.
A forward revert should retain shipped migrations and backup classifications.
Before shipping, removing 050 also requires removing its runner selection,
marker checks, catalog option, tests, series, checksum and smoke assertions.
For label generation use the catalog procedure below with `--engine` in its
own clean translation checkout. Keep the resulting fragments in 050.

## Upgrades and rollback

Core retains Goose version 20261214022924. The project's provider enables
out-of-order migrations. On stock through 20261216130210 it applies the missing
version once. An installation that recorded it keeps its table, revision IDs,
actor and timestamps, scope index, account foreign key and JSONB decisions.
All profiles containing core use the same legacy policy schema. On staging, inspect
`goose_db_version`, `playback_policy_revisions` and
`playback_v3_attempts.policy_decision` before and after startup. Verify
one applied row for the policy version, inspect index and constraint definitions,
and compare ordered audit rows. Stop on unexpected schema drift.

Retain the previous tested binary or image and a verified pre-upgrade backup.
For a policy incident reset the affected scopes and start fresh sessions.
For a code rollback restore a matched pair on staging first. Stock restore
validation can reject a backup containing an unknown version. The original
down migration destroys policy data. Never use it to turn a feature off.

## Maintenance and release checks

1. Fetch upstream read-only. Record the full SHA and merge it on a temporary
   branch from public main. Review branding as ordinary history. Run verify
   with `--upstream SHA` on the resulting clean commit. Inspect each reported
   path against the upstream change. Stop at the first conflict.
2. On a separate repair branch use `git am -3` only to investigate and
   resolve the behavior manually. Keep one reviewed commit per patch. Check
   attempt storage, watch-party preparation, Direct recovery and probe
   accounting. Regenerate OpenAPI and web types with the Makefile.
   Keep Silo's generated locales and translation pins out of the patches.
   Patch 010 carries the English policy labels and the web generator's compiled
   policy entries. The runner combines them offline before committing the tree.
   The generated files in the release archive need no further processing.

   To refresh policy text or check a generator change, use a clean public
   silo-translations checkout at the version in `.silo-translations` and run
   `npm ci --omit=dev --ignore-scripts` there. From the source with 010 applied,
   use the following commands with absolute paths to that checkout and a new
   output directory. The catalog helper changes the disposable checkout.

   ```sh
   python3 krickrox/catalog/catalog.py "$CATALOG"
   NODE_OPTIONS=--max-old-space-size=6144 make -C "$CATALOG" generate OUT="$OUT" \
     VERSION="$(sed -n 's/^version=//p' .silo-translations)"
   python3 krickrox/locales.py --extract "$OUT/web/web/src/locales"
   ```

   Include the refreshed fragments from `krickrox/catalog/generated/` in 010.
   Run `python3 -B -m unittest discover -s krickrox -p test_locales.py` and
   compare the freshly prepared `web/src/locales/` with `$OUT/web/web/src/locales/`
   using `diff -r`. Review any format or key conflict before proceeding.
3. Export each affected commit using `git format-patch -1 --full-index --binary
   --no-signature --stdout COMMIT` and review all headers and assets. From
   krickrox/patches run `sha256sum $(cat series) > SHA256SUMS` after review.
   Adding or retiring a patch also requires updating the runner allowlist,
   capability assertions, supported profiles, pinned upstream and tests.
   Keep a single source of changes in this directory. Retest both optional
   patches directly after core and all five configurations from scratch.
4. Future automation should fetch and check with read-only permissions, separate
   untrusted builds from any PR authoring, and require human review after every
   base change. No automatic merge or deployment. Review inherited publication
   triggers before tags or releases. A tag must never publish stock as a patched
   build. Keep the [branding and source availability gates](../docs/branding-audit.md),
   AGPL notices, third-party notices, native identity and trademark restrictions.
5. Test signed Apple, Android TV, Roku and web clients on staging before release.
   Check discovery, sign-in, enrollment, two accounts and concurrent devices,
   Direct path failover, remux seeks, audio and subtitle changes and restart.
   Use a compatible TV for the 40.3 Mbps case and incompatible HDR and profile
   controls. On Roku replay the same title and link in all modes. Inspect raw
   estimates, selected versions, repeated buffering, learned state, manual caps
   and a sustained remote session. A dashboard number alone cannot establish
   what the client sent. Clients can impose their own limits or retry behavior.
