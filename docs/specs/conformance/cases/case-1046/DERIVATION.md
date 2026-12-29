# Offline baseline

Derived before running pql.

- QR22: both digests are foreign and no approved set exists; refuse before collection with exit 2 and baseline_other_rules. QE23 leaves all lists empty and left_out null. No call starts.

QE23 order: QR22 is step 6 and reading the host is step 8, so host is not_determined. QE25 keeps declared probe and row counts, while not_measured is null before collection.
