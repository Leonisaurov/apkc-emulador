#!/usr/bin/env bash
# GitHub's documented udev preparation; only on an ephemeral hosted Actions VM.
set -euo pipefail
block(){ printf 'NO EJECUTABLE: %s\n' "$*"; exit 20; }
trap 'block "KVM permission preparation failed (line $LINENO)"' ERR
[[ ${GITHUB_ACTIONS:-} == true && ${RUNNER_ENVIRONMENT:-} == github-hosted && ${RUNNER_OS:-} == Linux ]] || block 'not an authorized GitHub-hosted Linux job'
[[ $(uname -m) == x86_64 ]] || block 'host is not x86_64'
[[ -c /dev/kvm ]] || block '/dev/kvm absent or not a character device; no device fabricated'
ls -l /dev/kvm
# Official GitHub recipe. No sudo on local hosts or self-hosted runners.
printf '%s\n' 'KERNEL=="kvm", GROUP="kvm", MODE="0666", OPTIONS+="static_node=kvm"' | sudo -n tee /etc/udev/rules.d/99-kvm4all.rules
sudo -n udevadm control --reload-rules
sudo -n udevadm trigger --name-match=kvm
sudo -n udevadm settle --timeout=10
ls -l /dev/kvm
# Existence and kernel API access remain independent requirements.
APKC_KVM_DEVICE=/dev/kvm bash "$(dirname "$0")/kvm-preflight.sh"
