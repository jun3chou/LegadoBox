# Third-Party Notices

LegadoBox is licensed under the GNU Affero General Public License v3.0 (see [LICENSE](LICENSE)). This repository includes or depends on the following third-party components.

## Bundled Files

| Path | Component | License | Author / Attribution |
| --- | --- | --- | --- |
| `kindle-server/build-patches/defs_linux_arm.go` | Derived from the Go standard library `runtime/internal/syscall/defs_linux_arm.go` (for legacy Kindle Linux kernel compatibility) | BSD-3-Clause | The Go Authors (license header retained in file) |
| `kindle-server/assets/calendar-serif.ttf` | Libre Bodoni Regular | SIL Open Font License 1.1 | The Libre Bodoni Project Authors / Impallari Type (Pablo Impallari, Rodrigo Fuenzalida), <https://github.com/googlefonts/Libre-Bodoni/> |
| `kindle-server/assets/receipt-typewriter.ttf`, `kindle-server/web/receipt-typewriter.woff2` | Special Elite Regular | Apache License 2.0 | Astigmatic (AOETI), <http://www.apache.org/licenses/LICENSE-2.0> |
| `kindle-server/certs/roots.pem.gz` | Mozilla / NSS CA root certificate bundle | MPL-2.0 | Mozilla Foundation |

## Go Dependencies (`kindle-server/go.mod`)

| Module | Version | License |
| --- | --- | --- |
| `golang.org/x/image` | `v0.23.0` | BSD-3-Clause |
| `golang.org/x/text` | `v0.21.0` | BSD-3-Clause |

## Android Dependencies (`android-app/app/build.gradle.kts`)

### Runtime

| Artifact | Version | License |
| --- | --- | --- |
| `com.google.zxing:core` | `3.5.3` | Apache License 2.0 |
| `com.squareup.okhttp3:okhttp` | `4.12.0` | Apache License 2.0 |
| `com.github.mwiede:jsch` | `0.2.21` | BSD-3-Clause |

### Testing

| Artifact | Version | License |
| --- | --- | --- |
| `junit:junit` | `4.13.2` | Eclipse Public License 1.0 |
| `org.json:json` | `20240303` | The JSON License |
| `org.robolectric:robolectric` | `4.14.1` | MIT License |

## Web Test Dependencies (`tests/web/package.json`)

| Package | Version | License |
| --- | --- | --- |
| `playwright` | `1.61.1` | Apache License 2.0 |

## External Related Project & Assets

- **Kindle-Legado (`kindle-legado`)**: AGPL-3.0. LegadoBox interacts with `kindle-legado` through external files, directories, and interfaces without embedding its source code.
- **`kindle-server/web/legado-logo.png`**: Represents the `kindle-legado` icon for identification inside the companion UI; rights remain with its respective project/author.
- **`android-app/app/src/main/assets/reader/mountains.webp`**, **`kindle-server/kindle-pkg/legado-box/assets/document-cover-v2.png`**: Bundled visual assets for the reader background and Kindle document launcher cover. Maintainers should verify redistribution terms before publishing custom forks.
