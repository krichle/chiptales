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
# The user guide states about.Release, so a release tag must match it.
release=$(sed -n 's/^const Release = "\(.*\)"$/\1/p' internal/about/about.go)
if [ "$version" != dev ] && [ "$version" != "$release" ]; then
  echo "tag $version differs from about.Release ($release) in internal/about/about.go" >&2
  exit 1
fi
echo "VERSION=$version"
echo "FILE_VERSION=$fv"
echo "LDFLAGS=-s -w -X github.com/krichle/chiptales/internal/about.version=$version -X github.com/krichle/chiptales/internal/about.commit=${GITHUB_SHA:-}"
