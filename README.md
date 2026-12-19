# modproxy

[![Net CI time saved in this repository over the last 30 days](https://metrics.stoop.build/b/bty2dywywee76a5p4hohifrko7.svg)](https://github.com/iyilang/modproxy/actions/workflows/stoop-report.yml)

An iyi module proxy and checksum database. This repository is for staging only; staging responses must be marked noindex.

The R6 equality gate compares canonical h2 checksum lines against iyi 0.22.0 before proxy output can be trusted.

`corpus.txt` records the catalog tags, including tags that are not module
versions. The equality gate compares the extracted ingest archive and manifest
with `iyi get` for lowercase paths; iyi 0.22.0 rejects uppercase paths.

The index accepts an inclusive `since` timestamp. Resume at the last timestamp
and deduplicate by path and version. Its limit defaults to 2000 and is capped
at 2000. A group of more than 2000 entries with exactly the same timestamp
cannot be paged past with this interface, as with Go's index.
