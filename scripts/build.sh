#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:-dev}
if [[ $version != dev && ! $version =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
    echo 'Expected a tag in vMAJOR.MINOR.PATCH format' >&2
    exit 1
fi
commit=$(git rev-parse HEAD)
mkdir -p dist
for arch in amd64 arm64 ppc64le s390x; do
    echo "Building $version for linux/$arch"
    CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -mod=readonly -trimpath -buildvcs=false \
        -ldflags="-s -w -X main.version=$version -X main.commit=$commit" \
        -o "dist/centos-init-linux-$arch" ./cmd/centos-init
done
cp install.sh dist/install.sh
cd dist
sha256sum centos-init-linux-{amd64,arm64,ppc64le,s390x} install.sh > SHA256SUMS
sha256sum -c SHA256SUMS
