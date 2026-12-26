# SingGate Linux installation

## One-click install

Use the [one-click command in the README](README.md#一键安装) to install the latest stable Release. The single `install.sh` entry resolves the latest stable SingGate tag before setup. To select a specific release, append `-s -- --version v0.45` to the final `bash` in the command. An installer extracted from a release archive defaults to that archive’s version. Using `--binary` skips the SingGate release lookup and download. To verify archives manually, follow the steps below.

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

The installer writes both units itself. Do not install the reference copies separately. Check HTTPS login and cloud firewall access. To connect a trusted panel, use **Cluster → Add an existing panel** on either side. Enter the other panel's HTTPS origin and password once. Both machines need inbound access to the panel and cluster listener ports. Members can open each other's panels without a second login. Shared inventories can include usable node credentials. Revoke inventory access to stop new reads. Same-project configuration sync requires the destination password and replaces it with the source password. Cross-project members are skipped.

To rebuild from source with the project Go and Node toolchains, run `(cd web && npm ci && npm run build) && bash scripts/package.sh` from the repository root. Generate SHA256SUMS inside dist with `sha256sum singgate-linux-{amd64,arm64}.tar.gz > SHA256SUMS`.
