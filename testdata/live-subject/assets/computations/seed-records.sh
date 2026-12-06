#!/bin/sh
# Prints the pristine seed store as the sync family's seed_records array.
/usr/bin/sed -E 's/.*"records":\[//; s/\].*//; s/\{"id":"([^"]*)","name":"([^"]*)"\}/{"key":"\1","field":"\2"}/g; s/^/[/; s/$/]/' "$1"
