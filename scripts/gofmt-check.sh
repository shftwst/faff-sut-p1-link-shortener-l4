#!/usr/bin/env sh
# Fail if any Go file is not gofmt-clean. Runs gofmt inside a golang container
# so no host Go toolchain is required.
set -eu
out=$(docker run --rm -v "$PWD":/src -w /src golang:1.22 gofmt -l .)
if [ -n "$out" ]; then
  echo "gofmt needed on:"
  echo "$out"
  exit 1
fi
echo "gofmt clean"
