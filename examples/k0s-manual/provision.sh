#!/bin/bash

set -eux -o pipefail
apk add --no-cache curl
curl -sfL https://get.k0s.sh | sh
k0s single