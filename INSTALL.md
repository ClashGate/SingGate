# SingGate Linux installation

## One-click install

Use the [one-click command in the README](README.md#一键安装) to install the latest stable Release. It resolves the release tag before running the installer. To verify archives manually, follow the steps below.

## Manual archive verification

Clean VPS startup, real certificates, upgrades and rollback remain unverified. Use a disposable authorized host with a snapshot and console access. Installation creates a service account and files under /etc/singgate, starts systemd units, can change firewall rules and may request a certificate. Keep the terminal private. It prints credentials and a subscription link.

Requires root, Bash, systemd, apt/dnf/yum, standard Linux utilities including useradd, CA certificates, curl, tar, gzip, openssl, ss and getent. Only the panel is local. Allow network access for missing packages, public IP detection, GitHub downloads of upstream sing-box (1.14+ required) and any certificate validation. Prepare public DNS and TLS or a matching manual certificate and key. Review install.sh first.

Download both archives and SHA256SUMS from [latest release](https://github.com/ClashGate/SingGate/releases/latest) into an empty directory. In that directory as root, verify both archives before proceeding. Choose amd64 for x86_64 or arm64 for aarch64. Stop on any failure.

```bash
set -e
sha256sum -c SHA256SUMS
arch=amd64  # change to arm64 on aarch64
mkdir panel-test
tar -xzf "singgate-linux-$arch.tar.gz" -C panel-test
cd panel-test
./singgate version
bash ./install.sh --lang en --binary "$PWD/singgate"
systemctl is-active singgate-core.service singgate.service
```

The installer writes both units itself. Do not install the reference copies separately. Check HTTPS login and cloud firewall access. On two owned public HTTPS panels, verify both addresses and pair privately in Cluster administration. Refresh Member nodes on each. New pairs share names, protocols and listener status only. Keep names free of secrets. For existing pairs choose Share local inventory on each panel whose list should be visible. Revoke inventory access locally to stop further reads.

To rebuild from source with the project Go and Node toolchains, run `(cd web && npm ci && npm run build) && bash scripts/package.sh` from the repository root. Generate SHA256SUMS inside dist with `sha256sum singgate-linux-{amd64,arm64}.tar.gz > SHA256SUMS`.
