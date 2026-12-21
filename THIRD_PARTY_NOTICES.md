# Third-party notices

This project contains material ported from the projects below. Each entry names the project, the
commit it was read at, and what was ported. Ported layouts are verified on our own replays; the test
named in each ported file's header comment is the evidence.

## r6-rec-reverse

- Project: `github.com/SorrowXXX/r6-rec-reverse`
- Commit: `e871d52`
- Ported (read as reference text; their code is not built, run or imported):
  - The prelude block chain at the start of the decompressed buffer and its trailer
    (`dissect/wire/prelude.go`).
  - The channel names and their CRC-32 ids (`dissect/wire/channels.go`).
- Commit: `4a3e4cb`
- Item names (`dissect/data/items.tsv`), copied as data from `format/catalogs.go`.
- The room-cell table (`dissect/data/room_cells.txt`), copied byte for byte from
  `cmd/recexport/room_cells.txt`, and the layout of its lookup (`dissect/lookups.go`).

Licence (copied from the project's `LICENSE` file):

```text
MIT License

Copyright (c) 2026 SorrowXXX and contributors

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
