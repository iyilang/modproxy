# modproxy

An iyi module proxy and checksum database. This repository is for staging only; staging responses must be marked noindex.

The R6 equality gate compares canonical h2 checksum lines against iyi 0.22.0 before proxy output can be trusted.

The skeleton does not serve requests or ingest packages. `corpus.txt` records
the tags returned by the catalog repositories, including non-module tags.
The equality gate currently checks fixtures and two db releases. iyi 0.22.0
rejects uppercase module paths, including the Tuntii catalog entries.
