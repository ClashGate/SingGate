"""Loopback-only fixture for the installed ClashGate HTTP handlers.
Only transport and OS-level core application are replaced; pairing, stores,
config fragments, introductions, sessions and the real add handler are intact.
"""
import json
import os
import time
import ssl
import urllib.error
import urllib.parse
import urllib.request
from http.server import ThreadingHTTPServer

import panel
import cg_http
import cg_cluster
import cg_http_cluster

routes = json.loads(os.environ["FIXTURE_ROUTES"])
cert = os.path.join(os.environ["CLASHGATE_ROOT"], "local.pem")
client_ctx = ssl.create_default_context(cafile=cert)

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *_args, **_kwargs):
        return None

def loopback(base, path, data=None, timeout=15):
    if base not in routes:
        raise cg_cluster.ClusterError("not a loopback fixture host")
    body = urllib.parse.urlencode(data).encode() if data is not None else None
    req = urllib.request.Request(routes[base] + path, data=body)
    try:
        resp = urllib.request.build_opener(NoRedirect, urllib.request.HTTPSHandler(context=client_ctx)).open(req, timeout=timeout)
    except urllib.error.HTTPError as error:
        resp = error
    with resp:
        raw = resp.read()
        return resp.code, json.loads(raw) if raw else {}, resp.headers.get("Server", "")

cg_cluster.cluster_http = loopback
cg_http_cluster.cluster_http = loopback
cg_cluster.local_cluster_url = lambda: ("https://relocated.example.net" if os.path.exists(os.path.join(os.environ["CLASHGATE_ROOT"], "move")) else "https://clash.example.net")
cg_http_cluster.local_cluster_url = cg_cluster.local_cluster_url
cg_cluster.apply_cluster_live = lambda *_args: None
cg_http.Panel.cfg = {
    "username": "admin", "password_hash": panel.hash_password("fixture-clash-pass"),
    "sub_token": "fixture-subscription", "port": 443, "tls_cert": "fixture-only",
}
cg_http.Panel.sessions["fixture-user"] = {"csrf": "preview", "exp": time.time() + 3600}
server = ThreadingHTTPServer(("127.0.0.1", 0), cg_http.Panel)
tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
tls.load_cert_chain(cert, os.path.join(os.environ["CLASHGATE_ROOT"], "local.key"))
server.socket = tls.wrap_socket(server.socket, server_side=True)
print(server.server_port, flush=True)
server.serve_forever()
