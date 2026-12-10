# Copyright The Myriarch Authors
# SPDX-License-Identifier: Apache-2.0

"""Tests of preview-server.py: path resolution, the 404 page, gzip and keep-alive (HTTP/1.1, one connection for all requests)."""

import gzip
import http.client
import importlib.util
import os
import pathlib
import tempfile
import threading
import unittest
import functools
import http.server

HERE = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("preview_server", HERE / "preview-server.py")
preview = importlib.util.module_from_spec(spec)
spec.loader.exec_module(preview)


class PreviewServerTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        root = pathlib.Path(cls.tmp.name) / "public"
        (root / "docs").mkdir(parents=True)
        (root / "index.html").write_text("<h1>home</h1>" + "x" * 1000)
        (root / "docs" / "index.html").write_text("<h1>docs</h1>")
        (root / "404.html").write_text("<h1>missing</h1>")
        (root / "app.mjs").write_text("export const a = 1;" + " " * 1000)
        (pathlib.Path(cls.tmp.name) / "secret.txt").write_text("secret")
        cls.root = str(root)
        handler = functools.partial(preview.Handler, root=cls.root)
        cls.httpd = http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler)
        cls.port = cls.httpd.server_address[1]
        threading.Thread(target=cls.httpd.serve_forever, daemon=True).start()
        # one connection for all requests of the class: the server must keep it open (a closed connection would be reopened silently
        # by http.client, so test_one_connection_serves_every_request compares the socket)
        cls.conn = http.client.HTTPConnection("127.0.0.1", cls.port, timeout=5)

    @classmethod
    def tearDownClass(cls):
        cls.conn.close()
        cls.httpd.shutdown()
        cls.httpd.server_close()
        cls.tmp.cleanup()

    def get(self, path, headers=None, method="GET"):
        self.conn.request(method, path, headers=headers or {})
        resp = self.conn.getresponse()
        body = resp.read()
        length = resp.getheader("Content-Length")
        self.assertIsNotNone(length, f"{method} {path}: no Content-Length")
        if method == "GET":
            self.assertEqual(int(length), len(body), f"{method} {path}: Content-Length does not match the body")
        else:
            self.assertEqual(body, b"")
        self.assertNotEqual((resp.getheader("Connection") or "").lower(), "close", f"{method} {path}: the server closes the connection")
        return resp, body

    def test_directory_index(self):
        resp, body = self.get("/docs/")
        self.assertEqual(resp.status, 200)
        self.assertIn(b"docs", body)

    def test_missing_page_gets_404_page(self):
        resp, body = self.get("/nope/")
        self.assertEqual(resp.status, 404)
        self.assertIn(b"missing", body)

    def test_no_path_escape(self):
        for p in ("/../secret.txt", "/%2e%2e/secret.txt", "/docs/../../secret.txt"):
            resp, body = self.get(p)
            self.assertEqual(resp.status, 404, p)
            self.assertNotIn(b"secret", body)

    def test_gzip_when_accepted(self):
        resp, body = self.get("/", {"Accept-Encoding": "gzip"})
        self.assertEqual(resp.getheader("Content-Encoding"), "gzip")
        self.assertIn(b"home", gzip.decompress(body))

    def test_plain_without_accept_encoding(self):
        resp, body = self.get("/", {"Accept-Encoding": "identity"})
        self.assertIsNone(resp.getheader("Content-Encoding"))
        self.assertIn(b"home", body)

    def test_module_type(self):
        resp, _ = self.get("/app.mjs")
        self.assertTrue(resp.getheader("Content-Type").startswith("application/javascript"))

    def test_head_has_the_length_of_the_page_and_no_body(self):
        resp, _ = self.get("/docs/", method="HEAD")
        self.assertEqual(resp.status, 200)
        self.assertEqual(int(resp.getheader("Content-Length")), len("<h1>docs</h1>"))
        resp, _ = self.get("/nope/", method="HEAD")
        self.assertEqual(resp.status, 404)
        self.assertEqual(int(resp.getheader("Content-Length")), len("<h1>missing</h1>"))

    def test_one_connection_serves_every_request(self):
        self.get("/")
        sock = self.conn.sock
        self.assertIsNotNone(sock)
        for path in ("/docs/", "/nope/", "/app.mjs"):
            self.get(path)
            self.assertIs(self.conn.sock, sock, f"{path}: the request used another connection")
        self.get("/", method="HEAD")
        self.get("/", {"Accept-Encoding": "gzip"})
        self.assertIs(self.conn.sock, sock)

    def test_without_404_page_the_error_has_a_length(self):
        # a root without 404.html answers with send_error(404): it must keep the connection usable as well
        with tempfile.TemporaryDirectory() as d:
            handler = functools.partial(preview.Handler, root=d)
            httpd = http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler)
            threading.Thread(target=httpd.serve_forever, daemon=True).start()
            conn = http.client.HTTPConnection("127.0.0.1", httpd.server_address[1], timeout=5)
            try:
                for _ in range(2):
                    conn.request("GET", "/x")
                    resp = conn.getresponse()
                    body = resp.read()
                    self.assertEqual(resp.status, 404)
                    self.assertEqual(int(resp.getheader("Content-Length")), len(body))
            finally:
                conn.close()
                httpd.shutdown()
                httpd.server_close()

    def test_resolve_rejects_dotdot(self):
        self.assertIsNone(preview.resolve(self.root, "/../secret.txt"))
        self.assertIsNotNone(preview.resolve(self.root, "/"))


if __name__ == "__main__":
    unittest.main()
