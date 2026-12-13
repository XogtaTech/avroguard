#!/bin/sh
# Everything avroguard claims, checked in one command.
#
#   ci/check.sh
#
# What it does not cover is printed at the end. That list is the point as much
# as the checks are: a gate that quietly covers less than the reader assumes is
# how a guarantee turns back into a habit.
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	echo "gofmt would rewrite:" >&2
	echo "$unformatted" >&2
	exit 1
fi
go vet ./...
go build ./...
go test ./... -race -count=1 -timeout=600s
# The fuzzer beyond its seed corpus, briefly: long enough to catch a guard
# that was loosened, not long enough to be a fuzzing campaign.
go test -run='^$' -fuzz='^FuzzDecoder$' -fuzztime="${FUZZTIME:-20s}" .

cat <<'GAPS'

== passed. what this gate does not cover:

  - That hamba/avro v2.31.0 would actually hang, overflow or exhaust memory on
    each refused input. The tests prove this package refuses the advisory
    patterns within a time and allocation budget; several of those inputs are
    refused because they are malformed, not because each was shown to break
    the library.
  - Fuzzing beyond the short run above. Longer campaigns are run by hand.
  - govulncheck. It is a separate CI job, because GO-2026-5046/5047/5048 have
    no fixed hamba release and are reported there as a warning.
GAPS
