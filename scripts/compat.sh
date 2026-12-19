#!/usr/bin/env bash
#
# Local Terraform/OpenTofu compatibility matrix for the motim/lima provider.
#
# For every CLI version pinned in scripts/compat-versions.txt, runs
# `fmt -check` and `validate` over every examples/*/ directory against the
# provider built by `make build`, using dev_overrides (no init, ever).
#
# CLIs are cached under .cache/compat/<version>/: downloaded only when the
# binary is missing, to a .part file first and moved into place only after a
# complete download, so a re-run never serves a partial download.
#
# Exit: 0 = every version x example cell passed, 1 = at least one failure.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
VERSIONS_FILE="${SCRIPT_DIR}/compat-versions.txt"
CACHE_DIR="${REPO_ROOT}/.cache/compat"

log() {
  printf 'compat: %s\n' "$*"
}

die() {
  printf 'compat: error: %s\n' "$*" >&2
  exit 1
}

# --- platform detection ---------------------------------------------------------

case "$(uname -s)" in
  Darwin) os="darwin" ;;
  Linux)  os="linux" ;;
  *)      die "unsupported operating system: $(uname -s)" ;;
esac

case "$(uname -m)" in
  arm64|aarch64) arch="arm64" ;;
  x86_64|amd64)  arch="amd64" ;;
  *)             die "unsupported architecture: $(uname -m)" ;;
esac

PLATFORM="${os}_${arch}"
log "platform: ${PLATFORM}"

# --- language guard (English-only examples) ------------------------------------
# User-facing examples must be English (AGENTS.md). Runs before any CLI
# download: the cheapest check first.
set +e
LC_ALL=C grep -rn '[^ -~]' "${REPO_ROOT}/examples/" --include='*.tf'
guard_code=$?
set -e
if [ "${guard_code}" -gt 1 ]; then
  die "language guard failed to run (grep exit ${guard_code})"
fi
if [ "${guard_code}" -eq 0 ]; then
  die "non-ASCII characters found in examples/ — user-facing docs must be English (AGENTS.md)"
fi

# --- CLI resolution ---------------------------------------------------------------
#
# resolve_cli TOOL VERSION sets RESOLVED_CLI to the cached binary path (and
# RESOLVED_FROM to "cache" or "download"). Downloads only when the binary is
# missing; the archive lands on a .part file first and is moved into place
# only after a complete download (cache integrity).

RESOLVED_CLI=""
RESOLVED_FROM=""

resolve_cli() {
  local tool="$1"
  local version="$2"
  local dir="${CACHE_DIR}/${version}"
  local binary="${dir}/${tool}"
  local url archive

  if [ -x "${binary}" ]; then
    RESOLVED_CLI="${binary}"
    RESOLVED_FROM="cache"
    return 0
  fi

  case "${tool}" in
    tofu)
      archive="tofu_${version}_${PLATFORM}.tar.gz"
      url="https://github.com/opentofu/opentofu/releases/download/v${version}/${archive}"
      ;;
    terraform)
      archive="terraform_${version}_${PLATFORM}.zip"
      url="https://releases.hashicorp.com/terraform/${version}/${archive}"
      ;;
    *)
      die "unknown tool in ${VERSIONS_FILE}: ${tool}"
      ;;
  esac

  mkdir -p "${dir}"
  log "downloading ${url}"
  curl --fail --silent --show-error --location \
    --output "${dir}/${archive}.part" "${url}"
  mv "${dir}/${archive}.part" "${dir}/${archive}"

  case "${tool}" in
    tofu)      tar -xzf "${dir}/${archive}" -C "${dir}" ;;
    terraform) unzip -q -o "${dir}/${archive}" -d "${dir}" ;;
  esac

  [ -x "${binary}" ] || die "extraction did not produce ${binary}"
  RESOLVED_CLI="${binary}"
  RESOLVED_FROM="download"
}

# --- pinned versions ----------------------------------------------------------------

[ -f "${VERSIONS_FILE}" ] || die "missing versions file: ${VERSIONS_FILE}"

tools=()
versions=()

while read -r tool version || [ -n "${tool}" ]; do
  case "${tool}" in
    ''|\#*) continue ;;
  esac
  [ -n "${version}" ] || die "malformed line in ${VERSIONS_FILE}: ${tool} ${version}"
  tools+=("${tool}")
  versions+=("${version}")
done < "${VERSIONS_FILE}"

[ "${#tools[@]}" -gt 0 ] || die "no versions pinned in ${VERSIONS_FILE}"

# --- resolve every pinned CLI up front ------------------------------------------------

clis=()
i=0
while [ "${i}" -lt "${#tools[@]}" ]; do
  resolve_cli "${tools[${i}]}" "${versions[${i}]}"
  clis+=("${RESOLVED_CLI}")
  log "${tools[${i}]} ${versions[${i}]}: ${RESOLVED_FROM} (${RESOLVED_CLI})"
  i=$((i + 1))
