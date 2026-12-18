# KrickRox branding and compliance audit

2026-12-18. Branding only, based on upstream `ed881c6597163a7ba83ae6ba71d013cb6660305c`.
The fork parent is [Silo-Server/silo-server](https://github.com/Silo-Server/silo-server).

| Surface and paths | Disposition | Compatibility / review check |
| --- | --- | --- |
| `branding/`, README, `assets/icon.png` | Approved stream-in-the-R masters, resized wordmark and icon; upstream references labeled | Compare masters and inspect crop; no release or feature claims |
| `web/public/silo-wordmark-sidebar.png`, `silo-icon-128.webp`, `silo-icon-1024.png`, `internal/mail/assets/silo-wordmark.png` | Replace the upstream fallback art in place for the sidebar, login, admin, and email | Existing asset URLs, custom uploads, fallbacks, MIME types and mail Content-ID are unchanged |
| `web/public/favicon.ico`, touch and PWA icons | Render the compact logo on a light backing; ICO at 16/32/48 px; maskable art kept in the center safe area | Root icon paths, installation identity, start URL and scope unchanged |
| `web/index.html`, manifest, web branding provider, document title, setup wizard, `internal/branding/render.go` | KrickRox on browser-only product surfaces; exact default “Silo” displays as KrickRox on web, including installations whose configured string is exactly “Silo” | Other operator-specified names and custom asset URLs still win; no mutation of stored values, machine-readable branding fields or official native clients |
| README and docs | Distinguish upstream instructions, community, sponsors and release material from downstream | Existing official docs, donations, security contacts and supported-client links still refer to upstream; no downstream releases or support claims |
| `web/public/NOTICE`, `THIRD_PARTY_NOTICES.md`, `LICENSE`, `TRADEMARK.md`, third-party media and profile illustrations | Preserve attribution, terms and ordinary artwork; do not treat the farm-silo avatar, TMDB logo, film art or sponsor banner as our mark | Review reserved assets and older Git objects before distribution. Git history is not rewritten |
| API docs, localization, CLI, discovery, OCI/package names and native clients | Keep protocol strings, locale keys, legitimate upstream references and integration IDs unchanged. Defer exhaustive translation of product-name prose, CLI text, third-party asset review and native-facing names | Never mechanically replace Silo in a wire field, auth flow, locale key, schema or path; audit remaining human-facing names before distribution |

Sampled from the supplied icon: charcoal `#203138`, cyan `#04C0DC`,
stone `#585F62`. The light backing `#FAFBFC` and dark preview surround
`#24313A` are companion colors, not new interaction tokens. Charcoal on the
light backing carries text contrast; cyan is artwork, not body copy. The creek
and stone compress at 16 px; keep the supplied design for now, and seek
separate approval for any simplified derivative. See [artwork provenance](../branding/NOTICE.md).

## License, trademark and source-offer gates

- Upstream identifies the software as AGPL-3.0-or-later with additional
  permissions (see the notices following the license text). Retain exact text,
  attribution and existing third-party notices. Modified sources are marked
  and dated in the audit/commit history, with local notices for code surfaces.
- The [canonical upstream trademark policy](https://github.com/Silo-Server/siloserver.org/blob/main/TRADEMARK.md)
  and the pinned tree's `TRADEMARK.md` reserve the Silo identity independently
  of the software license. This review uses truthful attribution and replaces
  the identified active default marks; do not treat it as release clearance.
  Legacy art in upstream history remains; no historical objects were rewritten.
  Ask upstream for clarification only after owner approval if ambiguity remains.
- **No binary release or public deployment while these gates are open.**
  Before any release, map the shipped artifact digest to its exact source
  revision and make corresponding source, build/install scripts and required
  notices available at no charge. Under AGPL §13 provide a prominent network
  source offer to remote users, including an accessible path for native-only
  users. The README is not that offer. No exact-revision source-offer UI is
  asserted by this PR. Verify reachability and correspondence on the actual
  artifact; review the separate private modified instance against the same
  remote-user requirement before wider distribution.
- Before release: verify rights terms for the new art, review residual product
  wording/asset use, and test sign-in, existing sessions, upgrade and playback
  with the official native clients. Unchanged API/schema is not runtime proof.

## Repository review and rollback

Proposed slug: `jackster1209/krickrox`. Description: “Independent self-hosted
media server distribution based on Silo Server, focused on playback fidelity
and administrator control.” Topics: `media-server`, `self-hosted`,
`streaming`, `golang`, `docker`. Proposed social preview: the approved
primary mark on its light backing. These are proposals only. Check external
clone URLs, action consumers, package names and integrations before applying;
GitHub Pages and action references do not share all repository redirects.
No Pages site was reported by the public repository API. Keep the fork link
and update local remotes in a separate approved step if renamed.

Before merge, leave main untouched or close the PR. If an approved merge
later needs reversal, revert only the branding commits in a new PR; do not
reset or force-push. A later metadata rename reversal is a separate GitHub
settings action. Never touch the private playback branch or production as
part of this PR.
