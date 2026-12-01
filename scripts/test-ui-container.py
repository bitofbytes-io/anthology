#!/usr/bin/env python3
"""Run the built nonroot UI image; fail if Docker or port 8080 is unavailable.

This is the only UI check script: it covers the container's user, permissions
and listeners, response headers, routes, assets and probes, the production
HTML's lack of inline scripts and handlers, and runtime API URL handling.

Build first: docker build -f Docker/Dockerfile.ui -t anthology-ui:local .
Then run: python3 scripts/test-ui-container.py --image anthology-ui:local --verbose
Only disposable containers from the supplied local image are created. Nothing
is pushed, and no API, credentials, production service or browser is required.
"""
import argparse
from html.parser import HTMLParser
import json
import subprocess
import time
import unittest
import urllib.error
import urllib.parse
import urllib.request
import uuid

parser = argparse.ArgumentParser()
parser.add_argument("--image", required=True, help="already-built local UI image")
args, unittest_args = parser.parse_known_args()


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, request, fp, code, msg, headers, newurl):
        return None


class Assets(HTMLParser):
    def __init__(self):
        super().__init__()
        self.paths = []
        self.inline = []  # Inline scripts and event handlers the CSP would block.

    def handle_starttag(self, tag, attributes):
        attrs = dict(attributes)
        self.inline += [f"{key} on <{tag}>" for key in attrs if key.startswith("on")]
        if tag == "script" and not attrs.get("src"):
            self.inline.append("inline <script>")
        if tag == "script" and attrs.get("src"):
            self.paths.append(attrs["src"])
        if tag == "link" and attrs.get("rel") == "stylesheet" and attrs.get("href"):
            self.paths.append(attrs["href"])


