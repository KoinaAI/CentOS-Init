#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
# Exercise the bootstrap with local fixtures instead of starting an initializer.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
mkdir -p "$work/bin" "$work/assets" "$work/tmp"
export PATH="$work/bin:$PATH" FIXTURES="$work/assets" TMPDIR="$work/tmp"
cat > "$work/bin/uname" <<'MOCK'
#!/usr/bin/env bash
echo "$MACHINE"
MOCK
cat > "$work/bin/curl" <<'MOCK'
#!/usr/bin/env bash
set -eu
while [[ $1 != -o ]]; do shift; done
[[ $3 == "https://github.com/KoinaAI/CentOS-Init/releases/$EXPECTED_PATH/$2" ]]
cp "$FIXTURES/$2" "$2"
MOCK
chmod +x "$work/bin/"*
for spec in x86_64:amd64 aarch64:arm64 arm64:arm64 s390x:s390x ppc64le:ppc64le; do
    export MACHINE=${spec%:*}
    file=centos-init-linux-${spec#*:}
    printf '#!/bin/bash\necho "%s %s"\n' "$file" "\$1" > "$FIXTURES/$file"
    (cd "$FIXTURES" && sha256sum "$file" > SHA256SUMS)
    result=$(EXPECTED_PATH=latest/download bash install.sh --version)
    [[ $result == "$file --version" ]]
    result=$(CENTOS_INIT_VERSION=v1.2.3 EXPECTED_PATH=download/v1.2.3 bash install.sh --dry-run)
    [[ $result == "$file --dry-run" ]]
done
export EXPECTED_PATH=latest/download
printf '# damaged\n' >> "$FIXTURES/$file"
if bash install.sh; then echo 'Accepted corrupted binary'; exit 1; fi
if MACHINE=unknown bash install.sh; then echo 'Accepted unsupported target'; exit 1; fi
if CENTOS_INIT_VERSION=invalid bash install.sh; then echo 'Accepted invalid version'; exit 1; fi
[[ -z $(ls -A "$TMPDIR") ]]
echo 'Installer checks passed'