done

# --- build the provider once -----------------------------------------------------------

log "building provider (make build)"
make -C "${REPO_ROOT}" build

# --- dev_overrides CLI config (no init, ever) --------------------------------------------
#
# dev_overrides points the motim/lima provider at the repo's bin/ directory,
# direct {} keeps everything else on the default installation path. With
# dev_overrides the provider binary is used directly and init would fail for
# a provider not published in the registry, so no init is ever run; validate
# resolves the schema from the dev override without it.

TF_RC="$(mktemp)"
trap 'rm -f "${TF_RC}"' EXIT

cat > "${TF_RC}" <<EOF
provider_installation {
  dev_overrides {
    "motim/lima" = "${REPO_ROOT}/bin"
  }
  direct {}
}
EOF
export TF_CLI_CONFIG_FILE="${TF_RC}"

# --- example directories -------------------------------------------------------------------

example_dirs=()
for dir in "${REPO_ROOT}"/examples/*/; do
  [ -d "${dir}" ] || continue
  example_dirs+=("${dir%/}")
done

[ "${#example_dirs[@]}" -gt 0 ] || die "no examples/*/ directories found under ${REPO_ROOT}"

# --- run the matrix ------------------------------------------------------------------------

nrows="${#tools[@]}"
ncols="${#example_dirs[@]}"

results=()
fail_logs=()
failures=0

row=0
while [ "${row}" -lt "${nrows}" ]; do
  cli="${clis[${row}]}"
  col=0
  while [ "${col}" -lt "${ncols}" ]; do
    dir="${example_dirs[${col}]}"
    label="${tools[${row}]} ${versions[${row}]} x ${dir#"${REPO_ROOT}/"}"
    if out="$(
      {
        "${cli}" -chdir="${dir}" fmt -check &&
        "${cli}" -chdir="${dir}" validate
      } 2>&1
    )"; then
      result="PASS"
    else
      result="FAIL"
      failures=$((failures + 1))
      fail_logs+=("--- ${label} ---")
      fail_logs+=("${out}")
    fi
    results[$((row * ncols + col))]=${result}
    printf 'compat: %s ... %s\n' "${label}" "${result}"
    col=$((col + 1))
  done
  row=$((row + 1))
done

# --- matrix report ----------------------------------------------------------------------------

col_names=()
col=0
while [ "${col}" -lt "${ncols}" ]; do
  col_names+=("$(basename "${example_dirs[${col}]}")")
  col=$((col + 1))
done

row_labels=()
row=0
while [ "${row}" -lt "${nrows}" ]; do
  row_labels+=("${tools[${row}]} ${versions[${row}]}")
  row=$((row + 1))
done

# Column widths: widest of the header and the cell values in that column.
widths=()
col=0
while [ "${col}" -lt "${ncols}" ]; do
  widths[${col}]=${#col_names[${col}]}
  col=$((col + 1))
done

row=0
while [ "${row}" -lt "${nrows}" ]; do
  col=0
  while [ "${col}" -lt "${ncols}" ]; do
    len="${#results[$((row * ncols + col))]}"
    if [ "${len}" -gt "${widths[${col}]}" ]; then
      widths[${col}]=${len}
    fi
    col=$((col + 1))
  done
  row=$((row + 1))
done

label_width=${#row_labels[0]}
row=0
while [ "${row}" -lt "${nrows}" ]; do
  if [ "${#row_labels[${row}]}" -gt "${label_width}" ]; then
    label_width="${#row_labels[${row}]}"
  fi
  row=$((row + 1))
done

header="tool/version"
if [ "${#header}" -gt "${label_width}" ]; then
  label_width="${#header}"
fi

printf '\ncompat: matrix (%d versions x %d examples)\n\n' "${nrows}" "${ncols}"
printf '%-*s' "${label_width}" "${header}"
col=0
while [ "${col}" -lt "${ncols}" ]; do
  printf ' %-*s' "${widths[${col}]}" "${col_names[${col}]}"
  col=$((col + 1))
done
printf '\n'

row=0
while [ "${row}" -lt "${nrows}" ]; do
  printf '%-*s' "${label_width}" "${row_labels[${row}]}"
  col=0
  while [ "${col}" -lt "${ncols}" ]; do
    printf ' %-*s' "${widths[${col}]}" "${results[$((row * ncols + col))]}"
    col=$((col + 1))
  done
  printf '\n'
  row=$((row + 1))
done

total=$((nrows * ncols))
printf '\n'
if [ "${failures}" -eq 0 ]; then
  log "result: ${total}/${total} cells PASS"
  exit 0
fi

log "result: $((total - failures))/${total} cells PASS, ${failures} FAILED"
printf '\n'
line=0
while [ "${line}" -lt "${#fail_logs[@]}" ]; do
  printf '%s\n' "${fail_logs[${line}]}"
  line=$((line + 1))
done
exit 1