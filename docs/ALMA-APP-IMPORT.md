# Tori application source migration

Tori is a separate project derived from Alma by yetone, with the existing app
architecture as its baseline, rather than a separate bots library.
The reviewed source baseline is [Alma 4d1aee9d](https://github.com/yetone/alma/tree/4d1aee9d12f1e716472a132b5aed1176fd628243).
The original MIT license remains byte-for-byte unchanged; adjacent third-party
license and notice files remain applicable to their respective material.

## Architecture retained

- `desktop-native/`: Go / MyGo native client source.
- `server-go/` and `electron/`: existing Go and Node backend, including the
  room/bot orchestration and provider adapter architecture.
- `shared/`: existing API contracts, locales and data definitions.
- `ios-native/`, `android-native/`: existing native mobile clients.
- `website/`, `relay-server/`, `share-server/`: source structures for future
  independently configured infrastructure. These are not deployment targets
  of this import.

The first PR's small Go demo and Linux resource sampler are retained as
separate experimental verification tools. They do not replace the application.

## Boundary of this source migration

We pin Git objects, verify the source material before changes, and record
excluded paths and modifications. The migration does **not** include music,
music code intended to reproduce music, voice clips, original branding,
unreviewed prebuilt binaries, captured fixtures, automatic deployment or
production signing configuration, or the original application's credentials
and service identities. Assets that are newly generated or separately reviewed
must be labeled in the provenance notes.

The first source import is not a full runtime certification. Desktop/mobile
packaging, real model calls, original networking features, and performance
claims depend on separate end-to-end validation. The Tori preview launch
aliases remain disabled until the runtime's isolation and required assets
have been verified. Do not run the old upstream releases, deployment scripts,
or existing app data directories.

## Build priorities

1. Current pinned Go backend's actual bot integration: target focused tests
   using synthetic local workloads and no provider calls.
2. Restore safe required build resources and remove unavailable media
   dependencies without downloading protected audio or music.
3. Verify the Node/Go desktop build path and real local behavior with independent
   Tori app/data identity. Then verify native Android/iOS builds separately.
4. Measure CPU/RSS and worker lifecycle on baseline and Tori with the same
   workload. Logical slots alone do not establish a hard CPU or memory cap.

The source baseline is supplemented by three specifically reviewed [non-audio build data files](non-audio-supplement.json) and 73 [generic Lucide vector source files](lucide-supplement.json), with their respective license notices. These are explicit exceptions to the initial held-path selection, not an unrestricted asset import.

The theme data has [additional provenance and notices](theme-licenses/NOTICE.md). Four original Tori palettes replace the former ordinary shared data; three original native-only Studio/Grid palettes from merged PR #41 remain available with modern square defaults, not the inherited legacy chrome. The same local generator verifies the Go and mobile catalogs and native source. Seven former native-only POI/retro records and their copied control SVG/CSS payloads are excluded from the current native embedded catalog and special chrome selectors; old saved IDs fall back without being rewritten. Some inactive legacy helpers remain in source. The named native syntax/terminal fallback paths now use original Tori palette roles, and the shared TypeScript GenUI now excludes held retro CSS, uses original Tori stock colors/derived ramps in its generated Go/native counterparts, and scopes modern host color overrides. TypeScript/Go OAuth-result visual pages use original role values without loading former relay logo/font resources. Remaining application-wide colors/assets and dependency resource inventories are still held for separate review. This is not clearance to package or distribute the app. The historical converter input and individual theme grants were not fully verified; historical notices remain.

The optional [held import metadata report](ALMA-HELD-IMPORT-REPORT.md) flags reintroduced known held Git blobs or paths for review without reading their payloads or changing CI. It is not a rights clearance or a merge gate.

## Verified compilation of the source preview

The actual Go backend compiled on Linux/amd64 with Go 1.26.0. The actual MyGo desktop frontend compiled on Linux/amd64, CGO disabled, with Go 1.27.3. The scoped backend room regressions passed, as did the original preview profile helper tests. Neither executable was launched; Node bundling, GUI rendering, packaged releases, Mac/Windows/mobile builds and actual performance measurement remain unverified.
