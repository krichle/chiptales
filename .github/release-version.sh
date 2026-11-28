#!/bin/sh
# Prints the version settings of a release build, for $GITHUB_ENV:
# VERSION is the tag (v1.2.3) or dev, FILE_VERSION the same without the v
# (0.0.0-dev outside a tag) for the package metadata, and LDFLAGS stamps
# the version and commit into the program.
set -eu
version=dev
if [ "${GITHUB_REF_TYPE:-}" = tag ]; then version=$GITHUB_REF_NAME; fi
fv=${version#v}
if [ "$fv" = dev ]; then fv=0.0.0-dev; fi
echo "VERSION=$version"
echo "FILE_VERSION=$fv"
echo "LDFLAGS=-s -w -X github.com/krichle/chiptales/internal/about.version=$version -X github.com/krichle/chiptales/internal/about.commit=${GITHUB_SHA:-}"