class UIContainerTests(unittest.TestCase):
    def docker(self, *command, check=True, timeout=60):
        try:
            result = subprocess.run(["docker", *command], capture_output=True, text=True,
                                    timeout=timeout)
        except subprocess.TimeoutExpired:
            self.fail(f"docker {command[0]} timed out after {timeout}s for image {args.image}")
        if check and result.returncode:
            self.fail(f"docker {command[0]} failed: {result.stderr}")
        return result

    def container_name(self):
        name = "anthology-ui-test-" + uuid.uuid4().hex
        self.addCleanup(self.docker, "rm", "--force", name, check=False, timeout=20)
        return name

    def request(self, port, path):
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect)
        request = urllib.request.Request(f"http://127.0.0.1:{port}{path}",
                                         headers={"Host": "anthology.example.test"})
        try:
            response = opener.open(request, timeout=5)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            return response.status, response.headers, response.read()

    def assert_headers(self, headers):
        self.assertEqual(headers["Server"], "nginx")
        self.assertEqual(headers["X-Content-Type-Options"], "nosniff")
        self.assertEqual(headers["X-Frame-Options"], "DENY")
        self.assertEqual(headers["Referrer-Policy"], "strict-origin-when-cross-origin")
        self.assertEqual(headers["Permissions-Policy"], "camera=(self), microphone=(), geolocation=()")
        csp = headers["Content-Security-Policy"]
        self.assertIn("connect-src 'self' https://api.example.test:8443;", csp)
        self.assertIn("script-src 'self';", csp)
        self.assertIn("frame-ancestors 'none';", csp)
        self.assertNotIn("unsafe-eval", csp)

    def test_nonroot_8080_permissions_headers_assets_redirects_and_probes(self):
        metadata = json.loads(self.docker("image", "inspect", args.image).stdout)[0]
        self.assertEqual(metadata["Config"]["User"], "nginx")
        # The unchanged official base advertises 80. Check actual listeners
        # below instead of mistaking inherited EXPOSE metadata for a listener.
        self.assertIn("8080/tcp", metadata["Config"]["ExposedPorts"])
        name = self.container_name()
        api_url = "https://api.example.test:8443/v1/api"
        self.docker("run", "--detach", "--name", name,
                    "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
                    "--publish", "127.0.0.1::8080",
                    "--env", "NG_APP_API_URL=" + api_url, args.image)
        metadata = json.loads(self.docker("inspect", name).stdout)[0]
        binding = metadata["NetworkSettings"]["Ports"]["8080/tcp"]
        self.assertEqual(len(binding), 1)
        self.assertEqual(binding[0]["HostIp"], "127.0.0.1")
        port = int(binding[0]["HostPort"])
        for attempt in range(100):
            try:
                if self.request(port, "/ready")[0] == 200:
                    break
            except (OSError, urllib.error.URLError):
                pass
            time.sleep(.1)
        else:
            self.fail(f"UI listener {port} did not become ready: "
                      + self.docker("logs", name, check=False).stderr)
        self.docker("exec", name, "nginx", "-t")
        uid = int(self.docker("exec", name, "id", "-u").stdout)
        self.assertNotEqual(uid, 0)
        self.assertEqual(uid, int(self.docker("exec", name, "id", "-u", "nginx").stdout))
        status = dict(line.split(":", 1) for line in
                      self.docker("exec", name, "cat", "/proc/1/status").stdout.splitlines())
        self.assertEqual(status["Name"].strip(), "nginx")
        self.assertEqual([int(value) for value in status["Uid"].split()], [uid] * 4)
        self.assertEqual(int(status["CapEff"].strip(), 16), 0)
        self.assertEqual(self.docker("exec", name, "cat", "/tmp/nginx.pid").stdout.strip(), "1")
        listening_ports = set()
        for table in ["/proc/net/tcp", "/proc/net/tcp6"]:
            for line in self.docker("exec", name, "cat", table).stdout.splitlines()[1:]:
                fields = line.split()
                if fields[3] == "0A":  # Linux TCP_LISTEN
                    listening_ports.add(int(fields[1].rsplit(":", 1)[1], 16))
        self.assertIn(8080, listening_ports)
        self.assertNotIn(80, listening_ports)
        writable = self.docker("exec", name, "find", "/usr/share/nginx/html", "/etc/nginx",
                               "/etc/anthology-ui", "(", "-type", "f", "-o", "-type", "d", ")",
                               "-exec", "sh", "-c",
                               'for path; do if [ -w "$path" ]; then echo "$path"; fi; done',
                               "sh", "{}", "+").stdout.splitlines()
        self.assertEqual(set(writable), {"/usr/share/nginx/html/assets/runtime-config.js",
                                        "/etc/nginx/snippets/security-headers.conf"})
        self.docker("exec", name, "sh", "-ec",
                    'for path in /usr/share/nginx/html /usr/share/nginx/html/assets '
                    '/etc/nginx /etc/nginx/conf.d /etc/nginx/snippets /etc/anthology-ui '
                    '/entrypoint.sh; do test ! -w "$path"; done; '
                    'for path in /tmp/client_temp /tmp/proxy_temp /tmp/fastcgi_temp '
                    '/tmp/uwsgi_temp /tmp/scgi_temp; do test -d "$path"; test -w "$path"; done')
        paths = [("/", 200), ("/login", 200), ("/items", 200),
                 ("/items/?sort=title", 301), ("/shelves/", 301),
                 ("/missing-route", 404), ("/assets/missing.js", 404),
                 ("/health", 200), ("/ready", 200),
                 ("/assets/runtime-config.js", 200), ("/favicon-32x32.png", 200)]
        for path, expected in paths:
            with self.subTest(path=path):
                status_code, headers, body = self.request(port, path)
                self.assertEqual(status_code, expected)
                self.assert_headers(headers)
                if status_code == 301:
                    self.assertEqual(headers["Location"],
                                     "/items?sort=title" if path.startswith("/items/") else "/shelves")
                if path in ["/health", "/ready"]:
                    self.assertEqual(json.loads(body), {"status": "ok"})
                if path == "/assets/runtime-config.js":
                    self.assertEqual(body.decode(), f'window.NG_APP_API_URL = "{api_url}";\n')
        assets = Assets()
        assets.feed(self.request(port, "/")[2].decode())
        self.assertEqual(assets.inline, [])
        self.assertIn("/assets/analytics.js", assets.paths)
        self.assertTrue(any(path.endswith(".css") for path in assets.paths))
        self.assertTrue(any("main-" in path and path.endswith(".js") for path in assets.paths))
        for asset in assets.paths:
            if urllib.parse.urlsplit(asset).scheme:
                continue  # The image test never requests external font services.
            path = urllib.parse.urljoin("/", asset)
            with self.subTest(asset=path):
                status_code, headers, body = self.request(port, path)
                self.assertEqual(status_code, 200)
                self.assert_headers(headers)
                self.assertNotIn("text/html", headers["Content-Type"])
                self.assertTrue(body)

    def test_container_entrypoint_runtime_url_defaults_relative_and_rejection(self):
        name = self.container_name()
        self.docker("run", "--detach", "--name", name, "--network", "none",
                    "--entrypoint", "sleep", args.image, "300")
        headers_file = "/etc/nginx/snippets/security-headers.conf"
        config_file = "/usr/share/nginx/html/assets/runtime-config.js"
        default_file = "/usr/share/nginx/html/assets/runtime-config.default.js"

        def configure(value):
            return self.docker("exec", "--env", "NG_APP_API_URL=" + value, name,
                               "/entrypoint.sh", "true", check=False)

        def read(path):
            return self.docker("exec", name, "cat", path).stdout

        def state():
            return read(headers_file), read(config_file)

        # An empty override keeps the baked defaults, which match environment.ts.
        self.assertEqual(configure("").returncode, 0)
        headers, config = state()
        default_headers = headers
        self.assertIn("connect-src 'self' http://localhost:8080;", headers)
        self.assertEqual(config, read(default_file))
        for directive in ["X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy",
                          "Permissions-Policy", "Content-Security-Policy"]:
            lines = [line for line in headers.splitlines()
                     if line.startswith(f"add_header {directive} ")]
            self.assertEqual(len(lines), 1)
            self.assertTrue(lines[0].endswith(" always;"))
        # A location-specific add_header would stop inheriting these headers.
        self.assertNotIn("add_header ", read("/etc/nginx/conf.d/default.conf"))
        for url, origin in [
            ("/api", ""), ("/catalog/v2", ""),
            ("https://api.example.com/api", " https://api.example.com"),
            ("https://API.example.com:443/v2/catalog", " https://api.example.com"),
            ("https://api.example.com:8443/path%20name", " https://api.example.com:8443"),
            ("http://127.0.0.1:8080/api", " http://127.0.0.1:8080"),
            ("http://localhost:80/api", " http://localhost"),
        ]:
            with self.subTest(url=url):
                self.assertEqual(configure(url).returncode, 0)
                headers, config = state()
                self.assertIn(f"connect-src 'self'{origin};", headers)
                self.assertEqual(config, f'window.NG_APP_API_URL = "{url}";\n')
        before = state()
        for url in [
            '//evil.example/api', 'api', 'ftp://api.example/api', 'javascript:alert(1)',
            'https://user:password@api.example/api', 'https://api.example/api?x=1',
            'https://api.example/api#x', 'https://api.example/";alert(1);//',
            "https://api.example/'; script-src *", 'https://api.example/$host',
            'https://api.example/\\path', 'https://api.example/\nX-Injected: yes',
            'https://api.example/\r\n', 'https://api.example/\t',
            'https:///api', 'https://api.example:', 'https://api.example:65536/api',
            'https://api.example:0/api', 'https://api.example:443:80/api',
            'https://*.example/api', 'https://a..example/api', 'https://-api.example/api',
            'https://api-.example/api', 'https://api.example/%zz',
            'http://127.1/api', 'http://0177.0.0.1/api', 'http://256.0.0.1/api',
            'http://2130706433/api', 'http://0x7f000001/api', 'http://[::1]:8080/api',
        ]:
            with self.subTest(invalid_api_url=url):
                result = configure(url)
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("Invalid NG_APP_API_URL", result.stderr)
                self.assertNotIn(url, result.stderr)
                self.assertEqual(before, state())
        # A restart without an override restores the defaults in place; the
        # directory is read-only, so the writable file must keep its inode.
        inode = self.docker("exec", name, "stat", "-c", "%i", config_file).stdout
        self.assertEqual(configure("").returncode, 0)
        self.assertEqual(self.docker("exec", name, "stat", "-c", "%i", config_file).stdout, inode)
        headers, config = state()
        self.assertEqual(headers, default_headers)
        self.assertEqual(config, read(default_file))


if __name__ == "__main__":
    unittest.main(argv=[__file__] + unittest_args, failfast=True)
