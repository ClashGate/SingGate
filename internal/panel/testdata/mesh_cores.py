"""Exercise the two rendered exits against real cores on loopback, with TLS verification."""
import contextlib
import json
import os
from pathlib import Path
import re
import socket
import subprocess
import sys
import time

sg, cg = map(Path, sys.argv[1:])
sb, mh = os.environ["SINGGATE_TEST_CORE"], os.environ["MIHOMO_TEST_CORE"]
host = "127.0.0.1"


def port():
    with socket.socket() as sock:
        sock.bind((host, 0))
        return sock.getsockname()[1]


def openssl(*args):
    subprocess.run(["openssl", *args], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def exercise(proxy, target):
    # A CONNECT request and a unique payload, delivered to a local TCP echo target.
    with socket.create_connection((host, proxy), timeout=5) as client:
        addr = f"{host}:{target.getsockname()[1]}"
        client.sendall(f"CONNECT {addr} HTTP/1.1\r\nHost: {addr}\r\n\r\n".encode())
        stream = client.makefile("rb")
        assert b" 200 " in stream.readline()
        while stream.readline() not in (b"\r\n", b""):
            pass
        marker = os.urandom(48)
        client.sendall(marker)
        with target.accept()[0] as peer:
            peer.settimeout(5)
            assert peer.recv(len(marker), socket.MSG_WAITALL) == marker
            peer.sendall(marker[::-1])
            assert stream.read(len(marker)) == marker[::-1]


@contextlib.contextmanager
def core(binary, args, proxy, log):
    with log.open("w") as output:
        proc = subprocess.Popen([binary, *args], cwd=cg, stdout=output, stderr=output,
                                env={**os.environ, "SSL_CERT_FILE": str(cg / "ca.pem")})
        try:
            for _ in range(100):
                if proc.poll() is not None:
                    raise RuntimeError("core exited during startup")
                try:
                    socket.create_connection((host, proxy), timeout=.1).close()
                    break
                except OSError:
                    time.sleep(.05)
            else:
                raise RuntimeError("core startup timed out")
            yield
        finally:
            proc.terminate()
            proc.wait(timeout=5)


os.chdir(cg)
openssl("req", "-x509", "-newkey", "rsa:2048", "-nodes", "-subj", "/CN=Loopback CA", "-days", "1",
        "-keyout", "ca.key", "-out", "ca.pem")
openssl("req", "-newkey", "rsa:2048", "-nodes", "-subj", "/CN=music.example.net",
        "-keyout", "privkey.pem", "-out", "req.pem")
Path("ext").write_text("subjectAltName=DNS:music.example.net,DNS:clash.example.net\n")
openssl("x509", "-req", "-in", "req.pem", "-CA", "ca.pem", "-CAkey", "ca.key", "-CAcreateserial",
        "-days", "1", "-extfile", "ext", "-out", "fullchain.pem")

# Replace public addresses and ACME with local fixtures. Keep users, passwords, SNI,
# inbound routes and both rendered outbound definitions from the actual join.
a, b = port(), port()
conf = json.loads(sg.read_text())
conf.pop("certificate_providers")
conf["log"]["level"] = "info"
listener = next(x for x in conf["inbounds"] if x["tag"] == "cluster-in")
listener["listen"] = host
listener["tls"].pop("certificate_provider")
listener["tls"].update(certificate_path=str(cg / "fullchain.pem"), key_path=str(cg / "privkey.pem"))
conf["inbounds"] = [listener, {"type": "mixed", "tag": "test", "listen": host, "listen_port": a}]
for x in conf["outbounds"]:
    if x["type"] == "anytls":
        x["server"] = host
conf["route"]["final"] = "clash.example.net|Cluster"
Path("sg.json").write_text(json.dumps(conf))
proxies = Path("proxies.cluster.yaml").read_text()
listeners = Path("listeners.cluster.yaml").read_text()
listeners = listeners.replace("/etc/clashgate/certs/", str(cg) + "/").replace("0.0.0.0", host)
proxies = re.sub(r"server: .*", "server: " + host, proxies)
link = next(x for x in json.loads(Path("cluster.json").read_text())["links"] if "music." in x["url"])
Path("mh.yaml").write_text(f"mixed-port: {b}\nlog-level: info\nlisteners:\n{listeners}proxies:\n{proxies}"
                           f"rules:\n  - MATCH,{link['name']}|Cluster\n")
try:
    with socket.socket() as target, core(sb, ["run", "-c", "sg.json"], a, Path("sb.log")), \
            core(mh, ["-d", str(cg), "-f", str(cg / "mh.yaml")], b, Path("mh.log")):
        target.bind((host, 0))
        target.settimeout(5)
        target.listen()
        exercise(a, target)
        exercise(b, target)
    assert "outbound/anytls[clash.example.net|Cluster]" in Path("sb.log").read_text()
    assert "inbound/anytls[cluster-in]" in Path("sb.log").read_text()
    assert link["name"] + "|Cluster" in Path("mh.log").read_text()
    print("Verified TCP through both AnyTLS exits, sing-box -> Mihomo and Mihomo -> sing-box")
except Exception:
    for log in (Path("sb.log"), Path("mh.log")):
        if log.exists():
            print(log.read_text()[-1900:])
    raise
