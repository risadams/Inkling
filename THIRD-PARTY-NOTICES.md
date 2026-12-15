# Third-party notices

Inkling is built from work by others, under their licences. This file names each piece that ends up in the app and the licence it comes under. The licences' own words are at the end.

Two checks keep the first two lists complete. A Go test in `internal/houserules` fails when a module in `go.mod` has no row here, and the frontend's build stops when the page would carry a package that has none. Each also fails on a row for something Inkling no longer uses. The Go test fails as well on a licence that isn't one of the five at the end.

The copyright lines here leave out the email addresses that some of them carry. Each project's own licence file has its notice in full.

## Go modules

Every module in `go.mod`. No one build has them all, because some are for one system only.

| Module | Licence | Copyright |
| --- | --- | --- |
| [git.sr.ht/~jackmordaunt/go-toast/v2](https://git.sr.ht/~jackmordaunt/go-toast) | MIT | Copyright (c) 2023 Jack Mordaunt |
| [github.com/cloudflare/circl](https://github.com/cloudflare/circl) | BSD-3-Clause | Copyright (c) 2019 Cloudflare |
| [github.com/coder/websocket](https://github.com/coder/websocket) | ISC | Copyright (c) 2025 Coder |
| [github.com/danieljoos/wincred](https://github.com/danieljoos/wincred) | MIT | Copyright (c) 2014 Daniel Joos |
| [github.com/ebitengine/purego](https://github.com/ebitengine/purego) | Apache-2.0 | Copyright 2022-2026 The Ebitengine Authors |
| [github.com/emersion/go-ical](https://github.com/emersion/go-ical) | MIT | Copyright (c) 2020 Simon Ser |
| [github.com/emersion/go-imap/v2](https://github.com/emersion/go-imap) | MIT | Copyright (c) 2013 The Go-IMAP Authors |
| [github.com/emersion/go-message](https://github.com/emersion/go-message) | MIT | Copyright (c) 2016 emersion |
| [github.com/emersion/go-sasl](https://github.com/emersion/go-sasl) | MIT | Copyright (c) 2016 emersion |
| [github.com/emersion/go-smtp](https://github.com/emersion/go-smtp) | MIT | Copyright (c) 2010 The Go Authors; (c) 2014 Gleez Technologies; (c) 2016 emersion |
| [github.com/emersion/go-webdav](https://github.com/emersion/go-webdav) | MIT | Copyright (c) 2020 Simon Ser |
| [github.com/go-ole/go-ole](https://github.com/go-ole/go-ole) | MIT | Copyright © 2013-2017 Yasuhiro Matsumoto |
| [github.com/godbus/dbus/v5](https://github.com/godbus/dbus) | BSD-2-Clause | Copyright (c) 2013, Georg Reinke, Google |
| [github.com/keybase/go-keychain](https://github.com/keybase/go-keychain) | MIT | Copyright (c) 2015 Keybase |
| [github.com/ncruces/go-sqlite3](https://github.com/ncruces/go-sqlite3) | MIT | Copyright (c) 2023 Nuno Cruces |
| [github.com/ncruces/go-sqlite3-wasm/v6](https://github.com/ncruces/go-sqlite3-wasm) | MIT-0 | Copyright (c) 2026 Nuno Cruces |
| [github.com/ncruces/julianday](https://github.com/ncruces/julianday) | MIT | Copyright (c) 2022 Nuno Cruces |
| [github.com/ProtonMail/go-crypto](https://github.com/ProtonMail/go-crypto) | BSD-3-Clause | Copyright (c) 2009 The Go Authors |
| [github.com/smallstep/pkcs7](https://github.com/smallstep/pkcs7) | MIT | Copyright (c) 2015 Andrew Smith |
| [github.com/tdewolff/parse/v2](https://github.com/tdewolff/parse) | MIT | Copyright (c) 2015 Taco de Wolff |
| [github.com/teambition/rrule-go](https://github.com/teambition/rrule-go) | MIT | Copyright (c) 2017-2023 Teambition |
| [github.com/wailsapp/wails/v3](https://github.com/wailsapp/wails) | MIT | Copyright (c) 2018-Present Lea Anthony |
| [github.com/zalando/go-keyring](https://github.com/zalando/go-keyring) | MIT | Copyright (c) 2016 Zalando SE |
| [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto) | BSD-3-Clause | Copyright 2009 The Go Authors |
| [golang.org/x/net](https://pkg.go.dev/golang.org/x/net) | BSD-3-Clause | Copyright 2009 The Go Authors |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) | BSD-3-Clause | Copyright 2009 The Go Authors |
| [golang.org/x/term](https://pkg.go.dev/golang.org/x/term) | BSD-3-Clause | Copyright 2009 The Go Authors |
| [golang.org/x/text](https://pkg.go.dev/golang.org/x/text) | BSD-3-Clause | Copyright 2009 The Go Authors |
| [lukechampine.com/adiantum](https://github.com/lukechampine/adiantum) | MIT | Copyright (c) 2019 Luke Champine |
| [software.sslmate.com/src/go-pkcs12](https://github.com/SSLMate/go-pkcs12) | BSD-3-Clause | Copyright (c) 2015, 2018, 2019 Opsmate, Inc.; (c) 2009 The Go Authors |

go-toast is offered under the MIT licence or the Unlicense. Inkling takes it under MIT.

go-sqlite3-wasm is SQLite turned into Go. Its author's own part is under MIT No Attribution, which asks for nothing. SQLite itself is in the public domain, and has a row of its own below.

## Packages in the page

The npm packages whose code is in the page that the app shows. Vite builds the page and isn't part of it, apart from a few lines it adds to load the page's script.

| Package | Licence | Copyright |
| --- | --- | --- |
| [@fontsource-variable/atkinson-hyperlegible-next](https://github.com/googlefonts/atkinson-hyperlegible-next) | OFL-1.1 | Copyright 2020-2024 The Atkinson Hyperlegible Next Project Authors (https://github.com/googlefonts/atkinson-hyperlegible-next) |
| [@fontsource-variable/caveat](https://github.com/googlefonts/caveat) | OFL-1.1 | Copyright 2014 The Caveat Project Authors (https://github.com/googlefonts/caveat) |
| [@fontsource-variable/fraunces](https://github.com/undercasetype/Fraunces) | OFL-1.1 | Copyright 2020 The Fraunces Project Authors (github.com/undercasetype/Fraunces) |
| [@fontsource-variable/inter](https://github.com/rsms/inter) | OFL-1.1 | Copyright 2016 The Inter Project Authors (https://github.com/rsms/inter) |
| [@fontsource-variable/jetbrains-mono](https://github.com/JetBrains/JetBrainsMono) | OFL-1.1 | Copyright 2020 The JetBrains Mono Project Authors (https://github.com/JetBrains/JetBrainsMono) |
| [@wailsio/runtime](https://github.com/wailsapp/wails) | MIT | Copyright (c) 2018-Present Lea Anthony |
| [clsx](https://github.com/lukeed/clsx) | MIT | Copyright (c) Luke Edwards (lukeed.com) |
| [svelte](https://github.com/sveltejs/svelte) | MIT | Copyright (c) 2016-2026 Svelte Contributors |
| [vite](https://github.com/vitejs/vite) | MIT | Copyright (c) 2019-present, VoidZero Inc. and Vite contributors |

## Work inside those

Some of the above carry work by others under a notice of its own. Nothing can check this list. It was made by reading the packages, and it was last read at Wails v3.1.0. When `go.mod` has another Wails, the Go test fails, as a reminder to read again.

| Work | Licence | Copyright | Where |
| --- | --- | --- | --- |
| [Go's standard library and runtime](https://github.com/golang/go) | BSD-3-Clause | Copyright 2009 The Go Authors | Every build |
| [go-common-file-dialog](https://github.com/harry1453/go-common-file-dialog) | MIT | Copyright (c) 2019 Harry Phillips | Wails, on Windows |
| [OpenWebView2Loader, ported to Go](https://github.com/jchv/OpenWebView2Loader) | ISC | Copyright (c) 2020 John Chadwick, Copyright (c) 2022 Wails Project Developers | Wails, on Windows |
| [Parts of Go's runtime](https://github.com/golang/go) | BSD-3-Clause | Copyright 2009-2026 The Go Authors | purego |
| [Nano ID](https://github.com/ai/nanoid) | MIT | Copyright 2017 Andrey Sitnik | @wailsio/runtime |
| [is-callable](https://github.com/inspect-js/is-callable) | MIT | Copyright (c) 2015 Jordan Harband | @wailsio/runtime |
| [htmx](https://github.com/bigskysoftware/htmx) | BSD-2-Clause | Copyright (c) 2020, Big Sky Software | @wailsio/runtime |
| [is-promise](https://github.com/then/is-promise) | MIT | Copyright (c) 2014 Forbes Lindesay | svelte |
| [SQLite 3.55.0](https://sqlite.org/copyright.html) | Public domain | No copyright is claimed | go-sqlite3-wasm |
| [chacha20](https://github.com/aead/chacha20) | MIT | Copyright (c) 2016 Andreas Auernhammer | adiantum |
| [Parts of Go's crypto libraries](https://github.com/golang/go) | BSD-3-Clause | Copyright (c) 2009 The Go Authors | circl |
| [Go's cryptobyte and parts of its x509](https://github.com/golang/go) | BSD-3-Clause | Copyright 2017 The Go Authors | pkcs7 |
| [Simplify Gmail's list of email trackers](https://github.com/leggett/simplify-trackers) | BSD-3-Clause | Copyright (c) 2021, Michael Leggett (simpl.fyi) | Inkling's own `internal/trackers`, whose rules are taken from it |

The project's skeleton began as Wails's Svelte template: the `build/` folder, the Taskfiles and the frontend's set-up. Two images under `build/darwin` are still the template's own: the two that the macOS disk image uses. Inkling's icons are its own, drawn from `build/icons`. All of it comes under Wails's MIT licence.

## Licence texts

### MIT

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

### ISC

```text
Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES WITH
REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF MERCHANTABILITY
AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR ANY SPECIAL, DIRECT,
INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES WHATSOEVER RESULTING FROM
LOSS OF USE, DATA OR PROFITS, WHETHER IN AN ACTION OF CONTRACT, NEGLIGENCE OR
OTHER TORTIOUS ACTION, ARISING OUT OF OR IN CONNECTION WITH THE USE OR
PERFORMANCE OF THIS SOFTWARE.
```

Coder's copy says "and distribute" where this one says "and/or distribute".

### BSD-2-Clause

```text
Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions
are met:

1. Redistributions of source code must retain the above copyright notice,
this list of conditions and the following disclaimer.

2. Redistributions in binary form must reproduce the above copyright
notice, this list of conditions and the following disclaimer in the
documentation and/or other materials provided with the distribution.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
HOLDER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED
TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR
PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF
LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING
NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### BSD-3-Clause

As Go has it.

```text
Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### MIT-0

```text
Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### OFL-1.1

The fonts in the page: Fraunces, JetBrains Mono and Caveat, each with its copyright line above.

```
This Font Software is licensed under the SIL Open Font License, Version 1.1.
This license is copied below, and is also available with a FAQ at:
http://scripts.sil.org/OFL


-----------------------------------------------------------
SIL OPEN FONT LICENSE Version 1.1 - 26 February 2007
-----------------------------------------------------------

PREAMBLE
The goals of the Open Font License (OFL) are to stimulate worldwide
development of collaborative font projects, to support the font creation
efforts of academic and linguistic communities, and to provide a free and
open framework in which fonts may be shared and improved in partnership
with others.

The OFL allows the licensed fonts to be used, studied, modified and
redistributed freely as long as they are not sold by themselves. The
fonts, including any derivative works, can be bundled, embedded,
redistributed and/or sold with any software provided that any reserved
names are not used by derivative works. The fonts and derivatives,
however, cannot be released under any other type of license. The
requirement for fonts to remain under this license does not apply
to any document created using the fonts or their derivatives.

DEFINITIONS
"Font Software" refers to the set of files released by the Copyright
Holder(s) under this license and clearly marked as such. This may
include source files, build scripts and documentation.

"Reserved Font Name" refers to any names specified as such after the
copyright statement(s).

"Original Version" refers to the collection of Font Software components as
distributed by the Copyright Holder(s).

"Modified Version" refers to any derivative made by adding to, deleting,
or substituting -- in part or in whole -- any of the components of the
Original Version, by changing formats or by porting the Font Software to a
new environment.

"Author" refers to any designer, engineer, programmer, technical
writer or other person who contributed to the Font Software.

PERMISSION & CONDITIONS
Permission is hereby granted, free of charge, to any person obtaining
a copy of the Font Software, to use, study, copy, merge, embed, modify,
redistribute, and sell modified and unmodified copies of the Font
Software, subject to the following conditions:

1) Neither the Font Software nor any of its individual components,
in Original or Modified Versions, may be sold by itself.

2) Original or Modified Versions of the Font Software may be bundled,
redistributed and/or sold with any software, provided that each copy
contains the above copyright notice and this license. These can be
included either as stand-alone text files, human-readable headers or
in the appropriate machine-readable metadata fields within text or
binary files as long as those fields can be easily viewed by the user.

3) No Modified Version of the Font Software may use the Reserved Font
Name(s) unless explicit written permission is granted by the corresponding
Copyright Holder. This restriction only applies to the primary font name as
presented to the users.

4) The name(s) of the Copyright Holder(s) or the Author(s) of the Font
Software shall not be used to promote, endorse or advertise any
Modified Version, except to acknowledge the contribution(s) of the
Copyright Holder(s) and the Author(s) or with their explicit written
permission.

5) The Font Software, modified or unmodified, in part or in whole,
must be distributed entirely under this license, and must not be
distributed under any other license. The requirement for fonts to
remain under this license does not apply to any document created
using the Font Software.

TERMINATION
This license becomes null and void if any of the above conditions are
not met.

DISCLAIMER
THE FONT SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO ANY WARRANTIES OF
MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT
OF COPYRIGHT, PATENT, TRADEMARK, OR OTHER RIGHT. IN NO EVENT SHALL THE
COPYRIGHT HOLDER BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY,
INCLUDING ANY GENERAL, SPECIAL, INDIRECT, INCIDENTAL, OR CONSEQUENTIAL
DAMAGES, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
FROM, OUT OF THE USE OR INABILITY TO USE THE FONT SOFTWARE OR FROM
OTHER DEALINGS IN THE FONT SOFTWARE.
```

### Public domain

SQLite's authors give it no licence, only this blessing in place of one:

```text
The author disclaims copyright to this source code.  In place of
a legal notice, here is a blessing:

   May you do good and not evil.
   May you find forgiveness for yourself and forgive others.
   May you share freely, never taking more than you give.
```

### Apache-2.0

This is Inkling's own licence too. Its words are in [LICENSE](LICENSE).
