# Changelog

All notable changes to the Geocodio CLI are documented in this file.

## Unreleased

### Changed

- **Exit code `3` when the account has no balance left** (free tier used up, credits used up, or usage limit reached). The error shows the API's message, a link where you can act on it, and the reset time when there is one. Every other failure still exits `1`.
- Rate limit errors now show a short message instead of an HTML page, and validation errors show their message instead of raw JSON.

### Added

- **API warnings.** Warnings, such as a low balance, are printed once per run to stderr in every output mode, and `--json` output now includes them in `_warnings`.

## v3.4.0 - 2026-12-01

### Changed

- Updated default API version to v2.2. Requests now go to `https://api.geocod.io/v2.2/...`.
- **`--mode` now defaults to `straightline` instead of `driving`** on `distance`, `distance-matrix`, and `distance-jobs create`. This matches the HTTP API's own default and halves the cost of a run that didn't set `--mode`: straightline is 1 credit per calculation, driving is 2. Pass `--mode driving` explicitly if you need road distance or travel time. Note that `--max-duration` and `--min-duration` only apply in `driving` mode, so those filters now need `--mode driving` alongside them.

### Added

- **Concurrency explanation for queued lists.** `lists status` and `lists upload --watch` now explain, to stderr, why a list can stay in `ENQUEUED` longer than expected: Geocodio limits how many spreadsheet jobs one account can process at once, the limit depends on your plan, and dashboard uploads count toward it too -- the job starts automatically once a slot frees up. There is no rejection or error to catch here -- `POST /lists` always succeeds -- so this is purely explanatory, and it points to [the concurrency guide](https://www.geocod.io/guides/why-spreadsheet-uploads-get-queued) for your plan's actual limit rather than hardcoding numbers that would drift out of date. The bundled agent skill (`skills/geocodio/SKILL.md`) documents the same behavior so an agent doesn't mistake a slow `ENQUEUED` for a stuck or failed job.
- **Cost notice before large distance runs.** `distance-matrix` and `distance-jobs create` print the calculation count, the routing mode, and the estimated credits to stderr when a request would exceed 10,000 calculations, along with a pointer to [setting a usage limit](https://www.geocod.io/guides/set-a-usage-limit).
- **Billing counters in `--json` and `--agent` output.** Responses now carry the `X-BILLABLE-LOOKUPS-COUNT` and `X-BILLABLE-DISTANCE-CALCULATIONS` headers as a `billing` object (`--json`) or a `_Billed: ..._` line (`--agent`), so callers can reconcile actual spend against their estimate.
- **Cost guidance in the bundled agent skill.** `skills/geocodio/SKILL.md` now documents lookups and credits, distance cost by mode, the free tier, `--batch` vs `lists upload`, cheaper paths (`--skip-geocoding`, `stable_address_key`), and country handling, and links to <https://www.geocod.io/AGENTS.md>.

- **Radius limiting for distance calculations.** `distance` and `distance-matrix` now accept `--max-distance` (aliased `--radius`), `--min-distance`, `--max-duration`, `--min-duration`, `--max-results`, `--order-by`, and `--sort-order`, mapping to the corresponding parameters on the `/distance` and `/distance-matrix` endpoints. Duration filters apply in `driving` mode only.
- `--distance-radius` as a friendlier alias for `geocode`/`reverse`'s existing `--distance-max-distance`.
- **Australia and New Zealand in the docs and help text.** The README, the `--country` help text, and the bundled agent skill now include Australia and New Zealand examples, and list the Australian data appends (`au-census`, `au-demographics`, `au-housing`, `au-income`, `au-federal-electorate`, `au-state-electorate`).
### Fixed

- `--country` on `distance` and `distance-matrix` was skipped whenever the country text appeared anywhere in an address, so `--country AU` did nothing for "1 Beaumont St, Hamilton NSW" and the API fell back to the US. The country is now only skipped when the address already ends with it as a whole word, which is where the API reads it from.
- The `--batch` size error now reports how many records the file has, explains that data appends count toward the 10,000-lookup cap, and points at `lists upload` for larger files.
- Documented the inline distance filters on `geocode` and `reverse` (`--distance-max-distance`, `--distance-min-distance`, `--distance-max-duration`, `--distance-min-duration`, `--distance-max-results`, `--distance-order-by`, `--distance-sort-order`). They were already implemented but missing from the README and the agent skill.

## v3.2.0 - 26-08-25

### Added

- Friendly labels for UK data appends in the default (human) output. `uk-westminster`, `uk-devolved`, and `uk-local` now render as "Westminster Constituency", "Devolved Legislature", and "Local Authority" with the district name, instead of the raw field key.

## v3.1.0 - 2026-07-17

### Added

- **United Kingdom support.** Pass `--country "United Kingdom"` as a country hint, and request UK data appends via `--fields`: `uk-westminster`, `uk-westminster-next`, `uk-devolved`, `uk-devolved-next`, `uk-local`, `uk-local-next` (the `-next` variants return upcoming boundary changes).
- `match_type`, `address_lines`, and `formatted_street` are now surfaced in geocode results.

### Changed

- Removed client-side country validation — country hints are passed through to the API as-is.

## v3.0.0 - 2026-06-05

### Breaking changes

- Migrated the default Geocodio API version from `v1.9` to **v2**. Requests now go to `https://api.geocod.io/v2/...`.
- Removed the top-level `input` object from `/geocode` and `/reverse` responses. The parsed address now lives in each result under `address_components`.
- Renamed keys inside `address_components` (and `address_components_secondary`):
  - `zip` → `postal_code`
  - `state` → `state_province`
  - `secondaryunit` → `unit_type`
  - `secondarynumber` → `unit_number`
