# Third-Party Software Notices

Validex is built with a pure Go toolchain (no Node.js, npm, or Electron runtime).
Direct module versions are declared in [`go.mod`](go.mod) and verified via
[`go.sum`](go.sum); browser E2E test dependencies are isolated in
[`tests/e2e/go.mod`](tests/e2e/go.mod).

## Direct Dependencies

| Module | Pinned Version | Role in Validex | License |
| --- | --- | --- | --- |
| [`github.com/wailsapp/wails/v3`](https://github.com/wailsapp/wails) | `v3.1.0` | Native OS WebView desktop shell (desktop builds only; omitted in `serveronly` builds) | MIT |
| [`github.com/evanw/esbuild`](https://github.com/evanw/esbuild) | `v0.28.2` | Build-time TypeScript/CSS bundler (`internal/uibuild`; not linked into runtime binaries) | MIT |
| [`github.com/getkin/kin-openapi`](https://github.com/getkin/kin-openapi) | `v0.133.0` | OpenAPI 3 parsing and response contract validation | MIT |
| [`github.com/oasdiff/yaml`](https://github.com/oasdiff/yaml) / `yaml3` | pinned in `go.mod` | YAML document parsing for OpenAPI and performance plans | MIT / Apache-2.0 |
| [`golang.org/x/net`](https://pkg.go.dev/golang.org/x/net), [`golang.org/x/sys`](https://pkg.go.dev/golang.org/x/sys) | pinned in `go.mod` | Go supplementary networking and OS system call packages | BSD-3-Clause |

## Inspecting Linked Modules in a Build

To inspect the exact Go toolchain version and every module compiled into a
specific binary, run:

```bash
go version -m build/bin/validex
go version -m build/bin/validex-server
go version -m build/bin/validex-cli
```

On Windows, append `.exe` to the executable names.

## Upstream License Summaries

### MIT License (Wails v3, esbuild, kin-openapi)

```text
Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### BSD-3-Clause License (Go Standard Library & `golang.org/x/*`)

```text
Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

1. Redistributions of source code must retain the above copyright notice, this
   list of conditions and the following disclaimer.
2. Redistributions in binary form must reproduce the above copyright notice,
   this list of conditions and the following disclaimer in the documentation
   and/or other materials provided with the distribution.
3. Neither the name of the copyright holder nor the names of its contributors
   may be used to endorse or promote products derived from this software
   without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED.
```
